package daemon

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

const goOnLine = "They answered what you asked. Go on with what the person wanted"

// turnsOf counts and keeps what each bot read.
type turnsOf struct {
	mu   sync.Mutex
	read map[string][]string
}

func (r *turnsOf) add(bot, msg string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.read == nil {
		r.read = map[string][]string{}
	}
	r.read[bot] = append(r.read[bot], msg)
	return len(r.read[bot])
}

func (r *turnsOf) of(bot string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.read[bot])
}

func noWaits(t *testing.T, sv *Server, id string) {
	t.Helper()
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if w := sv.sessions[id].room.waits; len(w) > 0 {
		t.Errorf("%d questions still wait", len(w))
	}
}

// What ana, who asked, gets by the ways the others can end their turns.
func TestABotThatAskedGoesOnWithTheAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		asks, ben, cleo, end string
		want                 []string
		turns                int // of ana
	}{
		"an answer":          {asks: "@ben do the tests pass?", ben: "Yes, they pass.", end: "The note: slug() is here.", want: []string{"ben: Yes, they pass.", "ana: The note: slug() is here."}, turns: 2},
		"nothing left to do": {asks: "@ben do the tests pass?", ben: "Yes, they pass.", end: nothingToSay, want: []string{"ben: Yes, they pass."}, turns: 2},
		"silence":            {asks: "@ben anything?", ben: nothingToSay, turns: 1},
		"one of two silent":  {asks: "@ben @cleo anything?", ben: nothingToSay, cleo: "A typo.", end: "Fixed.", want: []string{"cleo: A typo.", "ana: Fixed."}, turns: 2},
		"a failure":          {asks: "@ben anything?", ben: "fail", want: []string{"note: ben could not go on: no network"}, turns: 1},
		"one of two failed":  {asks: "@ben @cleo anything?", ben: "fail", cleo: "A typo.", end: "Fixed.", want: []string{"note: ben could not go on: no network", "cleo: A typo.", "ana: Fixed."}, turns: 2},
		"it is named":        {asks: "@ben do the tests pass?", ben: "They do, @ana.", end: "The note.", want: []string{"ben: They do, @ana.", "ana: The note."}, turns: 2},
	} {
		t.Run(name, func(t *testing.T) {
			var r turnsOf
			benEnded := make(chan struct{})
			var sv *Server
			var id string
			sv, _ = groupServer(t, func(_ context.Context, bot, msg string, _ Emit) (string, error) {
				n := r.add(bot, msg)
				switch {
				case bot == "ana" && n == 1:
					return c.asks, nil
				case bot == "ana" && n == 2:
					return c.end, nil
				case bot == "ana":
					return "again", nil
				case bot == "cleo":
					<-benEnded
					return c.cleo, nil
				case c.ben == "fail":
					return "", errors.New("no network")
				}
				return c.ben, nil
			})
			id = newGroup(t, sv, "Write the note. First ask.", "ana", "ben", "cleo")
			eventually(t, "ben's turn", func() bool {
				sv.mu.Lock()
				defer sv.mu.Unlock()
				l := sv.chairLocked(id, "ben")
				return l != nil && l.chair.read+len(l.s.Detail) > 0
			})
			close(benEnded)
			groupRest(t, sv, id)
			if got := talkOf(t, sv, id)[2:]; !slices.Equal(got, c.want) {
				t.Errorf("after the question:\n%s", strings.Join(got, "\n"))
			}
			ana := r.of("ana")
			if len(ana) != c.turns || len(r.of("ben")) != 1 {
				t.Fatalf("ana had %d turns and ben %d", len(ana), len(r.of("ben")))
			}
			if c.turns == 2 && !strings.Contains(ana[1], goOnLine) {
				t.Errorf("ana read:\n%s", ana[1])
			}
			noWaits(t, sv, id)
		})
	}
}

// Two are asked at once: one turn after both, not one for each.
func TestABotThatAskedTwoGoesOnOnce(t *testing.T) {
	var r turnsOf
	hold := make(chan struct{})
	sv, _ := groupServer(t, func(_ context.Context, bot, msg string, _ Emit) (string, error) {
		n := r.add(bot, msg)
		switch {
		case bot == "ana" && n == 1:
			return "@ben @cleo is it safe?", nil
		case bot == "cleo":
			<-hold
		}
		return bot + " says yes, @ana", nil // naming who asked gives no turn of its own
	})
	id := newGroup(t, sv, "ship it", "ana", "ben", "cleo")
	eventually(t, "ben's answer", func() bool { return len(talkOf(t, sv, id)) == 3 })
	if s, _ := sv.session(id); s.Status != StatusWorking || len(r.of("ana")) != 1 {
		t.Fatalf("the group is %s and ana had %d turns while cleo works", s.Status, len(r.of("ana")))
	}
	close(hold)
	groupRest(t, sv, id)
	ana := r.of("ana")
	if len(ana) != 2 || !strings.Contains(ana[1], "ben says yes") || !strings.Contains(ana[1], "cleo says yes") {
		t.Fatalf("ana read %q", ana)
	}
	if got := talkOf(t, sv, id); len(got) != 5 || got[4] != "ana: ana says yes, @ana" {
		t.Fatalf("the group: %v", got)
	}
}

// A bot that asks again each time it goes on ends at the limit too.
func TestGoingOnCountsForTheLimit(t *testing.T) {
	sv, _ := groupServer(t, func(_ context.Context, bot, _ string, _ Emit) (string, error) {
		if bot == "ana" {
			return "@ben and now?", nil
		}
		return "yes", nil
	})
	id := newGroup(t, sv, "start", "ana", "ben")
	groupRest(t, sv, id)
	got := talkOf(t, sv, id)
	if len(got) != maxAnswers+3 || !strings.HasPrefix(got[len(got)-1], "note: The bots ") {
		t.Fatalf("%d lines:\n%s", len(got), strings.Join(got, "\n"))
	}
	noWaits(t, sv, id)
}

