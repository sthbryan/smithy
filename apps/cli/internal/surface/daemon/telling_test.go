package daemon

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/notify"
)

// A notice says who and what, and there is one only for what a person wants to know.
func TestWhatIsWorthANotice(t *testing.T) {
	sv, _ := routineServer(t)
	for _, s := range []Session{
		{ID: "s-main", Bot: "smithy", Title: "Release"}, {ID: "s-kid", Bot: "reviewer", Parent: "s-main", Title: "Is it ready?"},
		{ID: "s-code", Title: "Fix the login"},
	} {
		sv.sessions[s.ID] = &live{s: s}
	}
	type ev struct{ kind, a, b string }
	tell := func(id string, l ...ev) string {
		buf := map[string]string{}
		for i, x := range l {
			var d map[string]string
			switch x.kind {
			case KindSessionMessage:
				d = map[string]string{"role": "user", "by": x.a, "text": "go"}
			case KindSessionText:
				d = map[string]string{"text": x.a}
			case KindSessionStatus:
				d = map[string]string{"status": x.a, "detail": x.b}
				if x.b == "aside" {
					d = map[string]string{"status": x.a, "aside": "true"}
				}
			}
			b, _ := json.Marshal(d)
			e := store.Event{Seq: int64(i + 1), Kind: x.kind, Session: id, Data: b}
			hear(buf, e)
			if n, ok := sv.endNote(buf, e); ok {
				return n.Kind + "|" + n.Title + "|" + n.Text
			}
		}
		return ""
	}
	by := func(who string) ev { return ev{KindSessionMessage, who, ""} }
	says := func(s string) ev { return ev{KindSessionText, s, ""} }
	step, done := ev{KindSessionTool, "", ""}, ev{KindSessionStatus, StatusDone, ""}
	for name, c := range map[string]struct {
		id   string
		evs  []ev
		want string
	}{
		"a bot":               {"s-main", []ev{by("local"), says("I look."), step, says("## Yes\n\n- It is **ready**.\n"), done}, "session_done|Smithy answered|Yes It is ready."},
		"code":                {"s-code", []ev{by("local"), says("Fixed."), done}, "session_done|Fix the login is done|Fixed."},
		"for another bot":     {"s-kid", []ev{by("session:s-main"), says("Yes."), {KindSessionStatus, StatusDone, "aside"}}, ""},
		"it failed for one":   {"s-kid", []ev{by("session:s-main"), {KindSessionStatus, StatusFailed, "aside"}}, ""},
		"what the other said": {"s-main", []ev{by("session:s-kid"), says("They agree."), done}, "session_done|Smithy answered|They agree."},
		"nothing to tell":     {"s-main", []ev{by("wake"), says("Nothing new.\nNO_REPLY"), done}, ""},
		"you stopped it":      {"s-code", []ev{by("local"), {KindSessionStatus, StatusDone, "stopped"}}, ""},
		"it failed":           {"s-code", []ev{by("local"), {KindSessionStatus, StatusFailed, "smithy agent: no network"}}, "session_failed|Fix the login could not finish|no network"},
		"it works":            {"s-code", []ev{by("local"), {KindSessionStatus, StatusWorking, ""}}, ""},
		"unknown":             {"s-gone", []ev{done}, "session_done|A session is done|"},
	} {
		if got := tell(c.id, c.evs...); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	ask := func(id string) connect.Note {
		return sv.asksYou(connect.Note{Kind: "decision", Title: decisionTitle, Session: id})
	}
	if a, b := ask("s-kid").Title, ask("b/i").Title; a != "reviewer asks you" || b != decisionTitle {
		t.Errorf("%q %q", a, b)
	}
}

// A muted kind or bot waits in the inbox and goes nowhere else.
func TestMutedNoticesOnlyWait(t *testing.T) {
	m := mutes{"ci_red", "bot:reviewer"}
	if !m.has("ci_red", "") || !m.has("session_done", "reviewer") || m.has("session_done", "docs") || m.has("session_done", "") {
		t.Error("what is muted")
	}
}

// Every kind has a line with an example in the docs, and the docs name no other.
func TestEveryNoticeIsInTheDocs(t *testing.T) {
	b, err := os.ReadFile("../../../../../docs/autonomous.md")
	if err != nil {
		t.Fatal(err)
	}
	_, s, _ := strings.Cut(string(b), "\n## Notifications\n")
	s, _, _ = strings.Cut(s, "\n## ")
	in := map[string]bool{}
	for l := range strings.Lines(s) {
		if k, ok := strings.CutPrefix(l, "| `"); ok {
			k, _, _ = strings.Cut(k, "`")
			in[k] = true
		}
	}
	want := map[string]bool{"report": true}
	for k := range inboxKinds("inbox") {
		want[k] = true
	}
	for _, k := range notify.Kinds {
		want[k] = true
	}
	for k := range want {
		if !in[k] {
			t.Errorf("docs/autonomous.md, Notifications: no line for %s", k)
		}
	}
	for k := range in {
		if !want[k] {
			t.Errorf("docs/autonomous.md, Notifications: %s is no kind", k)
		}
	}
}
