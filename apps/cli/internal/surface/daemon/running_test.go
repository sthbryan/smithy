package daemon

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

// deadPID is the pid of a process that has exited and been reaped.
func deadPID(t *testing.T) int {
	t.Helper()
	if _, err := exec.LookPath("true"); err != nil {
		t.Skip("no true:", err)
	}
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

// closedAddr is a loopback address with nothing listening on it.
func closedAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr
}

// A daemon.json left in a volume by a container that is gone must not block the next start,
// whatever process now owns the pid it names.
func TestStaleDaemonInfoDoesNotBlockStart(t *testing.T) {
	dead := deadPID(t)
	ppid := os.Getppid()
	cases := []struct {
		name string
		info Info
	}{
		{"dead pid", Info{PID: dead, Addr: closedAddr(t)}},
		{"live unrelated pid, no start time", Info{PID: ppid, Addr: closedAddr(t)}},
		{"live unrelated pid, matching start time", Info{PID: ppid, PIDStart: auto.ProcStart(ppid), Addr: closedAddr(t)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("SMITHY_HOME", t.TempDir())
			if err := WriteInfo(c.info); err != nil {
				t.Fatal(err)
			}
			if i := Running(); i != nil {
				t.Fatalf("stale daemon.json read as a running daemon: %+v", i)
			}
			discardStaleInfo()
			if i, _ := ReadInfo(); i != nil {
				t.Fatal("stale daemon.json not removed")
			}
		})
	}
}

// helloServer answers /v1/hello as a smithy daemon and returns its address, the way a running
// daemon's loopback listener does.
func helloServer(t *testing.T) string {
	t.Helper()
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/hello" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"smithy":true,"version":"test"}`))
	}))
	t.Cleanup(hs.Close)
	return strings.TrimPrefix(hs.URL, "http://")
}

// A real daemon keeps refusing a second start.
func TestRunningDaemonRefusesSecondStart(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	pid := os.Getpid()
	if err := WriteInfo(Info{PID: pid, PIDStart: auto.ProcStart(pid), Addr: helloServer(t)}); err != nil {
		t.Fatal(err)
	}
	if i := Running(); i == nil {
		t.Fatal("a real running daemon is not seen")
	}
	if code := Main(nil, nil); code != 1 {
		t.Fatalf("second start exited %d, want 1 (refused)", code)
	}
}

// A second daemon on the same home must end before it writes: it would say that the turns of the first were cut off.
func TestSecondDaemonLeavesTheStoreAlone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("SMITHY_HOME", home)
	t.Setenv("SMITHY_CONFIG", filepath.Join(home, "config.json"))
	st, err := store.Open(store.DefaultPath())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	add := func(kind string, v any) {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.Append(store.Event{Time: time.Now().UTC(), Kind: kind, Session: "s-1", Data: b}); err != nil {
			t.Fatal(err)
		}
	}
	add(KindSessionStarted, Session{ID: "s-1", Agent: "claude", Dir: home, Status: StatusWorking})
	add(KindSessionStatus, map[string]string{"status": StatusWorking})
	was, err := st.LastSeq()
	if err != nil {
		t.Fatal(err)
	}
	ppid := os.Getppid()
	hb, _ := json.Marshal(auto.Heartbeat{PID: ppid, PIDStart: auto.ProcStart(ppid)})
	if err := os.MkdirAll(filepath.Dir(auto.ServeFile()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(auto.ServeFile(), hb, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if code := foreground(ctx, runOpts{name: "smithy daemon", quiet: true}); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if now, err := st.LastSeq(); err != nil || now != was {
		t.Errorf("it wrote %d events in the store of the first, %v", now-was, err)
	}
}
