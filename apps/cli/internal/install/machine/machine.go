// Package machine is `smithy setup machine`: the binary that runs it, with the files beside it,
// becomes this machine's smithy, in the layout install.sh uses. The desktop app runs it from the
// copy it carries.
package machine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/skills"
	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/x/fsx"
)

// Result is what --json prints when it worked.
type Result struct {
	OK      bool   `json:"ok"`
	Version string `json:"version"`
	Bin     string `json:"bin"`
	// Path is added, already or skipped.
	Path string `json:"path"`
	// Skills is how many agents' skills folders got the skills.
	Skills int `json:"skills"`
	// Daemon is started, restarted or running.
	Daemon string `json:"daemon"`
	// Brew is Homebrew's smithy, "" without one.
	Brew     string   `json:"brew"`
	Warnings []string `json:"warnings"`
}

// Check is what --check prints about another smithy command on this machine.
type Check struct {
	OK bool `json:"ok"`
	// Version is this smithy's, Installed the other one's ("" when it does not run).
	Version   string `json:"version"`
	Installed string `json:"installed"`
	// Older says the other one is an older release, so running it would be a step back; Update is the
	// command that updates it where it came from.
	Older  bool   `json:"older"`
	Update string `json:"update"`
	// Reads says this smithy can read what is saved on this machine, so --replace-newer would do it: a
	// newer one may have changed how chats or keys are kept.
	Reads bool `json:"reads"`
}

type failure struct {
	OK    bool   `json:"ok"`
	Busy  int    `json:"busy,omitempty"`
	Error string `json:"error"`
}

// busyError says a daemon that has to restart has work in it.
type busyError struct {
	n    int
	what string
}

func (e busyError) Error() string { return e.what }

const installLine = "curl -fsSL https://raw.githubusercontent.com/sthbryan/smithy/main/install.sh | sh"

// check compares the smithy command cmd with version, this one's. A development build and a copy that
// is as new are never older.
func check(cmd, version string) Check {
	c := Check{OK: true, Version: version, Installed: versionAt(cmd), Reads: reads()}
	if c.Older = layout.Newer(version, c.Installed); !c.Older {
		return c
	}
	a, _ := os.Stat(cmd)
	b, _ := os.Stat(layout.Link())
	switch {
	case layout.Homebrew(cmd) != "":
		c.Update = layout.BrewUpgrade
	case a != nil && b != nil && os.SameFile(a, b):
		c.Update = "smithy update"
	default:
		c.Update = installLine
	}
	return c
}

// reads reports whether this smithy can read the chats and keys on this machine.
func reads() bool { return store.Readable(store.DefaultPath()) && auth.Readable() }

// setup is one run; the funcs are what it does outside the file system (tests replace them).
type setup struct {
	version string
	exe     string // the binary that runs, links resolved
	log     io.Writer
	force   bool
	replace bool // also a newer smithy: the person asked for this one
	skills  bool

	running   func() *daemon.Info
	versionOf func(*daemon.Info) string
	workOf    func(*daemon.Info) (int, bool)
	restartOn func(string, io.Writer) (*daemon.Info, error)
	install   func(version string, out io.Writer) (int, error)
	brewDirs  []string
}

// Main runs `smithy setup machine`.
func Main(args []string, version string) int {
	asJSON, s := false, setup{version: strings.TrimPrefix(version, "v"), log: os.Stderr, skills: true,
		running: daemon.Running, versionOf: daemon.VersionOf, workOf: daemon.WorkOf, restartOn: daemon.RestartOn,
		install: func(v string, out io.Writer) (int, error) {
			return skills.InstallRelease(v, nil, out)
		},
		// Homebrew's folders for each platform, for a PATH without them.
		brewDirs: []string{"/opt/homebrew/bin", "/usr/local/bin", "/home/linuxbrew/.linuxbrew/bin"}}
	for i, a := range args {
		switch a {
		case "--check":
			if len(args) != i+2 {
				fmt.Fprintln(os.Stderr, "smithy setup machine: --check takes the path of a smithy command, and nothing after it")
				return 2
			}
			_ = json.NewEncoder(os.Stdout).Encode(check(args[i+1], s.version))
			return 0
		case "--json":
			asJSON = true
		case "--no-skills":
			s.skills = false
		case "--force":
			s.force = true
		case "--replace-newer":
			s.replace = true
		default:
			fmt.Fprintf(os.Stderr, "smithy setup machine: unexpected argument %s\n", a)
			return 2
		}
	}
	daemon.UseLoginPath()
	exe, err := os.Executable()
	if err == nil {
		s.exe, err = filepath.EvalSymlinks(exe)
	}
	var r Result
	if err == nil {
		r, err = s.run()
	}
	return report(r, err, asJSON, os.Stdout, os.Stderr)
}

