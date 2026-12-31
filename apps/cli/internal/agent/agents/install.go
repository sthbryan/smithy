package agents

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/catalog"
)

// Way is one way to install an agent CLI here: with a package manager this machine has, or its maker's script.
type Way struct {
	With    string `json:"with"` // mise, brew, pnpm, npm, uv or maker
	Command string `json:"command"`
}

// Managers are the programs this machine can install an agent with.
type Managers struct {
	Mise, Brew, Pnpm, Uv, Curl bool
	Npm                        string // its global install, for a folder that can be written and is looked in; "" without npm
}

const npmGlobal = "npm install -g"

// Ways are the ways to install a with what m has, the one to propose first: what the person already manages
// their tools with, and the maker's script when there is nothing else (docs/harnesses.md, Install an agent).
func (m Managers) Ways(a catalog.Agent) (out []Way) {
	add := func(ok bool, with, command string) {
		if ok {
			out = append(out, Way{with, command})
		}
	}
	pkg := a.Npm
	if p, ok := strings.CutPrefix(a.Install, npmGlobal+" "); ok {
		pkg = p
	}
	add(m.Mise && a.Mise != "", "mise", "mise use -g "+a.Mise)
	add(m.Brew && a.Brew != "", "brew", "brew install "+a.Brew)
	pnpm := "pnpm add -g "
	if a.Builds {
		pnpm += "--allow-build=" + pkg + " "
	}
	add(m.Pnpm && pkg != "", "pnpm", pnpm+pkg)
	add(m.Npm != "" && pkg != "", "npm", m.Npm+" "+pkg)
	add(m.Uv && strings.HasPrefix(a.Install, "uv "), "uv", a.Install)
	add(m.Curl && strings.HasPrefix(a.Install, "curl "), "maker", a.Install)
	return out
}

// InstallCommand is the shell command that installs agent CLI name the way with ("" for the first one), and
// whether smithy may run it: only one of its Ways, and on Windows none, since there is no shell here to run it in.
func InstallCommand(name, with string, m Managers) (string, bool) {
	a, ok := catalog.Lookup(name)
	if !ok || runtime.GOOS == "windows" {
		return "", false
	}
	ways := m.Ways(a)
	i := slices.IndexFunc(ways, func(w Way) bool { return with == "" || w.With == with })
	if i < 0 {
		return "", false
	}
	return ways[i].Command, true
}

// needs is the program that a's install command takes and this machine lacks, "" for one that only names a page.
func needs(a catalog.Agent) string {
	p, _, _ := strings.Cut(a.Install, " ")
	if p == "see" {
		return ""
	}
	return p
}

// managerFolders are where the package managers are on a machine whose daemon has a short PATH.
func managerFolders(getenv func(string) string) []string {
	home := getenv("HOME")
	out := []string{"/opt/homebrew/bin", "/home/linuxbrew/.linuxbrew/bin", "/usr/local/bin"}
	if home == "" {
		return out
	}
	return append([]string{filepath.Join(home, ".local", "bin"), miseShims(getenv)}, out...)
}

// ManagerPath is path with the folders of the package managers after it: what an install runs with.
func ManagerPath(path string, getenv func(string) string) string {
	parts := filepath.SplitList(path)
	for _, d := range managerFolders(getenv) {
		if !slices.Contains(parts, d) {
			parts = append(parts, d)
		}
	}
	return strings.Join(parts, string(os.PathListSeparator))
}

// FindManagers reads what this machine has. run gives what a command prints, "" when it fails.
func FindManagers(getenv func(string) string, run func(path, bin string, args ...string) string) Managers {
	path := ManagerPath(getenv("PATH"), getenv)
	have := func(bin string) bool { _, err := lookIn(path, bin); return err == nil }
	m := Managers{Mise: have("mise"), Brew: have("brew"), Uv: have("uv"), Curl: have("curl")}
	if have("npm") {
		m.Npm = npmGlobal
		// A system's own npm installs where only root writes; ~/.local is where the makers' scripts go too.
		if p := run(path, "npm", "prefix", "-g"); p == "" || !writable(filepath.Join(p, "lib", "node_modules")) || !lookedIn(filepath.Join(p, "bin"), getenv) {
			m.Npm += " --prefix ~/.local"
		}
	}
	if have("pnpm") { // it says where its commands go only once `pnpm setup` gave it a folder
		p := run(path, "pnpm", "bin", "-g")
		m.Pnpm = p != "" && lookedIn(p, getenv)
	}
	return m
}

// lookedIn reports whether smithy finds a command in dir.
func lookedIn(dir string, getenv func(string) string) bool {
	return slices.Contains(filepath.SplitList(getenv("PATH")), dir) || slices.Contains(cliFolders("", getenv), dir)
}

// writable reports whether this user can write in dir, or in the nearest folder above it that there is.
func writable(dir string) bool {
	for {
		if _, err := os.Stat(dir); err == nil {
			break
		}
		up := filepath.Dir(dir)
		if up == dir {
			return false
		}
		dir = up
	}
	d, err := os.MkdirTemp(dir, ".smithy-")
	if err != nil {
		return false
	}
	_ = os.Remove(d)
	return true
}

// managersFor is how long what the package managers said counts: asking them takes a moment each.
const managersFor = time.Minute

// managersWait is how long a caller waits for the first answer. npm can take seconds on a slow machine, and
// the page that shows the agents, or another computer that asks who is here, must not wait for it.
const managersWait = 700 * time.Millisecond

// asker keeps the last answer of the package managers and asks again behind the caller's back.
type asker struct {
	mu     sync.Mutex
	at     time.Time
	m      Managers
	asking chan struct{} // closed when the question on its way is answered; nil when there is none
}

// get is the last answer, however old, while a newer one is on its way; the first time it waits for it, and
// after wait goes on with quick, which asks nobody.
func (a *asker) get(find, quick func() Managers, wait time.Duration) Managers {
	a.mu.Lock()
	if a.asking == nil && time.Since(a.at) > managersFor {
		done := make(chan struct{})
		a.asking = done
		go func() {
			m := find()
			a.mu.Lock()
			a.m, a.at, a.asking = m, time.Now(), nil
			a.mu.Unlock()
			close(done)
		}()
	}
	m, known, asking := a.m, !a.at.IsZero(), a.asking
	a.mu.Unlock()
	if known {
		return m
	}
	select {
	case <-asking:
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.m
	case <-time.After(wait):
		return quick()
	}
}

var said asker

// ThisManagers is FindManagers for this machine.
func ThisManagers() Managers {
	if runtime.GOOS == "windows" {
		return Managers{}
	}
	return said.get(
		func() Managers { return FindManagers(os.Getenv, askManager) },
		// Without an answer npm installs in ~/.local, which works anywhere, and pnpm is left out.
		func() Managers { return FindManagers(os.Getenv, func(string, string, ...string) string { return "" }) },
		managersWait)
}

func askManager(path, bin string, args ...string) string {
	p, err := lookIn(path, bin)
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p, args...) // #nosec G204 -- npm or pnpm, with fixed arguments
	cmd.Env = append(Scrub(os.Environ()), "PATH="+path)
	cmd.Dir, _ = os.UserHomeDir()
	b, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
