package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// This file changes what an open conversation runs on: its agent, its model, its effort and, for a bot, the
// project it works in. Every runner gets the conversation so far, so what comes next goes on with it.

// switchNote is the transcript line a change of agent or model leaves, so no switch is silent.
func switchNote(from, to Session) string {
	if from.Agent != to.Agent {
		return "From here " + cmp.Or(agents.DisplayName(to.Agent), to.Agent) + " goes on, with the conversation so far."
	}
	name := func(m string) string { return cmp.Or(m, "the agent default") }
	return "model: " + name(from.Model) + " → " + name(to.Model) + " for the next turns"
}

// movedNote is the line a conversation gets when it goes on in another project.
func movedNote(dir string) string { return "Works in " + filepath.Base(dir) + " from here." }

// SetSessionModel is SetSessionAgent for the agent the session has.
func (sv *Server) SetSessionModel(id, model, effort string) (Session, error) {
	return sv.SetSessionAgent(id, "", model, effort)
}

// SetSessionAgent sets the agent ("" for the one it has), model and effort a session's next turns run with.
// Its runner is ended so the next message starts one with them; a session mid-turn is refused. A
// conversation longer than the new agent takes in one prompt is summarized first, when that agent can.
func (sv *Server) SetSessionAgent(id, agent, model, effort string) (Session, error) {
	if err := ValidModel(model); err != nil {
		return Session{}, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	sv.mu.Lock()
	was, err := sv.switchableLocked(id)
	sv.mu.Unlock()
	if err != nil {
		return Session{}, err
	}
	next := was
	next.Agent, next.Model, next.Effort = cmp.Or(agent, was.Agent), model, effort
	other := next.Agent != was.Agent
	switch {
	case other:
		if err := sv.canRun(&next); err != nil {
			return Session{}, err
		}
	case strings.HasPrefix(next.Agent, "api:"):
		return Session{}, fmt.Errorf("%w: an API session's model is part of its agent; name the agent with it", errBadRequest)
	default:
		if err := ValidEffort(next.Agent, effort); err != nil {
			return Session{}, fmt.Errorf("%w: %v", errBadRequest, err)
		}
	}
	s, long, err := sv.switchTo(id, was, next)
	if err == nil && long {
		_ = sv.CompactSession(id)
	}
	return s, err
}

// canRun fits next's model and effort to the agent it moves to, and says why that one cannot run here.
func (sv *Server) canRun(next *Session) error {
	if err := ValidAgent(next.Agent); err != nil {
		return fmt.Errorf("%w: %v", errBadRequest, err)
	}
	if strings.HasPrefix(next.Agent, "api:") {
		next.Model = ""
	}
	if ValidEffort(next.Agent, next.Effort) != nil {
		next.Effort = ""
	}
	next.Role, next.Provider = "", ""
	rf := sv.Runners
	if rf == nil {
		rf = DefaultRunner
	}
	r, err := rf(next.Agent, next.Model, next.Dir, filepath.Join(SessionsDir(), next.ID))
	if err != nil {
		return fmt.Errorf("%w: %v", errBadRequest, text.Clean(err.Error()))
	}
	r.Close()
	return nil
}

// switchTo writes the change from was to next; long says the conversation has to be summarized for it.
func (sv *Server) switchTo(id string, was, next Session) (s Session, long bool, err error) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	now, err := sv.switchableLocked(id)
	if err != nil {
		return Session{}, false, err
	}
	if now.Agent != was.Agent || now.Dir != was.Dir {
		return Session{}, false, fmt.Errorf("%w: the session changed meanwhile; try again", errBusy)
	}
	l := sv.sessions[id]
	ev := map[string]string{"model": next.Model, "effort": next.Effort}
	if next.Agent != was.Agent {
		ev["agent"] = next.Agent
	}
	if _, err := sv.appendLocked(KindSessionModel, id, ev); err != nil {
		return Session{}, false, err
	}
	if next.Agent != was.Agent || next.Model != was.Model {
		_, _ = sv.appendLocked(KindSessionNotice, id, map[string]string{"text": switchNote(was, next)})
	}
	l.s.Agent, l.s.Model, l.s.Effort, l.s.Role, l.s.Provider = next.Agent, next.Model, next.Effort, next.Role, next.Provider
	l.endRunner()
	long = next.Agent != was.Agent && !strings.HasPrefix(next.Agent, "api:") && canCompact(next.Agent) &&
		transcriptBytes(sv.effectiveHistoryLocked(l)) > transcriptCap(next.Agent, next.Model)
	return l.s, long, nil
}

