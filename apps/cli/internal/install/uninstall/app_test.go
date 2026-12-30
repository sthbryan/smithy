//go:build !windows

package uninstall

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

func write(t *testing.T, p, s string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// bundle makes a stand-in for the desktop app: only its identifier is like the real one's.
func bundle(t *testing.T, p, id string) string {
	t.Helper()
	write(t, filepath.Join(p, "Contents", "Info.plist"), "<plist><dict><key>CFBundleIdentifier</key><string>"+id+"</string></dict></plist>")
	write(t, filepath.Join(p, "Contents", "MacOS", "smithy-shell"), "app")
	return p
}

func uninstall(t *testing.T, args ...string) string {
	t.Helper()
	was := lastWrites
	lastWrites = 0
	defer func() { lastWrites = was }()
	var out bytes.Buffer
	if c := Run(append([]string{"--yes"}, args...), strings.NewReader(""), false, &out, ""); c != 0 {
		t.Fatalf("exit %d\n%s", c, out.String())
	}
	return out.String()
}

func mac(t *testing.T) fixture {
	t.Helper()
	f := setup(t)
	account(t, f)
	system = "darwin"
	if err := os.MkdirAll(filepath.Join(f.home, ".Trash"), 0o700); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestTheAppGoesToTheTrashWithItsFolders(t *testing.T) {
	f := mac(t)
	a := bundle(t, filepath.Join(applications, "Smithy.app"), appID)
	b := bundle(t, filepath.Join(f.home, "Applications", "smithy.app"), appID)
	other := bundle(t, filepath.Join(f.home, "Downloads", "smithy.app"), appID+".test")
	lib := filepath.Join(f.home, "Library")
	cache := write(t, filepath.Join(lib, "Caches", appID, "x"), "x")
	web := write(t, filepath.Join(lib, "WebKit", appID, "x"), "x")
	pref := write(t, filepath.Join(lib, "Preferences", appID+".plist"), "x")
	mine := write(t, filepath.Join(lib, "Preferences", "com.other.plist"), "x")
	programs = func() []program {
		return []program{{1 << 30, filepath.Join(other, "Contents/MacOS/smithy-shell")}, {1 << 30, filepath.Join(b, "Contents/MacOS/smithy-shell")}, {1 << 30, "smithy"}}
	}

	uninstall(t)
	es, _ := os.ReadDir(filepath.Join(f.home, ".Trash"))
	if exists(a) || exists(b) || len(es) != 2 || exists(cache) || !exists(web) || !exists(pref) {
		t.Fatalf("the app and its caches go, its settings stay: %v", es)
	}
	uninstall(t, "--purge", "--confirm-purge")
	if exists(web) || exists(pref) || exists(f.sh) || !exists(mine) || !exists(other) {
		t.Fatal("everything takes the settings and ~/.smithy too, and nothing of another app's")
	}
}

func TestAppsSmithyLeavesToOthers(t *testing.T) {
	f := mac(t)
	a := bundle(t, filepath.Join(applications, "smithy.app"), appID)
	if err := os.MkdirAll(filepath.Join(caskrooms[0], "smithy-desktop"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out := uninstall(t); !exists(a) || !strings.Contains(out, "brew uninstall --cask smithy-desktop") {
		t.Fatalf("Homebrew's app is Homebrew's to remove:\n%s", out)
	}

	f = mac(t)
	moved := bundle(t, filepath.Join(f.home, "Downloads", "smithy.app"), appID)
	mirror := filepath.Join(f.home, "AppTranslocation", "1234")
	shown := bundle(t, filepath.Join(mirror, "d", "smithy.app"), appID)
	programs = func() []program { return []program{{1 << 30, filepath.Join(shown, "Contents/MacOS/smithy-shell")}} }
	mounts = func() string {
		return "/dev/disk1 on / (apfs, local)\n" + moved + " on " + mirror + " (nullfs, local, read-only)\n"
	}
	if uninstall(t); exists(moved) {
		t.Fatal("a downloaded app that macOS runs from a mirror goes from where it really is")
	}
	mounts = func() string { return "" }
	if out := uninstall(t); !strings.Contains(out, "from where you opened it") {
		t.Fatalf("no word on an app that cannot be found:\n%s", out)
	}
}

func TestLinuxAppImageAndDeb(t *testing.T) {
	f := setup(t)
	account(t, f)
	system = "linux"
	img := write(t, filepath.Join(f.home, "Downloads", "smithy.AppImage"), "app")
	h := write(t, handler(), "[Desktop Entry]\nExec=\""+img+"\" %u\n")
	list := write(t, filepath.Join(f.home, ".config", "mimeapps.list"), "[Default Applications]\nx-scheme-handler/smithy=smithy-shell-handler.desktop\n")
	data := write(t, filepath.Join(f.home, ".local/share", appID, "servers.json"), "{}")
	write(t, dpkgList, "/usr/bin/smithy-shell\n")
	out := uninstall(t, "--purge", "--confirm-purge")
	if exists(img) || exists(h) || exists(list) || exists(data) || !strings.Contains(out, "sudo apt remove smithy") {
		t.Fatalf("left behind:\n%s", out)
	}
}

func TestTheSetupsOwnUninstallerRunsOnWindows(t *testing.T) {
	f := setup(t)
	account(t, f)
	system = "windows"
	t.Setenv("APPDATA", filepath.Join(f.home, "Roaming"))
	settings := write(t, filepath.Join(f.home, "Roaming", appID, "servers.json"), "{}")
	said := filepath.Join(f.home, "said")
	u := write(t, filepath.Join(layout.DataDir(), "uninstall.exe"), "#!/bin/sh\necho \"$@\" > "+said+"\n")
	if err := os.Chmod(u, 0o755); err != nil {
		t.Fatal(err)
	}
	uninstall(t, "--purge", "--confirm-purge")
	if b, _ := os.ReadFile(said); string(b) != "/S _?="+layout.DataDir()+"\n" || exists(settings) {
		t.Fatalf("it was told %q", b)
	}
}

func TestATerminalIsAsked(t *testing.T) {
	f := setup(t)
	account(t, f)
	was := lastWrites
	lastWrites = 0
	t.Cleanup(func() { lastWrites = was })
	for _, x := range []struct {
		say        string
		code       int
		home, data bool
	}{{"n\n", 1, true, true}, {"y\nno\n", 0, true, false}, {"y\npurge\n", 0, false, false}} {
		var out bytes.Buffer
		if c := Run([]string{"--purge"}, strings.NewReader(x.say), true, &out, ""); c != x.code || exists(f.sh) != x.home || exists(f.data) != x.data {
			t.Fatalf("%q: exit %d\n%s", x.say, c, out.String())
		}
	}
}

func TestNothingIsLeftOfAnInstall(t *testing.T) {
	f := setup(t)
	account(t, f)
	for _, p := range []string{f.kept, f.other, filepath.Join(f.bin, "other-tool")} {
		os.RemoveAll(p)
	}
	write(t, f.rc, "\n"+layout.PathMarker+"\nexport PATH=\""+f.bin+":$PATH\"\n")
	note := write(t, filepath.Join(f.home, ".claude", "CLAUDE.md"), "<!-- use-smithy:start -->\nx\n<!-- use-smithy:end -->\n")
	mine := write(t, filepath.Join(f.home, ".codex", "AGENTS.md"), "my rules\n\n<!-- use-smithy:start -->\nx\n<!-- use-smithy:end -->\n")
	t.Setenv("CODEX_HOME", "")
	write(t, filepath.Join(f.sh, "bin", "cloudflared"), "x")
	write(t, filepath.Join(f.sh, "sessions", "1.json"), "x")
	uninstall(t, "--purge", "--confirm-purge")
	var left []string
	_ = filepath.WalkDir(f.home, func(p string, _ os.DirEntry, _ error) error {
		if rel, _ := filepath.Rel(f.home, p); rel != "." {
			left = append(left, rel)
		}
		return nil
	})
	left = slices.DeleteFunc(left, func(p string) bool { return p == ".claude" || p == ".codex" || p == ".codex/AGENTS.md" })
	if b, _ := os.ReadFile(mine); len(left) != 0 || string(b) != "my rules\n" || exists(note) {
		t.Fatalf("left: %q, the person's own file: %q", left, b)
	}
}

func TestKeepingOnesThings(t *testing.T) {
	f := setup(t)
	tool := write(t, filepath.Join(f.sh, "bin", "cloudflared"), "x")
	chat := write(t, filepath.Join(f.sh, "sessions", "1.json"), "x")
	if out := uninstall(t); exists(tool) || !exists(chat) || !strings.Contains(out, "kept "+f.sh) {
		t.Fatalf("a downloaded tool goes, a chat stays:\n%s", out)
	}
}

func TestADatabaseMakesAHomeSmithys(t *testing.T) {
	f := setup(t)
	write(t, filepath.Join(f.sh, "from-a-later-version"), "x")
	write(t, filepath.Join(f.sh, "smithy.db"), "SQLite format 3\x00")
	if uninstall(t, "--purge", "--confirm-purge"); exists(f.sh) {
		t.Fatal("a home with smithy's database is smithy's, whatever else a version wrote there")
	}
}

func TestAnotherHomeLeavesTheMachineAlone(t *testing.T) {
	f := setup(t) // HOME is not this account's home here
	if !elsewhere() {
		t.Fatal("a temp HOME is not the account's")
	}
	called := false
	was, engine := Engine, caskrooms
	t.Cleanup(func() { Engine, caskrooms = was, engine })
	Engine = func(string, ...string) (string, error) { called = true; return "smithy-x:1", nil }
	p := Gather(true, "docker")
	if called || p.Serve != "" || len(p.app.pids) != 0 {
		t.Fatal("asked the machine about an account that is not this HOME's")
	}
	for _, x := range p.Items {
		if x.Path != "" && !inside(x.Path, f.home) {
			t.Fatalf("%s is not in this HOME", x.Path)
		}
	}
}

func TestTheGuard(t *testing.T) {
	f := setup(t)
	for _, p := range []string{f.home, filepath.Dir(f.home), "smithy", ""} {
		if mayRemove(p) == nil {
			t.Errorf("%q could be removed", p)
		}
	}
	if err := mayRemove(f.sh); err != nil {
		t.Error(err)
	}
	// A HOME of its own inside the account's: only what is in it.
	was := accountHome
	t.Cleanup(func() { accountHome = was })
	real := t.TempDir()
	accountHome = func() string { return real }
	mine := filepath.Join(real, "trial")
	t.Setenv("HOME", mine)
	if mayRemove(filepath.Join(real, ".smithy")) == nil || mayRemove(filepath.Join(mine, ".smithy")) != nil {
		t.Error("the account's own smithy is out of reach from another HOME")
	}
	// A test that would reach a real home stops.
	for _, p := range []string{"/Applications/smithy.app", "/etc/systemd/system/smithy.service", filepath.Join(was(), ".smithy")} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("a test could remove %s", p)
				}
			}()
			_ = remove(p)
		}()
	}
}

