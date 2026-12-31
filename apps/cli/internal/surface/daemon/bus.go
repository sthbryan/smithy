package daemon

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

// MaxMail is the largest message one session may send another.
const MaxMail = 16 << 10

// MaxMailPerMinute caps what one session sends, so two agents cannot ping-pong without end;
// MaxMailKept caps the mail a session keeps in memory.
const (
	MaxMailPerMinute = 20
	MaxMailKept      = 200
)

var (
	errBusKey    = errors.New("unknown session key")
	errBusDenied = errors.New("not allowed")
)

type busSetter interface{ SetBus(id, key string) }

// BusKey is the secret a session's runner gets to speak for that session on the bus; it lives
// only in this daemon's memory, so a restart gives every session a new one.
func (sv *Server) BusKey(id string) string {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if sv.sessions[id] == nil {
		return ""
	}
	return sv.busKeyLocked(id)
}

func (sv *Server) busKeyLocked(id string) string {
	for k, v := range sv.busKeys {
		if v == id {
			return k
		}
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	if sv.busKeys == nil {
		sv.busKeys = map[string]string{}
	}
	k := hex.EncodeToString(b)
	sv.busKeys[k] = id
	return k
}

func (sv *Server) setBus(r Runner, id string) {
	if ar, ok := r.(*apiRunner); ok {
		sv.mu.Lock()
		k := sv.busKeyLocked(id)
		sv.mu.Unlock()
		ar.SetTasks(sv, k)
	}
	if bs, ok := r.(busSetter); ok {
		sv.mu.Lock()
		k := sv.busKeyLocked(id)
		sv.mu.Unlock()
		bs.SetBus(id, k)
		if as, ok := r.(interface{ SetApps(func() bool) }); ok {
			as.SetApps(func() bool { return sv.hasApps(k) })
		}
	}
	if ms, ok := r.(interface{ SetMergeWay(func() string) }); ok {
		ms.SetMergeWay(func() string { return sv.mergeWay(id) })
	}
	if hs, ok := r.(hookSetter); ok {
		hs.SetHook(func() ([]string, func()) { return sv.hookEnv(id) })
	}
}

func (sv *Server) senderLocked(key string) (*live, error) {
	id, ok := sv.busKeys[key]
	if key == "" || !ok || sv.sessions[id] == nil {
		return nil, errBusKey
	}
	return sv.sessions[id], nil
}

func projectRoot(dir string) string {
	root := ""
	for _, p := range Projects().Projects {
		if InProject(dir, p.Dir) && len(p.Dir) > len(root) {
			root = p.Dir
		}
	}
	if root == "" {
		return dir
	}
	return root
}

// BusStart starts a child of the session that holds key, in the same project; the child
// records its parent.
func (sv *Server) BusStart(key string, req BusStartReq) (Session, error) {
	sv.mu.Lock()
	p, err := sv.senderLocked(key)
	var pid, pdir string
	var boss Session
	if err == nil {
		pid, pdir, boss = p.s.ID, p.s.Dir, p.s
		if req.Agent == "" {
			req.Agent, req.Model, req.Effort = p.s.Agent, or(req.Model, p.s.Model), or(req.Effort, p.s.Effort)
		}
	}
	sv.mu.Unlock()
	if err != nil {
		return Session{}, err
	}
	dir := req.Dir
	if dir == "" {
		dir = pdir
	}
	d, err := cleanDir(dir)
	if err != nil {
		return Session{}, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	if !InProject(d, projectRoot(pdir)) {
		return Session{}, fmt.Errorf("%w: a child session starts in its parent's project", errBusDenied)
	}
	msg := strings.TrimSpace(req.Message)
	if msg != "" {
		msg = "# " + or(line1(strings.TrimSpace(req.Title), 80), line1(msg, 80)) + "\n\n" + question(boss, "gives you this", msg)
	}
	return sv.newSession(pid, req.Agent, req.Model, req.Effort, d, msg, "session:"+pid, "")
}

// BusSend delivers text from the session that holds key to session to ("parent": its parent).
// To the name of a bot it goes on in the conversation they have, or opens one, whose answer comes back. Family (parent, child, sibling)
// always may; strangerMay says who else. An idle target gets it as a new turn, a busy one after its current turn.
func (sv *Server) BusSend(key, to, msg string) (Mail, error) { return sv.busSendOn(key, to, "", msg) }

// busSendOn is BusSend where topic says, by its title, which conversation with the bot to it goes to.
func (sv *Server) busSendOn(key, to, topic, msg string) (Mail, error) {
	return sv.send(key, to, topic, msg, false)
}

// send is busSendOn; result says that msg is what the work of to came to, sent by smithy itself (team.go). It comes
// once for each piece of work, so the limits are on giving the work: a result that is refused is lost.
func (sv *Server) send(key, to, topic, msg string, result bool) (Mail, error) {
	if strings.TrimSpace(msg) == "" || len(msg) > MaxMail {
		return Mail{}, fmt.Errorf("%w: text must be 1 to %d bytes", errBadRequest, MaxMail)
	}
	sv.mu.Lock()
	from, err := sv.senderLocked(key)
	if err != nil {
		sv.mu.Unlock()
		return Mail{}, err
	}
	if to == "parent" {
		to = from.s.Parent
		if to == "" {
			sv.mu.Unlock()
			return Mail{}, fmt.Errorf("%w: this session has no parent", errBusDenied)
		}
	}
	f := from.s
	t := sv.sessions[to]
	if t == nil {
		sv.mu.Unlock()
		if !slices.Contains(sv.botNames(), to) {
			return Mail{}, errNoSession
		}
		c, err := sv.askBotIn(f, to, topic, msg)
		return Mail{From: f.ID, To: c.ID, Text: msg, Time: time.Now().UTC()}, err
	}
	if topic != "" {
		sv.mu.Unlock()
		return Mail{}, fmt.Errorf("%w: topic goes with the name of a bot; a session id is one conversation already", errBadRequest)
	}
	ts := t.s
	if ts.Bots != nil || ts.Group != "" && f.Parent != ts.ID {
		sv.mu.Unlock()
		return Mail{}, fmt.Errorf("%w: that is a group's conversation. To ask one of its bots something, send it to the bot by its name", errBusDenied)
	}
	asks, answers := sv.askedByLocked(ts, f), sv.answersLocked(from, t)
	now := time.Now()
	recent := from.sent[:0]
	for _, at := range from.sent {
		if now.Sub(at) < time.Minute {
			recent = append(recent, at)
		}
	}
	from.sent = recent
	if !result && len(recent) >= MaxMailPerMinute {
		sv.mu.Unlock()
		return Mail{}, fmt.Errorf("%w: %d messages in the last minute; wait for answers", errBusy, MaxMailPerMinute)
	}
	kin := family(f, ts)
	if !result && (f.Bot != "" || ts.Bot != "" && kin) && sv.saidLocked(from, t.s.ID) >= maxAnswers {
		sv.mu.Unlock()
		return Mail{}, fmt.Errorf("%w: you two said enough about this question (%d messages each). Go on with what you have", errBusDenied, maxAnswers)
	}
	from.sent = append(from.sent, now)
	sv.mu.Unlock()
	if ts.ID == f.ID {
		return Mail{}, fmt.Errorf("%w: that is this session", errBusDenied)
	}
	if !kin && !result {
		if err := sv.strangerMay(f, ts); err != nil {
			return Mail{}, err
		}
	}
	if err := sv.SendSession(ts.ID, framed(f, ts, msg, asks, answers), "session:"+f.ID); err != nil {
		return Mail{}, err
	}
	m := Mail{From: f.ID, To: ts.ID, Text: msg, Time: time.Now().UTC()}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	seq, err := sv.appendLocked(KindSessionMail, ts.ID, m)
	if err != nil {
		return Mail{}, err
	}
	m.N = seq
	sv.addMailLocked(m)
	return m, nil
}

func relation(from, to Session) string {
	switch {
	case to.Parent == from.ID:
		return "your parent session"
	case from.Parent == to.ID:
		return "your child session"
	case from.Parent != "" && from.Parent == to.Parent:
		return "a sibling session"
	default:
		return "which you did not start"
	}
}

// framed is msg as session to reads it. asks says that it is a question for to, answers that it is what to asked for.
func framed(from, to Session, msg string, asks, answers bool) string {
	if asks && !answers {
		return question(from, "writes to you again", msg)
	}
	if !answers {
		return fmt.Sprintf("%s writes to you. When it gives you work, do it as you would for the user; when it tells you something, use it. %s\n%s\n"+
			"%s: what you did, how you checked it and what is left. When there is no work in it, answer only %s. "+
			"Only to ask something before you can go on, use the smithy MCP tool send, to %q.",
			writer(from), noRights, tagged("message", from.ID, msg), goesBack, nothingToSay, from.ID)
	}
	tell := ""
	if to.Instructions != "" {
		tell = " and tell the people here what matters of it. When there is nothing they need to know, end with a line that says only " + nothingToSay
	}
	return fmt.Sprintf("%s answers what you asked. %s\n%s\nGo on with your work%s. When something is missing or wrong in it, say what with the smithy MCP tool send, to %q.",
		writer(from), noRights, tagged("answer", or(from.Bot, from.ID), msg), tell, from.ID)
}

func (sv *Server) addMailLocked(m Mail) {
	for _, id := range []string{m.From, m.To} {
		if l := sv.sessions[id]; l != nil && (len(l.mail) == 0 || l.mail[len(l.mail)-1].N != m.N) {
			l.mail = append(l.mail, m)
			if len(l.mail) > MaxMailKept {
				l.mail = l.mail[len(l.mail)-MaxMailKept:]
			}
		}
	}
}

func (sv *Server) applyMailLocked(e store.Event) {
	var m Mail
	if json.Unmarshal(e.Data, &m) == nil && m.From != "" && m.To != "" {
		m.N = e.Seq
		sv.addMailLocked(m)
	}
}

// BusInbox is the mail the session that holds key received after N since.
func (sv *Server) BusInbox(key string, since int64) ([]Mail, error) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	l, err := sv.senderLocked(key)
	if err != nil {
		return nil, err
	}
	out := []Mail{}
	for _, m := range l.mail {
		if m.To == l.s.ID && m.N > since {
			out = append(out, m)
		}
	}
	return out, nil
}

// Mail is every message session id sent or received, oldest first.
func (sv *Server) Mail(id string) []Mail {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if l := sv.sessions[id]; l != nil {
		return append([]Mail{}, l.mail...)
	}
	return []Mail{}
}

func busErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errBusKey):
		writeJSON(w, 403, map[string]string{"error": err.Error()})
	case errors.Is(err, errBusDenied):
		writeJSON(w, 403, map[string]string{"error": strings.TrimPrefix(err.Error(), errBusDenied.Error()+": ")})
	default:
		sessionErr(w, err)
	}
}

func (sv *Server) busSend(w http.ResponseWriter, r *http.Request) {
	var req struct{ To, Topic, Text string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxMail+4<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"to\":…,\"text\":…}"})
		return
	}
	m, err := sv.busSendOn(r.Header.Get(api.BusKeyHeader), req.To, req.Topic, req.Text)
	if err != nil {
		busErr(w, err)
		return
	}
	writeJSON(w, 201, m)
}

func (sv *Server) busInbox(w http.ResponseWriter, r *http.Request) {
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	ms, err := sv.BusInbox(r.Header.Get(api.BusKeyHeader), since)
	if err != nil {
		busErr(w, err)
		return
	}
	writeJSON(w, 200, ms)
}

func (sv *Server) busStart(w http.ResponseWriter, r *http.Request) {
	var req BusStartReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxMessage+4<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"agent\":…,\"dir\":…,\"message\":…}"})
		return
	}
	s, err := sv.BusStart(r.Header.Get(api.BusKeyHeader), req)
	if err != nil && s.ID == "" {
		busErr(w, err)
		return
	}
	writeJSON(w, 201, s)
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
