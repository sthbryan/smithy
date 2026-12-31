//go:build !windows

package machine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/skills"
	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
)

// program writes a smithy that answers version.
func program(t *testing.T, path, version string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho "+version+"\n"), 0o755); err != nil { // #nosec G306 -- a program
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return real
}

// box is a fresh home with a bundle of version 0.33.0 and a daemon that only remembers.
type box struct {
	*setup
	daemonV string // "" when none runs
	working int
	started []string
}

func newBox(t *testing.T) *box {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SMITHY_HOME", filepath.Join(home, ".smithy"))
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_BIN_HOME", "")
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", "/usr/bin:/bin")
	b := &box{}
	b.setup = &setup{version: "0.33.0", exe: program(t, filepath.Join(home, "app", "cli", "smithy"), "0.33.0"), log: io.Discard, skills: true,
		running: func() *daemon.Info {
			if b.daemonV == "" {
				return nil
			}
			return &daemon.Info{PID: 1}
		},
		versionOf: func(*daemon.Info) string { return b.daemonV },
		workOf:    func(*daemon.Info) (int, bool) { return b.working, b.working > 0 },
		restartOn: func(exe string, _ io.Writer) (*daemon.Info, error) {
			b.started = append(b.started, exe)
			b.daemonV = versionAt(exe)
			return &daemon.Info{PID: 2}, nil
		},
		install: func(string, io.Writer) (int, error) { return 3, nil },
	}
	program(t, filepath.Join(home, "app", "cli", "rg"), "rg")
	program(t, filepath.Join(home, "app", "cli", skills.SkillsArchive), "skills")
	return b
}

