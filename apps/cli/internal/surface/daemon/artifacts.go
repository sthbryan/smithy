package daemon

import (
	"net/http"

	"github.com/Zovaris/smithy/apps/cli/internal/data/artifact"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/mcp"
)

// ArtifactLink is the full address of an artifact's path on the running daemon, "" when none runs.
func ArtifactLink(path string) string {
	i := Running()
	if i == nil {
		return ""
	}
	return i.URL() + path
}

// OpenArtifact opens an artifact's path in the browser, starting the local daemon when none runs. A person
// runs it: a daemon an agent starts would keep that agent's sandbox.
func OpenArtifact(path string, open func(string) error) (string, error) {
	c, err := startedClient()
	if err != nil {
		return "", err
	}
	return c.Base + path, open(c.Base + path)
}

// publisher is the session with this key, for the tool artifact of an agent the daemon runs itself.
func (l localTasker) publisher() mcp.Publisher {
	l.sv.mu.Lock()
	defer l.sv.mu.Unlock()
	p := mcp.Publisher{Link: ArtifactLink}
	if s, err := l.sv.senderLocked(l.key); err == nil {
		p.Folder, p.Agent, p.Session = s.s.Dir, s.s.Agent, s.s.ID
	}
	return p
}

func (sv *Server) listArtifacts(w http.ResponseWriter, _ *http.Request) {
	l := api.ArtifactList{On: artifact.Enabled(), Artifacts: artifact.List()}
	if sv.StatsDemo {
		l = api.ArtifactList{On: true, Artifacts: []api.Artifact{}}
	}
	writeJSON(w, 200, l)
}

func (sv *Server) removeArtifact(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	if err := artifact.Remove(r.PathValue("id")); err != nil {
		writeJSON(w, 404, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"removed": true})
}