func report(r Result, err error, asJSON bool, out, errw io.Writer) int {
	if err != nil {
		if asJSON {
			f := failure{Error: err.Error()}
			var b busyError
			if errors.As(err, &b) {
				f.Busy = b.n
			}
			_ = json.NewEncoder(out).Encode(f)
		} else {
			fmt.Fprintln(errw, "smithy setup machine:", err)
		}
		return 1
	}
	if asJSON {
		_ = json.NewEncoder(out).Encode(r)
		return 0
	}
	for _, w := range r.Warnings {
		fmt.Fprintln(errw, "note:", w)
	}
	fmt.Fprintf(out, "Smithy %s is ready: %s (daemon %s)\n", r.Version, r.Bin, r.Daemon)
	if r.Path == "added" {
		fmt.Fprintln(out, "Open a new terminal and type smithy.")
	}
	return 0
}

func (s *setup) say(f string, a ...any) { fmt.Fprintf(s.log, "smithy setup: "+f+"\n", a...) }

func (s *setup) run() (Result, error) {
	r := Result{OK: true, Version: s.version, Bin: layout.Link(), Warnings: []string{}}
	warn := func(f string, a ...any) { r.Warnings = append(r.Warnings, fmt.Sprintf(f, a...)) }
	if _, ok := layout.Semver(s.version); !ok {
		return r, fmt.Errorf("this Smithy (%s) is not a release, so it cannot install itself; run it from a release", s.version)
	}
	var brewV string
	r.Brew, brewV = s.homebrew()
	have := versionAt(layout.Link())

	if s.replace && !reads() {
		return r, fmt.Errorf("a newer Smithy changed how your chats or keys are saved, and %s cannot read them, so nothing was changed", s.version)
	}

	// Which smithy this machine runs from now on: the newest here, unless the person asked for this one.
	// Only this binary is ever copied.
	copyIt := false
	switch {
	case have == "dev":
		r.Version = have
		warn("%s is a development build of Smithy; it was left as it is", r.Bin)
	case layout.Newer(have, s.version) && !s.replace:
		r.Version = have
		warn("a newer Smithy (%s) is installed; it was kept", have)
	case s.onPath() != "":
		r.Bin = s.onPath() // the command already leads to this very binary
	case layout.Newer(brewV, s.version) && !s.replace, have == "" && brewV == s.version:
		r.Bin, r.Version = r.Brew, brewV
	default:
		copyIt = true
		if r.Brew != "" && brewV != s.version {
			hint := ""
			if layout.Newer(s.version, brewV) {
				hint = "; to update that one: " + layout.BrewUpgrade
			}
			warn("Homebrew's Smithy %s (%s) was left as it is, and %s was installed next to it%s", brewV, r.Brew, s.version, hint)
		}
	}

	i := s.running()
	r.Daemon = "started"
	if i != nil {
		r.Daemon = "restarted"
		switch v := strings.TrimPrefix(s.versionOf(i), "v"); {
		case s.replace && v != r.Version:
		case r.Version == "dev" && layout.Newer(s.version, v): // the app cannot use that older one
		case v != "" && daemon.SameVersion(v, r.Version):
			r.Daemon = "running"
		case layout.Newer(v, r.Version):
			r.Daemon = "running"
			warn("the daemon that runs is newer (%s); it was kept", v)
		}
	}
	if r.Daemon == "restarted" && !s.force {
		if n, busy := s.workOf(i); busy {
			return r, working(n)
		}
	}

	if copyIt {
		missing, err := s.place()
		if err != nil {
			return r, err
		}
		for _, m := range missing {
			warn("%s", m)
		}
	}
	var err error
	if r.Path, err = s.path(r.Bin); err != nil {
		warn("%s could not be added to PATH: %v", filepath.Dir(r.Bin), err)
	} else if r.Path == "skipped" {
		warn("to type smithy in a terminal, add %s to your user PATH (System Properties > Environment Variables)", filepath.Dir(r.Bin))
	}
	if r.Daemon != "running" {
		s.say("starting the daemon")
		i, err := s.restartOn(r.Bin, s.log)
		if err != nil {
			return r, fmt.Errorf("Smithy %s is installed, but %w", r.Version, err) //nolint:staticcheck // Smithy is a name
		}
		if v := s.versionOf(i); !daemon.SameVersion(v, r.Version) {
			return r, fmt.Errorf("Smithy %s is installed, but %s is what runs; type smithy stop in a terminal and try again", r.Version, v) //nolint:staticcheck // Smithy is a name
		}
	}
	if _, ok := layout.Semver(r.Version); s.skills && ok {
		s.say("installing the skills")
		n, err := s.install(r.Version, s.log)
		switch r.Skills = n; {
		case errors.Is(err, skills.ErrNoHarness):
			s.say("no coding agent was found, so the skills were not installed; one you install from Smithy gets them, or run: smithy skills install")
		case err != nil:
			warn("the skills were not installed (%v); try again with: smithy skills install", err)
		}
	}
	return r, nil
}

