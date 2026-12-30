package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// UninstallLog names, in the environment of a `smithy uninstall` the web started, the file it writes to
// and removes when all went well.
const UninstallLog = "SMITHY_UNINSTALL_LOG"

// UninstallPlan is what `smithy uninstall` would remove; main sets it (that package needs this one).
var UninstallPlan func() api.Uninstall

// tailscaleRun runs the tailscale command; tests replace it.
var tailscaleRun = func(ctx context.Context, args ...string) ([]byte, error) {
	if testing.Testing() {
		return nil, errors.New("a test must not run tailscale")
	}
	return exec.CommandContext(ctx, "tailscale", args...).Output() // #nosec G204 -- fixed arguments
}

// uninstallHere is the plan when this caller may ask for it and smithy can remove itself where it runs.
func uninstallHere(w http.ResponseWriter, r *http.Request) (api.Uninstall, bool) {
	if !localOnly(w, r) {
		return api.Uninstall{}, false
	}
	if UninstallPlan == nil {
		writeJSON(w, 501, map[string]string{"error": "this daemon cannot remove smithy; type smithy uninstall in a terminal"})
		return api.Uninstall{}, false
	}
	if ListenAllOn() {
		return api.Uninstall{Items: []api.UninstallItem{}, Stays: []api.UninstallStay{}, Home: layout.Home(),
			Refused: "smithy runs in a container here. Remove the container and its volume to remove it."}, true
	}
	return UninstallPlan(), true
}

// uninstallPlan is GET /v1/uninstall.
func (sv *Server) uninstallPlan(w http.ResponseWriter, r *http.Request) {
	if p, ok := uninstallHere(w, r); ok {
		writeJSON(w, 200, p)
	}
}

// uninstall is POST /v1/uninstall: this machine's smithy starts to remove itself, this daemon included.
func (sv *Server) uninstall(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req api.UninstallRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": `body must be {"everything":bool,"stop_serve":bool,"force":bool}`})
		return
	}
	p, ok := uninstallHere(w, r)
	switch {
	case !ok:
		return
	case p.Refused != "":
		writeJSON(w, 409, map[string]string{"error": p.Refused})
		return
	case p.Busy && !req.Force:
		writeJSON(w, 409, map[string]any{"error": "smithy is working", "busy": true, "working": p.Working})
		return
	}
	args := []string{"uninstall", "--yes"}
	if req.Everything {
		args = append(args, "--purge", "--confirm-purge")
	}
	if req.StopServe {
		args = append(args, "--stop-serve")
	}
	start := sv.StartUninstall
	if start == nil {
		start = startUninstall
	}
	log, err := start(args)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "smithy uninstall: " + err.Error()})
		return
	}
	writeJSON(w, 202, api.UninstallStarted{Log: log})
}

// startUninstall runs this binary's `smithy uninstall` on its own, since it stops this daemon, with its
// output in a file outside what it removes.
func startUninstall(args []string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(exe); err != nil {
		exe = layout.Link() // an update replaced the one that runs
	}
	return runUninstall(exe, args)
}

func runUninstall(exe string, args []string) (string, error) {
	lf, err := os.CreateTemp("", "smithy-uninstall-*.log")
	if err != nil {
		return "", err
	}
	defer lf.Close()
	cmd := exec.Command(exe, args...) // #nosec G204 -- this smithy's own binary
	cmd.Stdout, cmd.Stderr = lf, lf
	cmd.Env = append(os.Environ(), UninstallLog+"="+lf.Name())
	cmd.Dir = os.TempDir()
	detach(cmd)
	if err := cmd.Start(); err != nil {
		_ = os.Remove(lf.Name())
		return "", err
	}
	go func() { _ = cmd.Wait() }()
	return lf.Name(), nil
}
