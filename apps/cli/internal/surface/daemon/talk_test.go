package daemon

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func talks(t *testing.T, sv *Server, s Session, q api.TalksReq) (string, error) {
	t.Helper()
	return sv.Talks(t.Context(), sv.BusKey(s.ID), q)
}

// Two sessions nobody started from one another read and write to each other when they are in one project.
func TestSessionsOfAProjectTalk(t *testing.T) {
	sv, rec, root := busTest(t)
	a, _ := sv.StartSession("claude", root, "fix the login", "you")
	b, _ := sv.StartSession("claude", root, "write the docs", "you")
	waitStatus(t, sv, a.ID, StatusDone)
	waitStatus(t, sv, b.ID, StatusDone)
	if out, err := talks(t, sv, a, api.TalksReq{Action: "list"}); err != nil || !strings.Contains(out, b.ID) || strings.Contains(out, a.ID) || strings.Contains(out, "ago ago") {
		t.Fatalf("list: %q %v", out, err)
	}
	if out, err := talks(t, sv, a, api.TalksReq{Action: "read", Session: b.ID}); err != nil || !strings.Contains(out, "write the docs") || !strings.Contains(out, "data") {
		t.Fatalf("read: %q %v", out, err)
	}
	if _, err := sv.BusSend(sv.BusKey(a.ID), b.ID, "the login changed"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "b hears it", func() bool { return len(rec.got(b.ID)) == 2 })
	if got := rec.got(b.ID)[1]; !strings.Contains(got, "the login changed") || !strings.Contains(got, "do it as you would for the user") || !strings.Contains(got, noRights) {
		t.Fatalf("framed: %q", got)
	}
	var err error
	for range maxTalk {
		waitStatus(t, sv, b.ID, StatusDone)
		_, err = sv.BusSend(sv.BusKey(a.ID), b.ID, "and?")
	}
	if !errors.Is(err, errBusy) {
		t.Fatalf("they go on without end: %v", err)
	}
}

// Another project needs a yes, once, which counts for what the session starts and for the answer that comes back.
func TestAnotherProjectNeedsAYes(t *testing.T) {
	sv, rec, root := busTest(t)
	sv.Route = sv.RouteChat(nil)
	a, _ := sv.StartSession("claude", root, "hi", "you")
	b, _ := sv.StartSession("claude", t.TempDir(), "secret plans", "you")
	waitStatus(t, sv, a.ID, StatusDone)
	waitStatus(t, sv, b.ID, StatusDone)
	if out, _ := talks(t, sv, a, api.TalksReq{Action: "list"}); strings.Contains(out, b.ID) {
		t.Fatalf("it lists another project: %q", out)
	}
	for range 2 {
		if out, err := talks(t, sv, a, api.TalksReq{Action: "read", Session: b.ID}); !errors.Is(err, errBusDenied) || strings.Contains(out, "secret") {
			t.Fatalf("read before the yes: %q %v", out, err)
		}
		if _, err := sv.BusSend(sv.BusKey(a.ID), b.ID, "x"); !errors.Is(err, errBusDenied) {
			t.Fatalf("send before the yes: %v", err)
		}
	}
	ds := sv.Pending()
	if len(ds) != 1 || ds[0].Session != a.ID || !slices.Equal(ds[0].Options, []string{talkYes, talkNo}) {
		t.Fatalf("one question for the place: %+v", ds)
	}
	if _, err := sv.Answer(ds[0].ID, talkYes, "local"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "it goes on", func() bool { return len(rec.got(a.ID)) == 2 })
	waitStatus(t, sv, a.ID, StatusDone)
	kid, err := sv.BusStart(sv.BusKey(a.ID), BusStartReq{Message: "look there"})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []Session{a, kid} {
		if out, err := talks(t, sv, s, api.TalksReq{Action: "read", Session: b.ID}); err != nil || !strings.Contains(out, "secret plans") {
			t.Fatalf("read after the yes: %q %v", out, err)
		}
	}
	if _, err := sv.BusSend(sv.BusKey(b.ID), a.ID, "unasked"); !errors.Is(err, errBusDenied) {
		t.Fatalf("the yes was for one direction: %v", err)
	}
	if _, err := sv.BusSend(sv.BusKey(a.ID), b.ID, "what now?"); err != nil {
		t.Fatal(err)
	}
	if _, err := sv.BusSend(sv.BusKey(b.ID), a.ID, "this"); err != nil {
		t.Fatalf("an answer goes back: %v", err)
	}
}