// switchableLocked is session id when nothing runs in it.
func (sv *Server) switchableLocked(id string) (Session, error) {
	l := sv.sessions[id]
	if l == nil {
		return Session{}, errNoSession
	}
	if l.midTurn() {
		return Session{}, fmt.Errorf("%w: the session is mid-turn; wait for it or /stop it first", errBusy)
	}
	return l.s, nil
}

// endRunner ends the runner between two turns; the next message starts one with what the session says then.
func (l *live) endRunner() {
	l.context = nil
	if l.runner != nil && !l.stopped {
		l.stopped = true
		l.cancel()
	}
}

func (sv *Server) setSessionModel(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Agent  string `json:"agent"` // "" keeps the one it has
		Model  string `json:"model"`
		Effort string `json:"effort"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"agent\":…,\"model\":…,\"effort\":…}"})
		return
	}
	s, err := sv.SetSessionAgent(r.PathValue("id"), req.Agent, req.Model, req.Effort)
	if err != nil {
		sessionErr(w, err)
		return
	}
	writeJSON(w, 200, s)
}

// SetSessionDir makes a conversation with a bot go on in the project dir. A coding session stays where its
// change is; one in a chat app stays in the project of its channel.
func (sv *Server) SetSessionDir(id, dir string) (Session, error) {
	d, err := cleanDir(dir)
	if err != nil {
		return Session{}, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	s, err := sv.moveTo(id, d)
	if err == nil && sv.Changes != nil {
		go sv.refreshChanges(id, true)
	}
	return s, err
}

func (sv *Server) moveTo(id, dir string) (Session, error) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	s, err := sv.switchableLocked(id)
	switch {
	case err != nil:
		return Session{}, err
	case s.Bot == "" || s.Channel != "" && s.Channel != webChannel:
		return Session{}, fmt.Errorf("%w: only a conversation held with a bot in Smithy changes project", errBadRequest)
	case s.Dir == dir:
		return s, nil
	}
	if _, err := sv.appendLocked(KindSessionDir, id, map[string]string{"dir": dir}); err != nil {
		return Session{}, err
	}
	_, _ = sv.appendLocked(KindSessionNotice, id, map[string]string{"text": movedNote(dir)})
	l := sv.sessions[id]
	l.s.Dir = dir
	l.endRunner()
	return l.s, nil
}

func (sv *Server) setSessionDir(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Dir string `json:"dir"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil || req.Dir == "" {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"dir\":…}"})
		return
	}
	s, err := sv.SetSessionDir(r.PathValue("id"), req.Dir)
	if err != nil {
		sessionErr(w, err)
		return
	}
	writeJSON(w, 200, s)
}

// projectsNamed are the projects of this machine called name, or in the folder name.
func (sv *Server) projectsNamed(name string) []Known {
	return slices.DeleteFunc(sv.withKnown(Projects()).Known, func(k Known) bool { return k.Dir != name && !strings.EqualFold(k.Name, name) })
}

// NameProject is the MCP tool project of the chat session that holds key: it lists the projects of this
// machine, or takes the conversation to the one the person named, after this answer.
func (sv *Server) NameProject(_ context.Context, key string, q api.ProjectReq) (string, error) {
	s, err := sv.chatSession(key)
	if err != nil {
		return "", err
	}
	known := sv.withKnown(Projects()).Known
	here := "This conversation works in " + s.Dir + "."
	if q.Name == "" {
		var b strings.Builder
		b.WriteString(here + " The projects on this machine:")
		for _, k := range known {
			b.WriteString("\n- " + k.Name + ": " + k.Dir)
		}
		return b.String(), nil
	}
	if s.Bot == "" || s.Channel != webChannel {
		return "", fmt.Errorf("%w: this conversation belongs to the project of its channel, %s", errBadRequest, s.Dir)
	}
	hits := sv.projectsNamed(q.Name)
	switch {
	case len(hits) == 0:
		return "No project here is called " + q.Name + ". Nothing changed. Call project with no name to see them, and ask the person which one they mean.", nil
	case len(hits) > 1:
		all := make([]string, len(hits))
		for i, k := range hits {
			all[i] = k.Dir
		}
		return "Several projects are called " + q.Name + ": " + strings.Join(all, ", ") + ". Nothing changed. Ask the person which one, and pass its folder.", nil
	case hits[0].Dir == s.Dir:
		return here, nil
	}
	sv.mu.Lock()
	if l := sv.sessions[s.ID]; l != nil {
		l.move = hits[0].Dir
	}
	sv.mu.Unlock()
	return "After this answer, this conversation goes on in " + hits[0].Dir + ". End your turn now and say so; the work there starts with the next message.", nil
}
