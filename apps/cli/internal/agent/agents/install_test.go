package agents

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/catalog"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

func with(ws []Way) string {
	var out []string
	for _, w := range ws {
		out = append(out, w.With)
	}
	return strings.Join(out, " ")
}

// What the person has comes before the maker's script, in this order.
func TestWaysToInstallInOrder(t *testing.T) {
	t.Parallel()
	all := Managers{Mise: true, Brew: true, Pnpm: true, Uv: true, Curl: true, Npm: npmGlobal}
	for name, want := range map[string]string{
		"claude": "mise brew pnpm npm maker", "opencode": "mise brew pnpm npm maker", "agy": "mise brew maker",
		"cursor": "brew maker", "grok": "mise maker", "qwen": "brew pnpm npm", "pi": "mise brew pnpm npm", "freehand": "uv", "dsh": "",
	} {
		a, _ := catalog.Lookup(name)
		if got := with(all.Ways(a)); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	c, _ := catalog.Lookup("claude")
	for want, m := range map[string]Managers{
		"mise use -g claude":              all,
		"brew install --cask claude-code": {Brew: true, Npm: npmGlobal, Curl: true},
		"pnpm add -g --allow-build=@anthropic-ai/claude-code @anthropic-ai/claude-code": {Pnpm: true, Npm: npmGlobal},
		"npm install -g --prefix ~/.local @anthropic-ai/claude-code":                    {Npm: npmGlobal + " --prefix ~/.local", Curl: true},
		"curl -fsSL https://claude.ai/install.sh | bash":                                {Curl: true},
	} {
		if ws := m.Ways(c); len(ws) == 0 || ws[0].Command != want {
			t.Errorf("%+v, want %q first", ws, want)
		}
	}
	if ws := (Managers{Pnpm: true}).Ways(catalog.Agent{Npm: "@openai/codex"}); ws[0].Command != "pnpm add -g @openai/codex" {
		t.Errorf("%+v", ws)
	}
}

func TestOnlyAWayThereIsRuns(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("no shell to run them in")
	}
	m := Managers{Mise: true, Curl: true}
	for _, c := range []struct{ name, with, want string }{
		{"codex", "", "mise use -g codex"}, {"codex", "maker", "curl -fsSL https://chatgpt.com/codex/install.sh | sh"},
		{"codex", "npm", ""}, {"codex", "rm -rf ~", ""}, {"dsh", "", ""}, {"nope", "", ""},
	} {
		if got, ok := InstallCommand(c.name, c.with, m); got != c.want || ok != (c.want != "") {
			t.Errorf("%s with %q: %q %v", c.name, c.with, got, ok)
		}
	}
}

// Without any way the row says which program is missing, and has no button.
func TestAMissingAgentSaysWhatItNeeds(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the command is only shown there")
	}
	for name, want := range map[string]string{"claude": "curl", "qwen": "npm", "freehand": "uv", "dsh": ""} {
		if r := missing(name, "", Managers{}); r.Needs != want || r.Installable || r.Fix == "" {
			t.Errorf("%s: %+v", name, r)
		}
	}
	r := readyByName(DetectReady(ReadyDeps{LookPath: func(string) (string, error) { return "", os.ErrNotExist }, Getenv: func(string) string { return "" }, Stored: func(string) string { return "" },
		Managers: func() Managers { return Managers{Brew: true, Curl: true} }}))["claude"]
	if !r.Installable || r.Fix != "brew install --cask claude-code" || with(r.Ways) != "brew maker" || r.Needs != "" {
		t.Fatalf("%+v", r)
	}
}

