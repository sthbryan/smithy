package agents

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/catalog"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
)

// Ready is one agent smithy can drive: an installed CLI or an API provider with a stored key.
type Ready struct {
	Name    string `json:"name"`    // the session agent: a CLI name or api:<provider>
	Display string `json:"display"` // how the UIs name it: the catalog's name, or "<Provider> API"
	Kind    string `json:"kind"`    // cli or api
	Ready   bool   `json:"ready"`
	Detail  string `json:"detail"` // where it was found, or why it is missing
	Fix     string `json:"fix,omitempty"`
	// Installable says the app may run one of Ways for this agent (POST /v1/setup/agents/install).
	Installable bool `json:"installable,omitempty"`
	// Ways are how to install it with what this machine has, the one to propose first; Fix is its command.
	// Without any, Needs is the program that Fix takes and this machine lacks.
	Ways  []Way  `json:"ways,omitempty"`
	Needs string `json:"needs,omitempty"`
}

// ReadyDeps is what DetectReady looks at; DefaultReadyDeps reads this machine.
type ReadyDeps struct {
	LookPath func(string) (string, error)
	Getenv   func(string) string
	Stored   func(string) string
	Managers func() Managers // what an agent can be installed with; nil: nothing
	PathOnly bool            // look for CLIs on PATH only, not in the usual install folders (the demo)
}

// DefaultReadyDeps reads PATH, the environment and smithy auth.
func DefaultReadyDeps() ReadyDeps {
	return ReadyDeps{LookPath: exec.LookPath, Getenv: os.Getenv, Stored: auth.Stored, Managers: ThisManagers}
}

// InstallHint is the catalog's command for each CLI: the one to show where none of its Ways is there.
var InstallHint = func() map[string]string {
	m := map[string]string{}
	for _, a := range KnownCLIs {
		m[a.Name] = a.InstallOn(runtime.GOOS)
	}
	return m
}()

// apiName is how each API provider is written, for its "<Provider> API" display name.
var apiName = map[string]string{"anthropic": "Anthropic", "openai": "OpenAI", "gemini": "Gemini", "openrouter": "OpenRouter", "deepseek": "DeepSeek", "ollama": "Ollama"}

// DisplayName is how the TUI and the web name an agent: the catalog's name for a CLI,
// "<Provider> API" for api:<provider>[/model], else the name itself.
func DisplayName(name string) string {
	name = strings.TrimPrefix(name, "acp:")
	if p, ok := strings.CutPrefix(name, "api:"); ok {
		p, _, _ = strings.Cut(p, "/")
		if n := apiName[p]; n != "" {
			return n + " API"
		}
		if p != "" {
			return strings.ToUpper(p[:1]) + p[1:] + " API"
		}
	}
	if a, ok := catalog.Lookup(name); ok && a.Display != "" {
		return a.Display
	}
	return name
}

var apiKeyEnv = map[string]string{
	"anthropic":  "ANTHROPIC_API_KEY",
	"openai":     "OPENAI_API_KEY",
	"gemini":     "GEMINI_API_KEY",
	"openrouter": "OPENROUTER_API_KEY",
	"deepseek":   "DEEPSEEK_API_KEY",
}

// cliFolders are the install folders a daemon started outside a login shell may not have on PATH.
func cliFolders(cli string, getenv func(string) string) []string {
	home := getenv("HOME")
	if home == "" {
		return nil
	}
	var d []string
	if cli == "claude" {
		d = append(d, filepath.Join(home, ".claude", "local"))
	}
	d = append(d,
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, ".npm-global", "bin"),
		filepath.Join(home, ".bun", "bin"),
		filepath.Join(home, ".opencode", "bin"),
	)
	for _, p := range []string{getenv("PNPM_HOME"), filepath.Join(home, "Library", "pnpm"), filepath.Join(home, ".local", "share", "pnpm")} {
		if p != "" {
			d = append(d, filepath.Join(p, "bin"), p)
		}
	}
	return append(d, "/opt/homebrew/bin", "/home/linuxbrew/.linuxbrew/bin", "/usr/local/bin", miseShims(getenv))
}

// miseData is where mise keeps the tools it installs.
func miseData(getenv func(string) string) string {
	if d := getenv("MISE_DATA_DIR"); d != "" {
		return d
	}
	return filepath.Join(envOr(getenv, "XDG_DATA_HOME", filepath.Join(getenv("HOME"), ".local", "share")), "mise")
}

func miseShims(getenv func(string) string) string { return filepath.Join(miseData(getenv), "shims") }

// miseBin is the program itself of a CLI that mise installed, "" when mise did not. Its shim fails in a
// project whose mise.toml the person has not trusted, and agents work in all of them.
func miseBin(cli string, getenv func(string) string) string {
	a, _ := catalog.Lookup(cli)
	if a.Mise == "" || getenv("HOME") == "" {
		return ""
	}
	for _, v := range []string{"global", "latest"} { // links that mise moves with each update
		for _, in := range []string{"", "bin", "*", filepath.Join("*", "bin")} {
			l, _ := filepath.Glob(filepath.Join(miseData(getenv), "installs", a.Mise, v, in, a.Bin))
			if i := slices.IndexFunc(l, runs); i >= 0 {
				return l[i]
			}
		}
	}
	return ""
}

