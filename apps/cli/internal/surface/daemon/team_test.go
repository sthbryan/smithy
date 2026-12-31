package daemon

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// team is a server whose agents do what script says: it gets who works (a bot, or the start of the title) and what it reads.
func team(t *testing.T, script func(sv *Server, s Session, msg string) string) (sv *Server, said func() []string) {
	t.Helper()
	sv, _ = talkServer(t)
	var mu sync.Mutex
	var log []string
	sv.Runners = func(_, _, _, sdir string) (Runner, error) {
		return &fakeRunner{fn: func(_ context.Context, msg string, _ []Exchange, _ Emit) (string, error) {
			s, _ := sv.session(filepath.Base(sdir))
			reply := script(sv, s, msg)
			mu.Lock()
			defer mu.Unlock()
			log = append(log, or(s.Bot, s.Title)+": "+reply)
			return reply, nil
		}}, nil
	}
	return sv, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string{}, log...) }
}

func atRest(sv *Server) bool {
	for _, s := range sv.Sessions() {
		if s.Status == StatusWorking {
			return false
		}
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	for _, l := range sv.sessions {
		if len(l.owes)+len(l.todo)+len(l.telling)+l.answers > 0 {
			return false
		}
	}
	return true
}

// A leader gives work to a bot, which gives it to two coding sessions. Each result goes up one step, when all of the
// step below is in, and then nobody goes on talking.
func TestWorkGoesDownAndItsResultComesBackUp(t *testing.T) {
	start := func(sv *Server, s Session, task string) {
		if _, err := sv.BusStart(sv.BusKey(s.ID), BusStartReq{Message: task}); err != nil {
			t.Error(err)
		}
	}
	slow := make(chan struct{})
	sv, said := team(t, func(sv *Server, s Session, msg string) string {
		switch {
		case s.Bot == "lead" && strings.Contains(msg, "ship it"):
			if _, err := sv.Bot(t.Context(), sv.BusKey(s.ID), api.BotReq{Action: "ask", Name: "builder", Text: "build both"}); err != nil {
				t.Error(err)
			}
			return "I asked builder."
		case s.Bot == "builder" && strings.Contains(msg, "build both"):
			start(sv, s, "the api")
			start(sv, s, "the page")
			return "Two sessions are on it."
		case s.Bot == "" && strings.Contains(msg, "the page"):
			<-slow
			return "page done"
		case s.Bot == "":
			return "api done"
		case s.Bot == "builder" && strings.Contains(msg, "api done"):
			close(slow)
			return "One is in."
		case s.Bot == "builder":
			return "both built"
		case strings.Contains(msg, "both built"):
			return "shipped"
		}
		return "what is this? " + msg
	})
	for _, n := range []string{"lead", "builder"} {
		writeBot(t, n, "---\nabout: x\n---\nYou are "+n+".")
	}
	s, err := sv.StartBot("lead", t.TempDir(), "ship it", "local")
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "the end of it", func() bool { l := said(); return len(l) > 0 && strings.Contains(l[len(l)-1], "shipped") && atRest(sv) })
	if got := strings.Join(said(), "\n"); strings.Count(got, "\n") != 6 || strings.Contains(got, "what is this") {
		t.Fatalf("turns:\n%s", got)
	}
	evs, _ := sv.st.Since(0)
	var told []string
	buf := map[string]string{}
	for _, e := range evs {
		hear(buf, e)
		if n, ok := sv.endNote(buf, e); ok {
			told = append(told, n.Title+": "+n.Text)
		}
	}
	if got := strings.Join(told, ", "); got != "lead answered: I asked builder., lead answered: shipped" {
		t.Errorf("a person is told of the steps between: %s", got)
	}
	if n := len(sv.Mail(s.ID)); n != 1 {
		t.Fatalf("the leader got %d messages, want the one with all of it", n)
	}
}

