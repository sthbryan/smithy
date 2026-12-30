package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/catalog"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// notIn is how a CLI says that it is not signed in.
var notIn = lazyre.Lazy(`(?i)not logged in|"loggedIn":\s*false`)

// agentLogin is GET /v1/agents/{id}/login: whether the agent's CLI says it is signed in, asked now
// since people sign in and come back to look, and the command that signs it in.
func (sv *Server) agentLogin(w http.ResponseWriter, r *http.Request) {
	a, ok := catalog.Lookup(r.PathValue("id"))
	if !ok {
		writeJSON(w, 404, map[string]string{"error": "no such agent: " + text.Clean(r.PathValue("id"))})
		return
	}
	out := api.AgentLogin{Command: strings.Join(a.Login, " ")}
	if path := sv.cliPath(a.Name); path != "" {
		out.Browser = a.Browser && r.Header.Get("X-Smithy-Who") == "local" && !ListenAllOn()
		if len(a.SignedIn) > 0 {
			out.State = loginState(r.Context(), path, a.SignedIn[1:])
		}
	}
	writeJSON(w, 200, out)
}

// cliPath is where agent CLI name was found, "" when it is not installed.
func (sv *Server) cliPath(name string) string {
	for _, a := range sv.ready() {
		if a.Name == name && a.Ready {
			return a.Detail
		}
	}
	return ""
}

// signInTimeout is how long a sign-in waits for the person in the browser.
const signInTimeout = 10 * time.Minute

// startLogin is POST /v1/setup/agents/login {"agent": name}: starts that CLI's own sign-in, which
// opens the browser of this machine, and answers at once; GET /v1/agents/{id}/login says when it is
// done. Only a catalog entry that signs in with no terminal is run. Another try ends the one before.
func (sv *Server) startLogin(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) {
		return
	}
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Agent string `json:"agent"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": `body must be {"agent":"<name>"}`})
		return
	}
	a, ok := catalog.Lookup(req.Agent)
	path := sv.cliPath(req.Agent)
	if !ok || !a.Browser || path == "" || ListenAllOn() {
		writeJSON(w, 400, map[string]string{"error": "smithy cannot sign in to " + text.Clean(req.Agent) + " from here: do it in a terminal"})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), signInTimeout)
	cmd := exec.CommandContext(ctx, path, a.Login[1:]...)
	cmd.Env = agents.Scrub(os.Environ())
	cmd.Dir = os.TempDir()
	cmd.WaitDelay = time.Second
	detach(cmd)
	sv.mu.Lock()
	if sv.signingIn != nil {
		sv.signingIn()
	}
	sv.signingIn = cancel
	sv.mu.Unlock()
	if err := cmd.Start(); err != nil {
		cancel()
		writeJSON(w, 502, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	go func() {
		defer cancel()
		_ = cmd.Wait()
	}()
	writeJSON(w, 202, map[string]bool{"ok": true})
}

// loginState is "in", "out", or "" for a CLI too old to know the question or that did not answer.
func loginState(ctx context.Context, path string, args []string) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = agents.Scrub(os.Environ())
	cmd.Dir = os.TempDir()
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	switch {
	case notIn.Match(out):
		return "out"
	case err == nil:
		return "in"
	}
	return ""
}