func TestOpenProgramsAreClosed(t *testing.T) {
	f := setup(t)
	bin := namedBinary(t, "smithy")
	account(t, f)
	cmd := exec.Command(bin)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	programs = func() []program {
		return []program{{cmd.Process.Pid, filepath.Join(f.data, "versions", "0.21.0", "smithy")}, {os.Getpid(), layout.Link()}}
	}
	out := uninstall(t)
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatalf("still running:\n%s", out)
	}
}

func TestTheServiceGoesFirst(t *testing.T) {
	f := setup(t)
	unit := filepath.Join(f.home, "Library", "LaunchAgents", "dev.smithy.daemon.plist")
	if runtime.GOOS == "linux" {
		unit = filepath.Join(f.home, ".config", "systemd", "user", "smithy.service")
	}
	write(t, unit, "x")
	p := Gather(false, "")
	if len(p.Items) == 0 || p.Items[0].Path != unit {
		t.Fatalf("%+v", p.Items)
	}
	if uninstall(t); exists(unit) {
		t.Fatal("the service would start smithy again")
	}
}

func TestWhatTheWebGets(t *testing.T) {
	f := setup(t)
	testkit.Exe(filepath.Join(f.data, "versions", "0.21.0", "smithy"), strings.Repeat("x", 5000))
	u := ForDaemon()
	var all, yours []string
	for _, x := range u.Items {
		all = append(all, x.Path)
		if x.Yours {
			yours = append(yours, x.Path)
		}
	}
	if len(yours) != 1 || yours[0] != f.sh || !slices.Contains(all, f.data) || u.Home != f.sh || u.Refused != "" || u.HomeKept != "" {
		t.Fatalf("%+v", u)
	}
	write(t, filepath.Join(f.sh, "notes.txt"), "mine")
	if u = ForDaemon(); !strings.Contains(u.HomeKept, "notes.txt") {
		t.Fatalf("%+v", u)
	}

	log := write(t, filepath.Join(f.home, "out.log"), "")
	t.Setenv(daemon.UninstallLog, log)
	uninstall(t)
	if exists(log) {
		t.Fatal("a log with nothing to say stays")
	}
}
