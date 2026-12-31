//go:build !windows

package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
)

// standIn writes a program that stands in for smithy: it runs script instead of a daemon.
func standIn(t *testing.T, script string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("SMITHY_HOME", home)
	t.Setenv("SHLVL", "1") // no login shell to ask
	p := filepath.Join(home, "smithy")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil { // #nosec G306 -- a program
		t.Fatal(err)
	}
	return p
}

func TestASlowStartIsWaitedFor(t *testing.T) {
	was := startLimit
	t.Cleanup(func() { startLimit = was })

	exe := standIn(t, `sleep 1; echo '{"pid":'$$',"addr":"127.0.0.1:1"}' > "$SMITHY_HOME/daemon.json"; exec sleep 2`)
	startLimit = 20 * time.Second
	if i, err := startBinary(exe, 0, Lifecycle{Mode: Persistent}, nil); err != nil || i.Addr != "127.0.0.1:1" {
		t.Fatalf("%+v %v", i, err)
	}

	exe = standIn(t, "sleep 1; echo 'smithy daemon: port 1 is taken'; exit 1")
	began := time.Now()
	if _, err := startBinary(exe, 0, Lifecycle{Mode: Persistent}, nil); err == nil || !strings.Contains(err.Error(), "port 1 is taken") || time.Since(began) > 10*time.Second {
		t.Fatalf("one that ends says why at once: %v", err)
	}

	exe = standIn(t, "exec sleep 2")
	startLimit = 300 * time.Millisecond
	if _, err := startBinary(exe, 0, Lifecycle{Mode: Persistent}, nil); err == nil || !strings.Contains(err.Error(), layout.Home()) {
		t.Fatalf("the limit: %v", err)
	}
}