func working(n int) error {
	switch n {
	case 0:
		return busyError{1, "Smithy is running a workflow or a background job"}
	case 1:
		return busyError{1, "1 session is working"}
	}
	return busyError{n, fmt.Sprintf("%d sessions are working", n)}
}

// onPath is the smithy command on PATH when it leads to the binary that runs: the Homebrew cask
// links it to the app's own copy.
func (s *setup) onPath() string {
	p, err := exec.LookPath(layout.Exe())
	if err != nil {
		for _, d := range s.brewDirs {
			if c := filepath.Join(d, layout.Exe()); fsx.Exists(c) {
				p = c
				break
			}
		}
	}
	if real, err := filepath.EvalSymlinks(p); p == "" || err != nil || real != s.exe {
		return ""
	}
	return p
}

// homebrew finds the formula's smithy command and its version.
func (s *setup) homebrew() (string, string) {
	for _, d := range append(filepath.SplitList(os.Getenv("PATH")), s.brewDirs...) {
		c := filepath.Join(d, layout.Exe())
		if v := layout.Homebrew(c); v != "" {
			return c, v
		}
	}
	return "", ""
}

// versionAt is the version of the installed smithy command cmd, "dev" for a development build; "" when
// there is none, or it does not run, so it may be replaced.
func versionAt(cmd string) string {
	if !fsx.Exists(cmd) {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, cmd, "version").Output() // #nosec G204 -- the installed smithy
	if err != nil {
		return ""
	}
	v := strings.TrimPrefix(strings.TrimSpace(string(b)), "v")
	if _, ok := layout.Semver(v); !ok && v != "dev" {
		return ""
	}
	return v
}

// helpers are the programs beside smithy, and what is missing without each.
var helpers = []struct{ name, without string }{
	{"smithy-md", "plans show plain markdown"},
	{"smithy-ai", "no model API can be reached, only agent CLIs"},
	{"rg", "code search uses git instead"},
}