func (b *box) must(t *testing.T) Result {
	t.Helper()
	r, err := b.run()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func warned(r Result, what string) bool {
	return slices.ContainsFunc(r.Warnings, func(w string) bool { return strings.Contains(w, what) })
}

func TestFreshInstallThenAgain(t *testing.T) {
	b := newBox(t)
	r := b.must(t)
	if r.Version != "0.33.0" || r.Bin != layout.Link() || r.Path != "added" || r.Skills != 3 || r.Daemon != "started" || r.Brew != "" {
		t.Fatalf("%+v", r)
	}
	if v := versionAt(layout.Link()); v != "0.33.0" {
		t.Fatalf("the command answers %q", v)
	}
	if !warned(r, "no smithy-ai") || warned(r, "no rg") {
		t.Fatalf("the missing helpers are named: %q", r.Warnings)
	}
	if _, err := os.Stat(filepath.Join(layout.VersionsDir(), "0.33.0", skills.SkillsArchive)); err != nil {
		t.Fatalf("the skills did not come along: %v", err)
	}
	rec, _ := os.ReadFile(layout.PathRecord())
	if strings.TrimSpace(string(rec)) != filepath.Join(layout.UserHome(), ".zshrc") {
		t.Fatalf("uninstall would not find the PATH line: %q", rec)
	}
	rc, _ := os.ReadFile(filepath.Join(layout.UserHome(), ".zshrc"))
	r = b.must(t)
	again, _ := os.ReadFile(filepath.Join(layout.UserHome(), ".zshrc"))
	if r.Path != "already" || r.Daemon != "running" || !bytes.Equal(rc, again) || len(b.started) != 1 {
		t.Fatalf("a second run changed something: %+v %d", r, len(b.started))
	}
}

func TestReplacesAnOlderOneAndKeepsIt(t *testing.T) {
	b := newBox(t)
	for _, v := range []string{"0.30.0", "0.31.0", "0.32.0", "mine"} {
		program(t, filepath.Join(layout.VersionsDir(), v, "smithy"), v)
	}
	if err := os.MkdirAll(layout.BinDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := link(filepath.Join(layout.VersionsDir(), "0.31.0", "smithy"), layout.Link()); err != nil {
		t.Fatal(err)
	}
	b.daemonV = "0.31.0"
	r := b.must(t)
	if r.Daemon != "restarted" || versionAt(layout.Link()) != "0.33.0" || b.started[0] != layout.Link() {
		t.Fatalf("%+v", r)
	}
	es, _ := os.ReadDir(layout.VersionsDir())
	var left []string
	for _, e := range es {
		left = append(left, e.Name())
	}
	if fmt.Sprint(left) != "[0.31.0 0.33.0 mine]" {
		t.Fatalf("the replaced version stays, older ones go: %v", left)
	}
}

func TestNeverReplacesANewerOne(t *testing.T) {
	for _, v := range []string{"0.34.0", "dev"} {
		b := newBox(t)
		program(t, layout.Link(), v)
		r := b.must(t)
		if r.Version != v || versionAt(layout.Link()) != v || len(r.Warnings) == 0 || b.started[0] != layout.Link() {
			t.Fatalf("%s: %+v", v, r)
		}
	}
	b := newBox(t)
	b.daemonV = "0.34.0"
	if r := b.must(t); r.Daemon != "running" || !warned(r, "newer") || len(b.started) != 0 {
		t.Fatalf("a newer daemon: %+v", r)
	}
}

// Only when the person asks for this version, and only when it can read what the newer one saved.
func TestReplacesANewerOneWhenAsked(t *testing.T) {
	newer := func(t *testing.T) *box {
		b := newBox(t)
		new := program(t, filepath.Join(layout.VersionsDir(), "0.34.0", "smithy"), "0.34.0")
		if err := os.MkdirAll(layout.BinDir(), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := link(new, layout.Link()); err != nil {
			t.Fatal(err)
		}
		b.daemonV, b.replace = "0.34.0", true
		return b
	}
	b := newer(t)
	b.working = 1
	if _, err := b.run(); err == nil || versionAt(layout.Link()) != "0.34.0" {
		t.Fatalf("it did not ask about the work it stops: %v", err)
	}
	b.working = 0
	if r := b.must(t); r.Version != "0.33.0" || r.Daemon != "restarted" || versionAt(layout.Link()) != "0.33.0" || b.daemonV != "0.33.0" {
		t.Fatalf("%+v", r)
	}
	if versionAt(filepath.Join(layout.VersionsDir(), "0.34.0", "smithy")) != "0.34.0" {
		t.Fatal("the newer one is gone")
	}

	b = newer(t)
	st, err := store.Open(store.DefaultPath())
	if err != nil {
		t.Fatal(err)
	}
	if !check(layout.Link(), "0.33.0").Reads {
		t.Fatal("a database of this version is not readable")
	}
	if _, err := st.DB().Exec(`INSERT INTO migrations (version, applied) VALUES (9999, '')`); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if check(layout.Link(), "0.33.0").Reads {
		t.Fatal("a newer database counts as readable")
	}
	if _, err := b.run(); err == nil || !strings.Contains(err.Error(), "nothing was changed") || versionAt(layout.Link()) != "0.34.0" || len(b.started) != 0 {
		t.Fatalf("%v", err)
	}
	if err := os.Remove(store.DefaultPath()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(auth.File(), []byte(`{"$enc":2,"nonce":"","data":""}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if check(layout.Link(), "0.33.0").Reads {
		t.Fatal("keys in a newer format count as readable")
	}
}

// The app opens again on what a run leaves, so a run that says ok must not leave the older daemon.
func TestAnOlderDaemonNeverStaysInSilence(t *testing.T) {
	b := newBox(t)
	program(t, layout.Link(), "dev")
	b.daemonV = "0.32.0"
	if r := b.must(t); r.Daemon != "restarted" || b.daemonV != "dev" {
		t.Fatalf("a development build is installed: %+v", r)
	}
	b = newBox(t)
	b.daemonV = "0.32.0"
	b.restartOn = func(string, io.Writer) (*daemon.Info, error) { return &daemon.Info{PID: 2}, nil }
	if _, err := b.run(); err == nil || !strings.Contains(err.Error(), "0.32.0 is what runs") {
		t.Fatalf("the old one came back: %v", err)
	}
}

func TestBusyDaemonIsLeftAlone(t *testing.T) {
	b := newBox(t)
	b.daemonV, b.working = "0.32.0", 2
	_, err := b.run()
	var out bytes.Buffer
	if code := report(Result{}, err, true, &out, io.Discard); code != 1 || out.String() != `{"ok":false,"busy":2,"error":"2 sessions are working"}`+"\n" {
		t.Fatalf("%d %s", code, out.String())
	}
	if _, err := os.Lstat(layout.Link()); err == nil || len(b.started) != 0 {
		t.Fatal("a refused run changed the machine")
	}
	b.force = true
	if r := b.must(t); r.Daemon != "restarted" {
		t.Fatalf("--force: %+v", r)
	}
	b.force, b.working = false, 1 // the daemon has this version now: nothing has to stop
	if r := b.must(t); r.Daemon != "running" {
		t.Fatalf("%+v", r)
	}
}

func TestHomebrew(t *testing.T) {
	brew := func(t *testing.T, v string) (*box, string) {
		b := newBox(t)
		p := t.TempDir()
		real := program(t, filepath.Join(p, "Cellar", "smithy-cli", v+"_1", "bin", "smithy"), v)
		cmd := filepath.Join(p, "bin", "smithy")
		if err := os.MkdirAll(filepath.Dir(cmd), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(real, cmd); err != nil {
			t.Fatal(err)
		}
		b.brewDirs = []string{filepath.Dir(cmd)}
		return b, cmd
	}
	b, cmd := brew(t, "0.32.0")
	if r := b.must(t); r.Brew != cmd || r.Bin != layout.Link() || !warned(r, layout.BrewUpgrade) || versionAt(cmd) != "0.32.0" {
		t.Fatalf("an older formula stays and ours goes beside it: %+v", r)
	}
	for _, v := range []string{"0.33.0", "0.34.0"} {
		b, cmd = brew(t, v)
		r := b.must(t)
		if _, err := os.Lstat(layout.Link()); err == nil || r.Bin != cmd || r.Version != v || r.Path != "already" || b.started[0] != cmd {
			t.Fatalf("Homebrew's %s is good enough: %+v", v, r)
		}
	}

	// The cask links the command to the app's own copy, the one that runs.
	b = newBox(t)
	cmd = filepath.Join(t.TempDir(), "smithy")
	if err := os.Symlink(b.exe, cmd); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(cmd)+":/usr/bin:/bin")
	b.daemonV = "0.32.0"
	r := b.must(t)
	if _, err := os.Lstat(layout.Link()); err == nil || r.Bin != cmd || r.Path != "already" || r.Skills != 3 || r.Daemon != "restarted" || b.started[0] != cmd {
		t.Fatalf("the cask's link: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(layout.UserHome(), ".zshrc")); err == nil {
		t.Fatal("PATH was touched")
	}
}

func TestTroubleIsSaidPlainly(t *testing.T) {
	b := newBox(t)
	b.install = func(string, io.Writer) (int, error) { return 0, fmt.Errorf("%w; pass one", skills.ErrNoHarness) }
	if r := b.must(t); !r.OK || warned(r, "no coding agent") { // the welcome asks for an agent and gives it the skills
		t.Fatalf("%+v", r)
	}
	b = newBox(t)
	b.restartOn = func(string, io.Writer) (*daemon.Info, error) { return nil, errors.New("port 7477 is taken") }
	_, err := b.run()
	var out bytes.Buffer
	_ = report(Result{}, err, true, &out, io.Discard)
	var f map[string]any
	if json.Unmarshal(out.Bytes(), &f) != nil || f["ok"] != false || !strings.Contains(fmt.Sprint(f["error"]), "port 7477 is taken") || len(f) != 2 {
		t.Fatalf("%s", out.String())
	}
	b = newBox(t)
	b.version = "dev"
	if _, err := b.run(); err == nil {
		t.Fatal("a dev build installed itself")
	}
}

// The desktop app asks this before it starts the smithy it finds.
func TestCheckSaysWhichSmithyIsOlder(t *testing.T) {
	newBox(t)
	home := layout.UserHome()
	program(t, layout.Link(), "0.31.0")
	if c := check(layout.Link(), "0.33.0"); !c.Older || c.Installed != "0.31.0" || c.Version != "0.33.0" || c.Update != "smithy update" {
		t.Fatalf("%+v", c)
	}
	for _, v := range []string{"0.33.0", "0.34.0", "dev", "what?"} {
		p := program(t, filepath.Join(home, "at", v, "smithy"), v)
		if c := check(p, "0.33.0"); !c.OK || c.Older || c.Update != "" {
			t.Fatalf("%s: %+v", v, c)
		}
	}
	old := program(t, filepath.Join(home, "bin", "smithy"), "0.31.0")
	if c := check(old, "0.33.0"); !c.Older || !strings.Contains(c.Update, "install.sh | sh") {
		t.Fatalf("a copy smithy update refuses: %+v", c)
	}
	if c := check(old, "dev"); c.Older {
		t.Fatalf("a development build is not newer than a release: %+v", c)
	}
	cellar := program(t, filepath.Join(home, "Cellar", "smithy-cli", "0.32.0", "bin", "smithy"), "0.32.0")
	if c := check(cellar, "0.33.0"); !c.Older || c.Update != layout.BrewUpgrade {
		t.Fatalf("Homebrew's: %+v", c)
	}
	if Main([]string{"--check"}, "0.33.0") != 2 || Main([]string{"--check", old, "--json"}, "0.33.0") != 2 || Main([]string{"--check", old}, "0.33.0") != 0 {
		t.Fatal("the arguments of --check")
	}
}