func runs(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0
}

// FindCLI is the path of cli's binary: PATH first, then the usual install folders.
func FindCLI(cli string, look func(string) (string, error), getenv func(string) string) (string, bool) {
	bin := Bin(cli)
	p, err := look(bin)
	if err == nil && filepath.Dir(p) != miseShims(getenv) {
		return p, true
	}
	if m := miseBin(cli, getenv); m != "" {
		return m, true
	}
	if err == nil {
		return p, true
	}
	for _, d := range cliFolders(cli, getenv) {
		if p := filepath.Join(d, bin); runs(p) {
			return p, true
		}
	}
	return "", false
}

// DetectReady lists every CLI in CLIs order (Claude Code first), then every API provider, each
// ready or missing with the one action that fixes it.
func DetectReady(d ReadyDeps) []Ready {
	var out []Ready
	has := sync.OnceValue(func() Managers { // asked only when there is something to install
		if d.Managers == nil {
			return Managers{}
		}
		return d.Managers()
	})
	for _, c := range CLIs {
		var p string
		var ok bool
		if d.PathOnly {
			var err error
			p, err = d.LookPath(Bin(c))
			ok = err == nil
		} else {
			p, ok = FindCLI(c, d.LookPath, d.Getenv)
		}
		if ok {
			out = append(out, Ready{Name: c, Display: DisplayName(c), Kind: "cli", Ready: true, Detail: p})
			continue
		}
		out = append(out, missing(c, Bin(c)+" not found", has()))
	}
	for _, p := range apiloop.Names() {
		r := Ready{Name: "api:" + p, Display: DisplayName("api:" + p), Kind: "api"}
		info, _ := apiloop.Lookup(p)
		svc := info.Service
		switch {
		case info.Custom && strings.TrimSpace(d.Stored(svc)) != "":
			r.Ready, r.Detail = true, info.BaseURL
		case svc == "":
			if path, err := d.LookPath("ollama"); err == nil {
				r.Ready, r.Detail = true, path
			} else {
				r.Detail, r.Fix = "ollama not found", "see ollama.com/download"
			}
		case strings.TrimSpace(d.Stored(svc)) != "":
			r.Ready, r.Detail = true, "smithy auth"
		default:
			r.Detail, r.Fix = "no key", "smithy auth set "+svc
			if env := apiKeyEnv[p]; env != "" && d.Getenv(env) != "" {
				r.Detail = env + " is set; Smithy's API loop reads only smithy auth"
			}
		}
		out = append(out, r)
	}
	return out
}

// missing is the row of a CLI that is not here, with how to install it with what m has.
func missing(cli, detail string, m Managers) Ready {
	r := Ready{Name: cli, Display: DisplayName(cli), Kind: "cli", Detail: detail, Fix: InstallHint[cli]}
	a, _ := catalog.Lookup(cli)
	if runtime.GOOS == "windows" { // its command is shown, and run by the person
		return r
	}
	if r.Ways = m.Ways(a); len(r.Ways) > 0 {
		r.Fix, r.Installable = r.Ways[0].Command, true
	} else {
		r.Needs = needs(a)
	}
	return r
}

// CLIPath is path with the folder of every CLI found off it appended, so a daemon started
// without the login shell's PATH still runs a CLI installed in a usual folder.
func CLIPath(path string, getenv func(string) string) string {
	look := func(bin string) (string, error) { return lookIn(path, bin) }
	parts := filepath.SplitList(path)
	for _, c := range CLIs {
		on, err := look(Bin(c))
		if err == nil && filepath.Dir(on) != miseShims(getenv) {
			continue
		}
		p, ok := FindCLI(c, look, getenv)
		switch {
		case !ok || p == on || slices.Contains(parts, filepath.Dir(p)):
		case err == nil: // before the shim it stands for
			parts = append([]string{filepath.Dir(p)}, parts...)
		default:
			parts = append(parts, filepath.Dir(p))
		}
	}
	return strings.Join(parts, string(os.PathListSeparator))
}

// DefaultCLI is the agent CLI smithy agent runs when none is named, "" when that is no CLI of the
// catalog: AGENT_CMD, a pool, a path, or nothing installed.
func DefaultCLI(getenv func(string) string) string {
	path := CLIPath(getenv("PATH"), getenv)
	c := ResolveCLI(getenv, func(bin string) bool { _, err := lookIn(path, bin); return err == nil })
	if !slices.Contains(CLIs, c) {
		return ""
	}
	return c
}

func lookIn(path, bin string) (string, error) {
	for _, d := range filepath.SplitList(path) {
		if p := filepath.Join(d, bin); runs(p) {
			return p, nil
		}
	}
	return "", exec.ErrNotFound
}
