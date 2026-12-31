package daemon

import (
	"context"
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
		if len(l.owes)+len(l.telling)+l.answers > 0 {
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