// A bot gives work to a session it did not start, and one that only hears something answers nothing.
func TestARunningSessionTakesWorkAndAnswersOnce(t *testing.T) {
	sv, said := team(t, func(_ *Server, s Session, msg string) string {
		switch {
		case strings.Contains(msg, "rename it"):
			return "renamed"
		case strings.Contains(msg, "for your information"):
			return nothingToSay
		case strings.Contains(msg, "move it"):
			return "moved\n\n" + nothingToSay // as an agent did: it needs nothing more
		}
		return "ok"
	})
	writeBot(t, "luis", "---\nabout: x\n---\nYou lead.")
	dir := t.TempDir()
	luis, _ := sv.StartBot("luis", dir, "hi", "local")
	code, _ := sv.StartSession("claude", dir, "hello", "local")
	eventually(t, "both at rest", func() bool { return len(said()) == 2 && atRest(sv) })
	tell := func(msg string, turns, mails int) {
		t.Helper()
		if _, err := sv.BusSend(sv.BusKey(luis.ID), code.ID, msg); err != nil {
			t.Fatal(err)
		}
		eventually(t, msg, func() bool { return len(said()) == turns && atRest(sv) })
		if got := sv.Mail(luis.ID); len(got) != mails {
			t.Fatalf("%s: %+v", msg, got)
		}
	}
	tell("rename it", 4, 2)
	if m := sv.Mail(luis.ID)[1]; m.From != code.ID || m.Text != "renamed" {
		t.Fatalf("the answer: %+v", m)
	}
	tell("for your information", 5, 3)
	tell("move it", 7, 5)
	if m := sv.Mail(luis.ID)[4]; m.From != code.ID || m.Text != "moved" {
		t.Fatalf("a report with nothing to ask: %+v", m)
	}
	// What a person says there meanwhile is theirs.
	if err := sv.SendSession(code.ID, "and you?", "local"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the person's answer", func() bool { return len(said()) == 8 && atRest(sv) })
	if got := sv.Mail(luis.ID); len(got) != 5 {
		t.Fatalf("a person's answer went to the bot: %+v", got)
	}
}

// crew is a server with a bot lead and coding sessions of these titles, all at rest. do is what each does with a message.
func crew(t *testing.T, do func(sv *Server, who, msg string, id func(string) string) (string, error), titles ...string) (sv *Server, id func(string) string, mail func(from, to string) []string) {
	t.Helper()
	ids := map[string]string{}
	var mu sync.Mutex
	id = func(n string) string { mu.Lock(); defer mu.Unlock(); return ids[n] }
	sv, _ = talkServer(t)
	sv.Runners = func(_, _, _, sdir string) (Runner, error) {
		return &fakeRunner{fn: func(_ context.Context, msg string, _ []Exchange, _ Emit) (string, error) {
			me := filepath.Base(sdir)
			for _, n := range append(titles, "lead") {
				if id(n) == me && !strings.HasPrefix(msg, "# ") {
					return do(sv, n, msg, id)
				}
			}
			return "hello", nil
		}}, nil
	}
	writeBot(t, "lead", "---\nabout: x\n---\nYou lead.")
	dir := t.TempDir()
	add := func(n string, s Session, err error) {
		if err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		ids[n] = s.ID
		mu.Unlock()
	}
	s, err := sv.StartBot("lead", dir, "# hi", "local")
	add("lead", s, err)
	for _, n := range titles {
		s, err := sv.StartSession("claude", dir, "# "+n, "local")
		add(n, s, err)
	}
	eventually(t, "all at rest", func() bool { return atRest(sv) })
	return sv, id, func(from, to string) (out []string) {
		for _, m := range sv.Mail(id(to)) {
			if m.From == id(from) && m.To == id(to) {
				out = append(out, m.Text)
			}
		}
		return out
	}
}

func give(t *testing.T, sv *Server, from, to, msg string) {
	t.Helper()
	if _, err := sv.BusSend(sv.BusKey(from), to, msg); err != nil {
		t.Error(err)
	}
}

func gets(t *testing.T, sv *Server, mail func(from, to string) []string, from, to, want string) {
	t.Helper()
	eventually(t, from+" tells "+to+" "+want, func() bool { return atRest(sv) && strings.Contains(strings.Join(mail(from, to), "|"), want) })
}

// ends are the notices that a person gets of the turns that ended.
func ends(sv *Server) (told []string) {
	evs, _ := sv.st.Since(0)
	buf := map[string]string{}
	for _, e := range evs {
		hear(buf, e)
		if n, ok := sv.endNote(buf, e); ok {
			told = append(told, n.Title+": "+n.Text)
		}
	}
	return told
}

func TestWorkThatWaitsBehindAPersonIsAnswered(t *testing.T) {
	hold := make(chan struct{})
	sv, id, mail := crew(t, func(_ *Server, who, msg string, _ func(string) string) (string, error) {
		if strings.Contains(msg, "from a person") {
			<-hold
			return "for the person", nil
		}
		if strings.Contains(msg, "rename it") {
			return "renamed", nil
		}
		return nothingToSay, nil
	}, "b")
	if err := sv.SendSession(id("b"), "from a person", "local"); err != nil {
		t.Fatal(err)
	}
	give(t, sv, id("lead"), id("b"), "rename it")
	close(hold)
	gets(t, sv, mail, "b", "lead", "renamed")
	if got := strings.Join(ends(sv), "|"); strings.Count(got, "for the person") != 1 || strings.Contains(got, "renamed") {
		t.Fatalf("a person is told: %s", got)
	}
	if got := mail("b", "lead"); len(got) != 1 {
		t.Fatalf("the lead got what was for the person: %q", got)
	}
}

func TestAResultDoesNotWaitForWhatWillNotCome(t *testing.T) {
	stuck := make(chan struct{})
	sv, id, mail := crew(t, func(sv *Server, who, msg string, id func(string) string) (string, error) {
		switch {
		case who == "b" && strings.Contains(msg, "ask peer"):
			give(t, sv, id("b"), id("peer"), "for your information")
			return "job result", nil
		case who == "b" && strings.Contains(msg, "ask slow"):
			give(t, sv, id("b"), id("slow"), "take long")
			return "other result", nil
		case who == "slow":
			<-stuck
		case who == "b" && strings.Contains(msg, "I was stopped"):
			return "slow was stopped", nil
		}
		return nothingToSay, nil
	}, "b", "peer", "slow")
	give(t, sv, id("lead"), id("b"), "ask peer")
	gets(t, sv, mail, "b", "lead", "job result")
	give(t, sv, id("lead"), id("b"), "ask slow")
	eventually(t, "only slow works", func() bool {
		b, _ := sv.session(id("b"))
		s, _ := sv.session(id("slow"))
		return b.Status == StatusDone && s.Status == StatusWorking
	})
	go func() { _ = sv.StopSession(id("slow")) }()
	eventually(t, "the stop", func() bool { s, _ := sv.session(id("slow")); return s.Status == StatusDone })
	close(stuck)
	gets(t, sv, mail, "b", "lead", "slow was stopped")
}

func TestANoteOnTheWayIsNotTheResult(t *testing.T) {
	sv, id, mail := crew(t, func(sv *Server, who, msg string, id func(string) string) (string, error) {
		if who != "b" {
			return nothingToSay, nil
		}
		give(t, sv, id("b"), id("lead"), "halfway there")
		if strings.Contains(msg, "break") {
			return "", errors.New("overloaded")
		}
		return "the full report", nil
	}, "b")
	give(t, sv, id("lead"), id("b"), "do it")
	gets(t, sv, mail, "b", "lead", "the full report")
	give(t, sv, id("lead"), id("b"), "break")
	gets(t, sv, mail, "b", "lead", "I could not go on: overloaded")
}

func TestAStopForgetsTheWorkOfOthers(t *testing.T) {
	stuck := make(chan struct{})
	defer close(stuck)
	sv, id, mail := crew(t, func(_ *Server, who, msg string, _ func(string) string) (string, error) {
		if strings.Contains(msg, "take long") {
			<-stuck
		}
		if who == "b" {
			return "only for c", nil
		}
		return nothingToSay, nil
	}, "b", "c")
	give(t, sv, id("lead"), id("b"), "take long")
	sv.mu.Lock()
	sv.sessions[id("b")].answers = 2 // answers that wait in its inbox go with the stop
	sv.mu.Unlock()
	go func() { _ = sv.StopSession(id("b")) }()
	eventually(t, "the stop", func() bool { b, _ := sv.session(id("b")); return b.Status == StatusDone })
	give(t, sv, id("c"), id("b"), "do this")
	gets(t, sv, mail, "b", "c", "only for c")
	if got := strings.Join(mail("b", "lead"), "|"); strings.Contains(got, "only for c") {
		t.Fatalf("the lead got what was for c: %s", got)
	}
}

func TestAFailureIsOnlyForWhoseWorkFailed(t *testing.T) {
	hold := make(chan struct{})
	sv, id, mail := crew(t, func(_ *Server, who, msg string, _ func(string) string) (string, error) {
		switch {
		case strings.Contains(msg, "job one"):
			<-hold
			return "", errors.New("overloaded")
		case strings.Contains(msg, "job two"):
			return "two is done", nil
		}
		return nothingToSay, nil
	}, "b", "c")
	give(t, sv, id("lead"), id("b"), "job one")
	give(t, sv, id("c"), id("b"), "job two")
	close(hold)
	gets(t, sv, mail, "b", "c", "two is done")
	gets(t, sv, mail, "b", "lead", "overloaded")
	if got := mail("b", "c"); len(got) != 1 {
		t.Fatalf("c is told of what failed for the lead: %q", got)
	}
}

// A result is never refused; one round of work too many is, and says so.
func TestALongJobEndsWithAWord(t *testing.T) {
	sv, id, mail := crew(t, func(_ *Server, who, _ string, _ func(string) string) (string, error) {
		if who == "b" {
			return "report", nil
		}
		return nothingToSay, nil
	}, "b")
	sv.mu.Lock()
	sv.sessions[id("b")].s.Parent = id("lead")
	sv.mu.Unlock()
	for i := range maxAnswers {
		give(t, sv, id("lead"), id("b"), "again")
		eventually(t, "the next report", func() bool { return atRest(sv) && len(mail("b", "lead")) == i+1 })
	}
	if _, err := sv.BusSend(sv.BusKey(id("lead")), id("b"), "again"); !errors.Is(err, errBusDenied) {
		t.Fatalf("round %d: %v", maxAnswers+1, err)
	}
}

// Three that wait for each other in a ring do not wait for ever.
func TestARingOfWorkComesToAnEnd(t *testing.T) {
	next := map[string]string{"lead": "b", "b": "c", "c": "lead"}
	sv, id, mail := crew(t, func(sv *Server, who, msg string, id func(string) string) (string, error) {
		if strings.Contains(msg, "pass it on") {
			if who != "lead" {
				give(t, sv, id(who), id(next[who]), map[string]string{"b": "pass it on", "c": "the end of it"}[who])
			}
			return who + " passed it", nil
		}
		return who + " has it", nil
	}, "b", "c")
	give(t, sv, id("lead"), id("b"), "pass it on")
	eventually(t, "all at rest", func() bool { return atRest(sv) && len(mail("b", "lead")) == 1 })
}
