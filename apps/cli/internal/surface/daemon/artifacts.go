package daemon

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/data/artifact"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/mcp"
)

const (
	// KindArtifact is what happened to an artifact (api.ArtifactEvent), and the notice of a new one.
	KindArtifact = "artifact"
	// KindArtifactChanged is the notice of one published again: only the inbox keeps it.
	KindArtifactChanged = "artifact_changed"
	// changedEvery is how often at most an artifact that keeps changing is news again.
	changedEvery = 6 * time.Hour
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

// TellArtifact records what another process (smithy mcp, smithy artifact) did to an artifact. The daemon
// reads what others add to the store every second (PickUp), and one that starts later finds it there.
func TellArtifact(session string, e api.ArtifactEvent) {
	err := func() error {
		st, err := store.Open(store.DefaultPath())
		if err != nil {
			return err
		}
		defer st.Close()
		b, err := json.Marshal(e)
		if err != nil {
			return err
		}
		_, err = st.Append(store.Event{Kind: KindArtifact, Session: session, Data: b})
		return err
	}()
	if err != nil {
		fmt.Fprintln(os.Stderr, "smithy: the artifact is saved, but no notice was sent:", err)
	}
}

// toldArtifact is TellArtifact for what the daemon does itself.
func (sv *Server) toldArtifact(session string, e api.ArtifactEvent) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if _, err := sv.appendLocked(KindArtifact, session, e); err != nil {
		sv.log("artifact: " + err.Error())
		return
	}
	sv.keepArtifactLocked(session, e)
	sv.touchArtifactLocked(e.ID)
}

// keepArtifactLocked takes in one event: what the artifact is now, and that session has it.
func (sv *Server) keepArtifactLocked(session string, e api.ArtifactEvent) {
	if e.State == artifact.Removed {
		delete(sv.artifacts, e.ID)
		return
	}
	if sv.artifacts == nil {
		sv.artifacts = map[string]api.Artifact{}
	}
	sv.artifacts[e.ID] = e.Artifact
	if l := sv.sessions[session]; l != nil && !slices.Contains(l.artifacts, e.ID) {
		l.artifacts = append(l.artifacts, e.ID)
	}
}

// touchArtifactLocked shows what artifact id is now in the links of every session that has it.
func (sv *Server) touchArtifactLocked(id string) {
	for sid, l := range sv.sessions {
		if slices.Contains(l.artifacts, id) || slices.Contains(l.s.Links, artifactRef+id) {
			sv.setLinksLocked(sid, l, l.lastLinks(sid))
		}
	}
}

// artifactNote is the notice of an artifact's event. who made it is its agent when nobody says better.
func artifactNote(e store.Event, who string) (connect.Note, bool) {
	var a api.ArtifactEvent
	if e.Kind != KindArtifact || json.Unmarshal(e.Data, &a) != nil || a.ID == "" {
		return connect.Note{}, false
	}
	n := connect.Note{Key: "artifact|" + a.ID, Kind: KindArtifact, Session: e.Session, Artifact: a.ID, Text: "New artifact"}
	did := "made"
	switch a.State {
	case artifact.New:
	case artifact.Changed:
		nth := a.Updated.Sub(a.Created) / changedEvery
		if nth < 1 {
			return connect.Note{}, false
		}
		n.Key += "|" + strconv.FormatInt(int64(nth), 10)
		n.Kind, n.Text, did = KindArtifactChanged, "Artifact changed", "changed"
	default:
		return connect.Note{}, false
	}
	title := "“" + line1(a.Title, 80) + "”"
	if who == "" && a.Agent != "" {
		who = agents.DisplayName(a.Agent)
	}
	if n.Title = line1(who, 40) + " " + did + " " + title; who == "" {
		n.Title = n.Text + ": " + title
	}
	return n, true
}

// publisher is the session with this key, for the tool artifact of an agent the daemon runs itself.
func (l localTasker) publisher() mcp.Publisher {
	l.sv.mu.Lock()
	defer l.sv.mu.Unlock()
	p := mcp.Publisher{Link: ArtifactLink, Tell: l.sv.toldArtifact}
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
	sv.mu.Lock()
	for i := range l.Artifacts {
		sv.fromLocked(&l.Artifacts[i])
	}
	sv.mu.Unlock()
	writeJSON(w, 200, l)
}

// fromLocked says what the conversation that made a knows: its bot, and where to go on with it. One that was
// cut goes on in another.
func (sv *Server) fromLocked(a *api.Artifact) {
	l := sv.sessions[a.Session]
	if l == nil {
		return
	}
	a.Bot = l.s.Bot
	for sv.sessions[l.s.CutTo] != nil {
		l = sv.sessions[l.s.CutTo]
	}
	a.From = &api.ArtifactFrom{ID: l.s.ID, Title: l.s.Title, Routine: l.s.Routine, Archived: l.s.Archived}
}

func (sv *Server) removeArtifact(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	if err := artifact.Remove(artifact.Page{ID: r.PathValue("id"), Tell: sv.toldArtifact}); err != nil {
		writeJSON(w, 404, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"removed": true})
}

// linkedArtifacts are the artifacts ids, the last changed first.
func (sv *Server) linkedArtifacts(l *live, ids []string) []LinkArtifact {
	var as []api.Artifact
	for _, id := range ids {
		if a, ok := sv.artifacts[id]; ok {
			as = append(as, a)
		}
	}
	slices.SortStableFunc(as, func(a, b api.Artifact) int { return b.Updated.Compare(a.Updated) })
	var out []LinkArtifact
	for _, a := range as[:min(len(as), artifactsMax)] {
		ref := artifactRef + a.ID
		out = append(out, LinkArtifact{ID: a.ID, Ref: ref, Title: cmp.Or(l.titles[ref], a.Title), Path: artifact.Path(a.ID)})
	}
	return out
}

// findArtifacts reads the attached artifacts the log says nothing of: they were published before it did,
// or by a conversation that is gone.
func (sv *Server) findArtifacts() {
	for _, l := range sv.sessions {
		for _, ref := range l.s.Links {
			id, ok := strings.CutPrefix(ref, artifactRef)
			if _, known := sv.artifacts[id]; !ok || known {
				continue
			}
			if a, err := artifact.Get(id); err == nil {
				sv.keepArtifactLocked("", api.ArtifactEvent{Artifact: a})
			}
		}
	}
}