// After a stop, or when one of them leaves, nobody goes on with an answer that comes later.
func TestNobodyGoesOnAfterAStop(t *testing.T) {
	for name, end := range map[string]func(sv *Server, id string) error{
		"stop": func(sv *Server, id string) error { return sv.StopSession(id) },
		"the one who asked leaves": func(sv *Server, id string) error {
			_, err := sv.EditGroup(id, "", []string{"ben", "cleo"})
			if err == nil {
				_, err = sv.EditGroup(id, "", []string{"ana", "ben", "cleo"})
			}
			return err
		},
		"the one who was asked leaves": func(sv *Server, id string) error {
			_, err := sv.EditGroup(id, "", []string{"ana", "cleo"})
			if err == nil {
				_, err = sv.EditGroup(id, "", []string{"ana", "ben", "cleo"})
			}
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			var r turnsOf
			began, hold := make(chan struct{}), make(chan struct{})
			sv, _ := groupServer(t, func(ctx context.Context, bot, msg string, _ Emit) (string, error) {
				n := r.add(bot, msg)
				if bot == "ana" {
					return "@ben look", nil
				}
				if n == 1 {
					close(began)
					select {
					case <-ctx.Done():
					case <-hold:
					}
				}
				return "looked", nil
			})
			id := newGroup(t, sv, "start", "ana", "ben", "cleo")
			<-began
			if err := end(sv, id); err != nil {
				t.Fatal(err)
			}
			close(hold)
			groupRest(t, sv, id)
			tell(t, sv, id, "@ben what did you see?")
			groupRest(t, sv, id)
			if n := len(r.of("ana")); n != 1 {
				t.Errorf("ana had %d turns:\n%s", n, strings.Join(talkOf(t, sv, id), "\n"))
			}
			noWaits(t, sv, id)
		})
	}
}

// One of two leaves, or is stopped by itself: who asked goes on with what the other said.
func TestOneOfTwoLeavesAndTheOtherAnswered(t *testing.T) {
	for name, end := range map[string]func(sv *Server, id, cleo string) error{
		"leaves": func(sv *Server, id, _ string) error {
			_, err := sv.EditGroup(id, "", []string{"ana", "ben"})
			return err
		},
		"is stopped": func(sv *Server, _, cleo string) error { return sv.StopSession(cleo) },
	} {
		t.Run(name, func(t *testing.T) {
			var r turnsOf
			sv, _ := groupServer(t, func(ctx context.Context, bot, msg string, _ Emit) (string, error) {
				n := r.add(bot, msg)
				switch {
				case bot == "ana" && n == 1:
					return "@ben @cleo look", nil
				case bot == "cleo":
					<-ctx.Done()
				}
				return bot + " looked", nil
			})
			id := newGroup(t, sv, "start", "ana", "ben", "cleo")
			eventually(t, "ben's answer and cleo at work", func() bool { return len(talkOf(t, sv, id)) == 3 && len(r.of("cleo")) == 1 })
			sv.mu.Lock()
			cleo := sv.chairLocked(id, "cleo").s.ID
			sv.mu.Unlock()
			if err := end(sv, id, cleo); err != nil {
				t.Fatal(err)
			}
			eventually(t, "ana goes on", func() bool { g := talkOf(t, sv, id); return g[len(g)-1] == "ana: ana looked" })
			groupRest(t, sv, id)
			if n := len(r.of("ana")); n != 2 {
				t.Errorf("ana had %d turns", n)
			}
		})
	}
}

func TestNobodyGoesOnAfterARestart(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	st, err := store.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sv, err := New(st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	began, hold := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(hold) })
	groupRunners(sv, func(_ context.Context, bot, _ string, _ Emit) (string, error) {
		if bot == "ana" {
			return "@ben look", nil
		}
		close(began)
		<-hold
		return "", nil
	})
	for _, n := range []string{"ana", "ben"} {
		writeBot(t, n, "---\nabout: x\n---\nYou are "+n+".")
	}
	id := newGroup(t, sv, "start", "ana", "ben")
	<-began
	if sv, err = New(st, testToken, nil, nil); err != nil {
		t.Fatal(err)
	}
	groupRunners(sv, func(_ context.Context, bot, _ string, _ Emit) (string, error) { return bot + " looked", nil })
	groupRest(t, sv, id)
	tell(t, sv, id, "@ben go on")
	groupRest(t, sv, id)
	got := talkOf(t, sv, id)
	if want := []string{"note: ben was cut off, because Smithy restarted. Write to @ben to go on.", "local: @ben go on", "ben: ben looked"}; !slices.Equal(got[2:], want) {
		t.Fatalf("the group:\n%s", strings.Join(got, "\n"))
	}
	noWaits(t, sv, id)
}

// The scripted agent shows it: one asks another to check, and goes on with the answer.
func TestTheDemoGoesOnWithTheAnswer(t *testing.T) {
	sv, _ := groupServer(t, nil)
	sv.Runners = DemoRunner(sv)
	id := newGroup(t, sv, "Please check the change", "ana", "ben")
	groupRest(t, sv, id)
	got := talkOf(t, sv, id)
	if len(got) != 4 || !strings.HasPrefix(got[1], "ana: ") || !strings.Contains(got[1], "@ben") || !strings.HasPrefix(got[2], "ben: Checked it") || !strings.HasPrefix(got[3], "ana: The tests pass") {
		t.Fatalf("the group:\n%s", strings.Join(got, "\n"))
	}
}
