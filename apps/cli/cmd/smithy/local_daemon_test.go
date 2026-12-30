package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// client.local_daemon is gone. A config that still says off, as an old installer wrote it, starts this
// machine's daemon like any other.
func TestOldLocalDaemonOffStartsTheDaemon(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a daemon")
	}
	home := t.TempDir()
	sh := filepath.Join(home, ".smithy")
	if err := os.MkdirAll(sh, 0o755); err != nil {
		t.Fatal(err)
	}
	conf := fmt.Sprintf(`{"client":{"local_daemon":"off"},"daemon":{"port":"%d"}}`, freePort(t))
	if err := os.WriteFile(filepath.Join(sh, "config.json"), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{"HOME=" + home, "SMITHY_HOME=" + sh, "PATH=/usr/bin:/bin", "SHLVL=1"}
	if out, _, code := run(t, home, env, "stop"); code != 0 || !strings.Contains(out, "no daemon running") {
		t.Fatalf("stop starts nothing: %d %s", code, out)
	}
	t.Cleanup(func() { run(t, home, env, "stop") })
	out, e, code := run(t, home, env, "web")
	if code != 0 || !strings.Contains(out, "#token=") || !strings.Contains(e, "started the daemon") {
		t.Fatalf("web: %d\n%s%s", code, out, e)
	}
	if out, e, code := run(t, home, env, "pair"); code != 0 || !strings.Contains(out, "pairing code") {
		t.Fatalf("pair: %d\n%s%s", code, out, e)
	}
	if out, e, code := run(t, home, env, "config", "list"); code != 0 || strings.Contains(out, "local_daemon") {
		t.Fatalf("config list: %d\n%s%s", code, out, e)
	}
}
