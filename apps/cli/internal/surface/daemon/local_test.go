//go:build !windows

package daemon

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoginPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, f := range []string{".profile", ".bash_profile"} {
		if err := os.WriteFile(filepath.Join(home, f), []byte("echo hello\nexport PATH=/my/agents:/usr/bin:/bin\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := loginPath("/bin/bash"); got != "/my/agents:/usr/bin:/bin" {
		t.Fatalf("the login shell's PATH: %q", got)
	}
	if got := loginPath("/no/such/shell"); got != "" {
		t.Fatalf("no shell: %q", got)
	}
	if got := mergePath("/a:/b", "/b:/c:"); got != "/a:/b:/c" {
		t.Fatalf("merged: %q", got)
	}
}

func TestRunUpdateSaysWhyAtOnce(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	exe := filepath.Join(t.TempDir(), "smithy")
	write := func(body string) {
		if err := os.WriteFile(exe, []byte("#!/bin/sh\n"+body), 0o700); err != nil { // #nosec G306 -- a program
			t.Fatal(err)
		}
	}
	write("echo 'smithy update: use brew' >&2\nexit 2\n")
	if _, err := runUpdate(exe, 10*time.Second); err == nil || err.Error() != "use brew" {
		t.Fatalf("a refusal: %v", err)
	}
	write("sleep 5\n")
	if log, err := runUpdate(exe, 50*time.Millisecond); err != nil || filepath.Base(log) != "update.log" {
		t.Fatalf("an update that goes on: %q %v", log, err)
	}
}

// A small Linux (a container) has no ps: the daemon is still told apart from a reused pid.
func TestProcNameWithoutPs(t *testing.T) {
	if _, err := os.Stat("/proc/self/exe"); err != nil {
		t.Skip("no /proc")
	}
	t.Setenv("PATH", "")
	if got := procName(os.Getpid()); filepath.Base(got) != "daemon.test" {
		t.Fatalf("procName: %q", got)
	}
}

func TestAgentsFindSmithy(t *testing.T) {
	own, other := filepath.Join(t.TempDir(), "smithy"), filepath.Join(t.TempDir(), "smithy")
	if err := os.WriteFile(other, nil, 0o755); err != nil { // #nosec G306 -- a stand-in for the command
		t.Fatal(err)
	}
	sep := string(os.PathListSeparator)
	if got := pathWith("/a"+sep+"/b", own); got != "/a"+sep+"/b"+sep+filepath.Dir(own) {
		t.Errorf("none on the path: %s", got)
	}
	if in := "/a" + sep + filepath.Dir(other); pathWith(in, own) != in {
		t.Errorf("the person's own smithy is not the first")
	}
}
