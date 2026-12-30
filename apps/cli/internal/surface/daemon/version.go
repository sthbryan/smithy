package daemon

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
)

// VersionHeader carries a client's own version. A client that sends it must run exactly the
// daemon's version; a client that does not
// (curl, scripts, the CLI's one-shot commands) is not checked.
const VersionHeader = "X-Smithy-Version"

// UpdateRestartEnv tells `smithy update`, started by POST /v1/update, to restart the daemon on the
// new binary without asking: the click in the client was the consent.
const UpdateRestartEnv = "SMITHY_UPDATE_RESTART"

// devVersion reports a build without a release version (go build, go run, vite dev): it is never
// checked, so working on smithy itself does not lock anything out.
func devVersion(v string) bool { v = strings.TrimSpace(v); return v == "" || v == "dev" }

// SameVersion reports whether a client at version a may talk to a daemon at b: the same
// major.minor.patch, a leading v ignored, or either side a dev build.
func SameVersion(a, b string) bool {
	if devVersion(a) || devVersion(b) {
		return true
	}
	return strings.TrimPrefix(strings.TrimSpace(a), "v") == strings.TrimPrefix(strings.TrimSpace(b), "v")
}

// VTag is v with one leading v, the way versions are shown.
func VTag(v string) string { return "v" + strings.TrimPrefix(strings.TrimSpace(v), "v") }

// versionRefused answers 426 Upgrade Required, with both versions, when the client sent a version
// that is not the daemon's. GET /v1/hello (the client reads the daemon's version there) and
// POST /v1/update (the one-click update of an older daemon) stay open.
func (sv *Server) versionRefused(w http.ResponseWriter, r *http.Request) bool {
	client := r.Header.Get(VersionHeader)
	if client == "" || SameVersion(client, sv.Version) || r.URL.Path == "/v1/update" {
		return false
	}
	writeJSON(w, http.StatusUpgradeRequired, map[string]string{
		"error":  fmt.Sprintf("This app is %s, the daemon is %s. Update to continue.", VTag(client), VTag(sv.Version)),
		"client": client,
		"daemon": sv.Version,
	})
	return true
}

// updateDaemon is POST /v1/update: this machine's client asks the daemon to run `smithy update`
// and come back on the new binary. It answers 202 at once (the update outlives this daemon); the
// client polls GET /v1/hello until the version changes.
func (sv *Server) updateDaemon(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) {
		return
	}
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	if devVersion(sv.Version) {
		writeJSON(w, 409, map[string]string{"error": "this daemon is a dev build; rebuild it instead of smithy update"})
		return
	}
	start := sv.StartUpdate
	if start == nil {
		start = startUpdate
	}
	log, err := start()
	var no refusedUpdate
	if errors.As(err, &no) {
		writeJSON(w, 409, map[string]string{"error": no.Error()})
		return
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "smithy update: " + err.Error()})
		return
	}
	writeJSON(w, 202, map[string]string{"started": "smithy update", "log": log})
}

// refusedUpdate is why `smithy update` ended at once: it never touches this copy of smithy.
type refusedUpdate string

func (e refusedUpdate) Error() string { return string(e) }

// updateRefusal is how long startUpdate waits for `smithy update` to say no: it checks which copy
// it is before it downloads anything.
const updateRefusal = 3 * time.Second

// startUpdate runs this binary's `smithy update` detached, so it survives the restart it causes,
// with its output in ~/.smithy/update.log. An update that fails at once is an error with its last
// line, so the client does not wait for a version that never comes.
func startUpdate() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return runUpdate(exe, updateRefusal)
}

func runUpdate(exe string, wait time.Duration) (string, error) {
	logPath := filepath.Join(layout.Home(), "update.log")
	lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	defer lf.Close()
	cmd := exec.Command(exe, "update") // #nosec G204 -- this smithy's own binary
	cmd.Stdout, cmd.Stderr = lf, lf
	cmd.Env = append(os.Environ(), UpdateRestartEnv+"=1")
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return "", err
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	select {
	case err := <-ended:
		if err == nil {
			return logPath, nil
		}
		why := strings.TrimPrefix(lastLogLine(logPath), "smithy update: ")
		if why == "" {
			return "", err
		}
		return "", refusedUpdate(why)
	case <-time.After(wait):
		return logPath, nil
	}
}

// RestartForUpdate is `smithy update`'s last step when POST /v1/update started it: a daemon that
// runs, or its service, comes back on the installed binary without a question.
func RestartForUpdate(out io.Writer) {
	port, err := ConfigPort()
	if err != nil {
		fmt.Fprintln(out, "smithy update: daemon port:", err)
		return
	}
	if _, service := installedService(port); !service && Running() == nil {
		return
	}
	if _, err := RestartOn(layout.Link(), out); err != nil {
		fmt.Fprintln(out, "smithy update:", err)
		return
	}
	fmt.Fprintln(out, "restarted the smithy daemon on the new binary")
}