func TestFindManagers(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	bin := filepath.Join(home, "tools")
	env := func(k string) string { return map[string]string{"HOME": home, "PATH": bin}[k] }
	for _, b := range []string{"npm", "pnpm", "curl"} {
		os.MkdirAll(bin, 0o755)
		testkit.Exe(filepath.Join(bin, b), "#!/bin/sh\n")
	}
	os.MkdirAll(filepath.Join(home, ".local", "bin"), 0o755)
	testkit.Exe(filepath.Join(home, ".local", "bin", "mise"), "#!/bin/sh\n")
	says := func(npm, pnpm string) func(string, string, ...string) string {
		return func(_, b string, _ ...string) string { return map[string]string{"npm": npm, "pnpm": pnpm}[b] }
	}
	m := FindManagers(env, says(filepath.Join(home, ".npm-global"), bin))
	if !m.Mise || !m.Curl || !m.Pnpm || m.Npm != "npm install -g" {
		t.Fatalf("mise off the PATH, npm and pnpm with folders smithy looks in: %+v", m)
	}
	locked := filepath.Join(home, "locked")
	os.MkdirAll(locked, 0o555)
	for why, prefix := range map[string]string{"not looked in": filepath.Join(home, "elsewhere"), "does not say": "", "not writable": locked} {
		if m := FindManagers(env, says(prefix, "")); m.Npm != "npm install -g --prefix ~/.local" || m.Pnpm {
			t.Errorf("%s: %+v", why, m)
		}
	}
	if p := ManagerPath(bin, env); !strings.HasPrefix(p, bin) || !strings.Contains(p, filepath.Join(home, ".local", "bin")) || ManagerPath(p, env) != p {
		t.Errorf("%q", p)
	}
	if writable(locked) && os.Getuid() != 0 {
		t.Error("a folder of somebody else")
	}
}

// mise's shims refuse to run in a project whose settings are not trusted, so smithy runs the program itself.
func TestAnAgentOfMiseIsNotItsShim(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	data := filepath.Join(home, ".local", "share", "mise")
	shims := filepath.Join(data, "shims")
	for _, d := range []string{shims, filepath.Join(data, "installs", "claude", "2.1.0"), filepath.Join(data, "installs", "codex", "0.180.0", "bin")} {
		os.MkdirAll(d, 0o755)
	}
	for _, f := range []string{"shims/claude", "shims/codex", "shims/qwen", "installs/claude/2.1.0/claude", "installs/codex/0.180.0/bin/codex"} {
		testkit.Exe(filepath.Join(data, f), "#!/bin/sh\n")
	}
	os.Symlink("2.1.0", filepath.Join(data, "installs", "claude", "latest"))
	os.Symlink("0.180.0", filepath.Join(data, "installs", "codex", "latest"))
	env := func(k string) string { return map[string]string{"HOME": home}[k] }
	claude := filepath.Join(data, "installs", "claude", "latest")
	codex := filepath.Join(data, "installs", "codex", "latest", "bin")
	for _, path := range []string{t.TempDir(), shims} {
		look := func(b string) (string, error) { return lookIn(path, b) }
		for cli, want := range map[string]string{"claude": filepath.Join(claude, "claude"), "codex": filepath.Join(codex, "codex"), "qwen": filepath.Join(shims, "qwen")} {
			if got, ok := FindCLI(cli, look, env); !ok || got != want {
				t.Errorf("PATH %s, %s: %q %v", path, cli, got, ok)
			}
		}
		all := CLIPath(path, env)
		if p, err := lookIn(all, "claude"); err != nil || p != filepath.Join(claude, "claude") {
			t.Errorf("a run with %q takes %q", all, p)
		}
	}
	own := t.TempDir()
	testkit.Exe(filepath.Join(own, "claude"), "#!/bin/sh\n")
	if got, _ := FindCLI("claude", func(b string) (string, error) { return lookIn(own, b) }, env); got != filepath.Join(own, "claude") {
		t.Errorf("what PATH has goes first: %q", got)
	}
}

func TestManagersDoNotHoldTheCaller(t *testing.T) {
	var a asker
	answer := make(chan Managers)
	find := func() Managers { return <-answer }
	quick := func() Managers { return Managers{Npm: "quick"} }
	if m := a.get(find, quick, time.Millisecond); m.Npm != "quick" {
		t.Fatalf("a slow first answer gave %+v, want the quick one", m)
	}
	go func() { answer <- Managers{Npm: "asked"} }()
	if m := a.get(find, quick, time.Minute); m.Npm != "asked" {
		t.Fatalf("the question on its way gave %+v, want its answer", m)
	}
	a.mu.Lock()
	a.at = time.Now().Add(-2 * managersFor)
	a.mu.Unlock()
	if m := a.get(find, quick, time.Minute); m.Npm != "asked" {
		t.Fatalf("an old answer gave %+v while it is asked again, want the old one at once", m)
	}
	answer <- Managers{Npm: "again"}
	for m := (Managers{}); m.Npm != "again"; m = a.get(find, quick, time.Minute) {
		time.Sleep(time.Millisecond)
	}
}