// place copies the running binary and its helpers to versions/<version>, points the command at them
// and drops the versions before the one it replaces. It returns a line per helper this copy lacks.
func (s *setup) place() (missing []string, err error) {
	src, dst := filepath.Dir(s.exe), filepath.Join(layout.VersionsDir(), s.version)
	bin := layout.BinDir()
	cant := func(err error) ([]string, error) {
		return nil, fmt.Errorf("Smithy could not be installed: %w", err) //nolint:staticcheck // Smithy is a name
	}
	for _, d := range []string{dst, bin} {
		if err := os.MkdirAll(d, 0o755); err != nil { // #nosec G301 -- programs, not secrets
			return cant(err)
		}
	}
	prev := ""
	if real, err := filepath.EvalSymlinks(layout.Link()); err == nil {
		prev = filepath.Base(filepath.Dir(real))
	}
	s.say("copying Smithy %s to %s", s.version, dst)
	x := strings.TrimPrefix(layout.Exe(), "smithy")
	main := filepath.Join(dst, layout.Exe())
	if err := place(s.exe, main, 0o755); err != nil {
		return cant(err)
	}
	programs := []string{main}
	for _, h := range helpers {
		from := filepath.Join(src, h.name+x)
		if !fsx.Exists(from) {
			missing = append(missing, "this copy of Smithy has no "+h.name+": "+h.without)
			continue
		}
		p := filepath.Join(dst, h.name+x)
		if err := place(from, p, 0o755); err != nil {
			return cant(err)
		}
		programs = append(programs, p)
	}
	for _, l := range []string{"LICENSE", "ripgrep-LICENSE.txt", skills.SkillsArchive} {
		if from := filepath.Join(src, l); fsx.Exists(from) {
			if err := place(from, filepath.Join(dst, l), 0o644); err != nil {
				return cant(err)
			}
		}
	}
	if runtime.GOOS == "darwin" { // a copy made by a downloaded app may be marked as downloaded too
		_ = exec.Command("/usr/bin/xattr", append([]string{"-d", "com.apple.quarantine"}, programs...)...).Run() // #nosec G204 -- our own files
	}
	if runtime.GOOS == "windows" {
		for _, p := range append(programs, main) {
			if err := place(p, filepath.Join(bin, filepath.Base(p)), 0o755); err != nil {
				return cant(err)
			}
		}
		if err := place(main, filepath.Join(bin, "smt"+x), 0o755); err != nil {
			return cant(err)
		}
	} else {
		for _, n := range []string{"smithy", "smt"} {
			if err := link(main, filepath.Join(bin, n)); err != nil {
				return cant(err)
			}
		}
	}
	prune(layout.VersionsDir(), s.version, prev)
	// The marker lets uninstall --purge know the folder is smithy's.
	if h := layout.Home(); !fsx.Exists(h) {
		_ = fsx.WriteAtomic(filepath.Join(h, ".smithy-home"), nil, 0o600)
	}
	return missing, nil
}

// place makes dst a copy of src. It never writes into the file at dst, which may be running: the new
// one takes its name. Windows refuses that for a running program but lets it be renamed away.
func place(src, dst string, perm os.FileMode) error {
	old := dst + ".old"
	_ = os.Remove(old) // left by an earlier run, while it ran
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if have, err := os.ReadFile(dst); err == nil && bytes.Equal(have, b) {
		return os.Chmod(dst, perm)
	}
	if err = fsx.WriteAtomic(dst, b, perm); err == nil || runtime.GOOS != "windows" {
		return err
	}
	if rerr := os.Rename(dst, old); rerr != nil {
		return err
	}
	if err := fsx.WriteAtomic(dst, b, perm); err != nil {
		_ = os.Rename(old, dst)
		return err
	}
	_ = os.Remove(old)
	return nil
}

// link points at target from path, replacing what is there in one step.
func link(target, path string) error {
	tmp := fmt.Sprintf("%s.%d.tmp", path, os.Getpid())
	_ = os.Remove(tmp)
	if err := os.Symlink(target, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// prune keeps version and prev (else the newest other one), as install.sh does; a folder not named
// like a version stays.
func prune(dir, version, prev string) {
	es, _ := os.ReadDir(dir)
	var old []string
	for _, e := range es {
		if _, ok := layout.Semver(e.Name()); ok && e.IsDir() && e.Name() != version {
			old = append(old, e.Name())
		}
	}
	if !slices.Contains(old, prev) {
		prev = ""
		for _, v := range old {
			if prev == "" || layout.Newer(v, prev) {
				prev = v
			}
		}
	}
	for _, v := range old {
		if v != prev {
			_ = os.RemoveAll(filepath.Join(dir, v))
		}
	}
}

// path puts bin's folder on PATH for new terminals.
func (s *setup) path(bin string) (string, error) {
	if found, err := exec.LookPath(layout.Exe()); err == nil {
		a, aerr := filepath.EvalSymlinks(found)
		b, berr := filepath.EvalSymlinks(bin)
		if aerr == nil && berr == nil && a == b {
			return "already", nil
		}
	}
	if bin != layout.Link() {
		return "already", nil // Homebrew's folder: its own setup put it there
	}
	if runtime.GOOS == "windows" {
		if layout.OnPath(filepath.Dir(bin)) {
			return "already", nil
		}
		return "skipped", nil
	}
	_, added, err := agents.AddPath()
	switch {
	case err != nil:
		return "skipped", err
	case added:
		return "added", nil
	}
	return "already", nil
}
