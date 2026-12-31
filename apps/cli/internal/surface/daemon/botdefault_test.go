package daemon

import (
	"context"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// A model tried in one session, or the one another bot is set to, is not what a bot answers with next.
func TestABotKeepsToTheSettings(t *testing.T) {
	sv, _, _ := sessionTest(t, func(context.Context, string, []Exchange, Emit) (string, error) { return "ok", nil })
	if err := config.Set(config.UserFile(), "session.agent", "claude"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := sv.StartSessionWith("codex", "gpt-y", dir, "", "local"); err != nil {
		t.Fatal(err)
	}
	b, err := sv.StartBot("smithy", dir, "hello", "local")
	if err != nil || b.Agent != "claude" || b.Model != "" {
		t.Fatalf("the bot runs on %s %s: %v", b.Agent, b.Model, err)
	}
	if a, m := sv.Defaults(); a != "codex" || m != "gpt-y" {
		t.Errorf("your next session starts with %s %s, not with the last you used", a, m)
	}
	if _, err := sv.newSession(b.ID, "opencode", "x/y", "", dir, "", "local", ""); err != nil {
		t.Fatal(err)
	}
	if a, _ := sv.Defaults(); a != "codex" {
		t.Errorf("a helper changed what your sessions start with: %s", a)
	}
}

// What you pick before the first message to a bot is what that conversation starts on, and no other.
func TestABotStartsOnWhatYouPick(t *testing.T) {
	sv, _, _ := sessionTest(t, func(context.Context, string, []Exchange, Emit) (string, error) { return "ok", nil })
	if err := config.Set(config.UserFile(), "session.agent", "claude"); err != nil {
		t.Fatal(err)
	}
	if a, m, e := sv.runsOn("smithy"); a != "claude" || m != "" || e != "" {
		t.Fatalf("it says it runs on %s %s %s", a, m, e)
	}
	dir := t.TempDir()
	s, err := sv.startBotOn("", "smithy", "codex", "gpt-y", "low", dir, "hello", "local")
	if err != nil || s.Bot != "smithy" || s.Agent != "codex" || s.Model != "gpt-y" || s.Effort != "low" {
		t.Fatalf("started on %s %s %s: %v", s.Agent, s.Model, s.Effort, err)
	}
	if s, err = sv.StartBot("smithy", dir, "hello", "local"); err != nil || s.Agent != "claude" {
		t.Errorf("the next conversation runs on %s: %v", s.Agent, err)
	}
	if _, err := sv.startBotOn("", "smithy", "nope", "", "", dir, "hello", "local"); err == nil {
		t.Error("an agent that does not exist was taken")
	}
}