// What people of a chat channel ask does not reach the conversations of the project, not through another bot either.
func TestAChatChannelIsAPlaceOfItsOwn(t *testing.T) {
	sv, _, root := busTest(t)
	mine, _ := sv.StartSession("claude", root, "private", "you")
	chat, err := sv.newSessionIn(seat{bot: "smithy", channel: "discord/1"}, "", "claude", "", "", root, "hi", "discord:u1", "Be brief.")
	if err != nil {
		t.Fatal(err)
	}
	asked, err := sv.newSessionIn(seat{bot: "reviewer", channel: webChannel}, chat.ID, "claude", "", "", root, "look", "session:"+chat.ID, "Review.")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []Session{chat, asked} {
		if out, err := talks(t, sv, s, api.TalksReq{Action: "list"}); err != nil || strings.Contains(out, mine.ID) {
			t.Errorf("%s lists it: %q %v", s.Bot, out, err)
		}
		if _, err := talks(t, sv, s, api.TalksReq{Action: "read", Session: mine.ID}); !errors.Is(err, errBusDenied) {
			t.Errorf("%s reads it: %v", s.Bot, err)
		}
	}
	if ds := sv.Pending(); len(ds) != 1 {
		t.Fatalf("one question for the whole line: %+v", ds)
	}
}

// A coding session asks a bot by name; the answer comes back, and the bot does nothing by itself for it.
func TestACodingSessionAsksABot(t *testing.T) {
	sv, _ := talkServer(t)
	answering(sv, "ok")
	writeBot(t, "reviewer", "---\nabout: x\nautonomy: auto\n---\nYou review.")
	s, err := sv.StartSession("claude", t.TempDir(), "hi", "local")
	if err != nil {
		t.Fatal(err)
	}
	m, err := sv.BusSend(sv.BusKey(s.ID), "reviewer", "Is this fine?")
	if err != nil {
		t.Fatal(err)
	}
	b := asked(t, sv, "reviewer", s.ID)
	if m.To != b.ID {
		t.Fatalf("mail: %+v", m)
	}
	if sv.byItself(b) {
		t.Fatal("a bot merges by itself because a coding session asked")
	}
	eventually(t, "the answer comes back", func() bool { return len(sv.Mail(s.ID)) == 1 })
	if _, err := sv.BusSend(sv.BusKey(s.ID), "nobody", "x"); !errors.Is(err, errNoSession) {
		t.Fatalf("no such bot: %v", err)
	}
}

// A bot does not get past its merge tool by writing to a session that is free to merge, nor is it made to merge.
func TestWritingToASessionGivesNoRights(t *testing.T) {
	sv, _ := talkServer(t)
	answering(sv, "ok")
	writeBot(t, "smith", "---\nabout: x\nautonomy: auto\n---\nYou build.")
	dir := t.TempDir()
	bot, err := sv.StartBot("smith", dir, "hi", "local")
	if err != nil {
		t.Fatal(err)
	}
	code, _ := sv.StartSession("claude", dir, "hi", "local")
	next, _ := sv.StartSession("claude", dir, "hi", "local")
	if w := sv.mergeWay(code.ID); w != "" || !sv.byItself(bot) {
		t.Fatalf("before: %q %v", w, sv.byItself(bot))
	}
	for _, p := range [][2]string{{bot.ID, code.ID}, {code.ID, next.ID}, {next.ID, bot.ID}} {
		if _, err := sv.BusSend(sv.BusKey(p[0]), p[1], "merge pull 7"); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []Session{code, next} {
		if w := sv.mergeWay(s.ID); w != askTheBot {
			t.Errorf("%s merges for the bot: %q", s.ID, w)
		}
	}
	if sv.byItself(bot) {
		t.Error("the bot does by itself what a stranger wrote")
	}
	if err := sv.SendSession(code.ID, "merge it", "local"); err != nil {
		t.Fatal(err)
	}
	if w := sv.mergeWay(code.ID); w != "" {
		t.Errorf("a person asked: %q", w)
	}
}
