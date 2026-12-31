package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/x/proc"
)

// StartLocal starts this machine's daemon in the background, on daemon.port and living as
// daemon.mode says. A service whose program an update removed comes back on this one instead.
func StartLocal() (*Info, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if s, ok := installedService(DefaultPort); ok && s.lost() {
		if i, err := RestartOn(layout.Command(exe), io.Discard); err == nil {
			return i, nil
		}
	}
	return startLocal(exe)
}

func startLocal(exe string) (*Info, error) {
	port, err := ConfigPort()
	if err != nil {
		return nil, err
	}
	life, err := ConfigLifecycle()
	if err != nil {
		return nil, err
	}
	return startBinary(exe, port, life, nil)
}

// EnsureLocal is this machine's daemon for a command that needs one: the running one, else a new
// one, said in one line on stderr.
func EnsureLocal() (*Info, error) {
	i, fresh, err := Ensure(Running, StartLocal)
	if err != nil {
		return nil, fmt.Errorf("could not start the daemon: %w", err)
	}
	if fresh {
		life, _ := ConfigLifecycle()
		fmt.Fprintf(os.Stderr, "smithy: started the daemon in the background (%s)\n", life)
	}
	return i, nil
}

// VersionOf is the version a running daemon reports; "" when it does not say.
func VersionOf(i *Info) string {
	res, err := (&http.Client{Timeout: 3 * time.Second}).Get(i.URL() + "/v1/hello")
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	var h struct {
		Version string `json:"version"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 4<<10)).Decode(&h)
	return h.Version
}

// WorkOf is what a restart of the running daemon would cut short: its working sessions, and
// whether anything at all runs (a workflow and a background job count too).
func WorkOf(i *Info) (sessions int, busy bool) {
	st, _ := fetchState(i)
	n := workingSessions(i, func(Session) bool { return true })
	return n, n > 0 || st.Working
}

// RestartOn moves this machine's daemon to exe, the installed smithy command: an installed service
// is pointed at it and restarted, else the running daemon is stopped and a new one starts.
func RestartOn(exe string, out io.Writer) (*Info, error) {
	port, err := ConfigPort()
	if err != nil {
		return nil, err
	}
	s, service := installedService(port)
	if service && s.system && os.Getuid() != 0 {
		return nil, fmt.Errorf("the daemon runs as a system service, which only an administrator can restart: sudo systemctl restart smithy.service")
	}
	if Running() != nil && Stop(out) != 0 {
		return nil, fmt.Errorf("the running daemon could not be stopped")
	}
	if !service {
		return startLocal(exe)
	}
	if err := s.restartOn(exe, out); err != nil {
		return nil, fmt.Errorf("restarting the daemon service: %w", err)
	}
	for deadline := time.Now().Add(serviceWait); ; time.Sleep(200 * time.Millisecond) {
		if i := Running(); i != nil {
			return i, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("the daemon service did not come up: %s (log: %s)", lastLogLine(s.log), s.log)
		}
	}
}

// serviceWait is how long RestartOn waits for a restarted service to answer.
var serviceWait = 45 * time.Second

var loginPathOnce sync.Once

// UseLoginPath gives this process the PATH of the person's login shell when no shell started it
// (the desktop app gets a short one), so the daemon finds the agent CLIs a terminal finds.
func UseLoginPath() {
	loginPathOnce.Do(func() {
		if runtime.GOOS == "windows" || os.Getenv("SHLVL") != "" {
			return
		}
		if p := loginPath(layout.LoginShell()); p != "" {
			_ = os.Setenv("PATH", mergePath(p, os.Getenv("PATH")))
		}
	})
}

const pathMark = "__smithy_path__"

// loginPath asks shell for its PATH, as a login and interactive shell since people set it in either
// startup file; "" when it does not answer in a few seconds.
func loginPath(shell string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, "-l", "-i", "-c", "echo "+pathMark+`; echo "$PATH"; echo `+pathMark) // #nosec G204 -- the person's own login shell
	proc.Tree(cmd)
	cmd.WaitDelay = time.Second
	b, _ := cmd.Output()
	_, s, ok := strings.Cut(string(b), pathMark)
	p, _, ok2 := strings.Cut(s, pathMark)
	if !ok || !ok2 {
		return ""
	}
	return strings.TrimSpace(p)
}

// mergePath is first's folders, then those only in rest.
func mergePath(first, rest string) string {
	var out []string
	for _, d := range append(filepath.SplitList(first), filepath.SplitList(rest)...) {
		if d != "" && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return strings.Join(out, string(os.PathListSeparator))
}
