package catalog

import (
	"slices"
	"testing"
)

func TestEveryAgentHasARungItsFieldsBack(t *testing.T) {
	t.Parallel()
	for _, a := range Known {
		switch a.Rung {
		case RungACP:
			if len(a.ACP) == 0 {
				t.Errorf("%s: rung acp without an ACP command", a.Name)
			}
		case RungHeadless:
		case RungPTY:
			if len(a.ACP) > 0 {
				t.Errorf("%s: rung pty but it speaks ACP", a.Name)
			}
		default:
			t.Errorf("%s: rung %q", a.Name, a.Rung)
		}
	}
}

func TestQwenAndFreeHandAreHarnesses(t *testing.T) {
	t.Parallel()
	q, ok := Lookup("qwen")
	if !ok || q.Bin != "qwen" || q.Rung != RungACP || len(q.ACP) != 2 || q.ACP[1] != "--acp" || q.Headless[len(q.Headless)-1] != "-p" {
		t.Errorf("qwen = %+v", q)
	}
	f, ok := Lookup("freehand")
	if !ok || f.Rung != RungACP || f.ACP[1] != "acp" || f.Headless[len(f.Headless)-1] != "-p" || f.JSONFlag[0] != "--json" {
		t.Errorf("freehand = %+v", f)
	}
}

func TestOnlyTheFieldsThatDiffer(t *testing.T) {
	t.Parallel()
	c, _ := Lookup("claude")
	if c.Hooks != HookClaude || len(c.Resume) == 0 || len(c.JSONFlag) == 0 {
		t.Errorf("claude = %+v", c)
	}
	if g, _ := Lookup("grok"); g.Hooks != "" || len(g.JSONFlag) != 0 {
		t.Errorf("grok sets fields it does not have: %+v", g)
	}
}

// Without --standalone these commands start OpenCode's shared background service when none runs, on the
// port the person's own OpenCode uses and with the environment smithy ran them in. (Its acp is private.)
func TestOpenCodeNeverStartsItsBackgroundService(t *testing.T) {
	a, _ := Lookup("opencode")
	for _, argv := range [][]string{a.Models, a.Login, a.HasSession} {
		if !slices.Contains(argv, "--standalone") {
			t.Errorf("%q would start opencode serve --service", argv)
		}
	}
}

// The command shown to a person has to run in the shell they have.
func TestInstallOnNamesACommandForThatSystem(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"claude":   "irm https://claude.ai/install.ps1 | iex",
		"opencode": "npm install -g @opencode/cli",
		"copilot":  "npm install -g @github/copilot", // npm's is the same everywhere
	} {
		a, _ := Lookup(name)
		if got := a.InstallOn("windows"); got != want {
			t.Errorf("%s on windows: %q, want %q", name, got, want)
		}
		if got := a.InstallOn("linux"); got != a.Install {
			t.Errorf("%s on linux: %q", name, got)
		}
	}
	if _, ok := Lookup("nope"); ok {
		t.Error("found an agent that does not exist")
	}
}

func TestNamesKeepsTheOrderOfPick(t *testing.T) {
	t.Parallel()
	if all := Names(nil); len(all) != len(Known) || all[0] != "claude" {
		t.Errorf("all = %q", all)
	}
	if got := Names(func(a Agent) bool { return a.Browser }); !slices.Equal(got, []string{"claude", "codex"}) {
		t.Errorf("signed in from the browser = %q", got)
	}
}

func TestKindOfANameOrAPath(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"": "", "custom": "custom", "claude": "claude", "/opt/bin/codex": "codex", "opencode.exe": "opencode", "/usr/bin/agent": "cursor",
	} {
		if got := Kind(in); got != want {
			t.Errorf("Kind(%q) = %q, want %q", in, got, want)
		}
	}
}
