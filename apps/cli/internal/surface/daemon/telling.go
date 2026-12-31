package daemon

import (
	"cmp"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
)

// What a notice says: who first, and then what. Not everything that happens is one: what a bot does for another
// agent is told to that one, and a bot that woke by itself and found nothing says nothing.

// hear follows what was said in a session, for the notice of its end: who wrote last and what the agent said since.
func hear(buf map[string]string, e store.Event) {
	by, said := "by|"+e.Session, "said|"+e.Session
	switch e.Kind {
	case KindSessionTool: // what it said before a step is not its answer
		delete(buf, said)
	case KindSessionText, KindSessionMessage:
		var d map[string]string
		if json.Unmarshal(e.Data, &d) != nil {
			return
		}
		switch {
		case e.Kind == KindSessionText:
			b := buf[said] + d["text"]
			buf[said] = strings.ToValidUTF8(b[max(0, len(b)-maxChatBuf):], "")
		case d["role"] == "agent":
			buf[said] = cmp.Or(buf[said], d["text"])
		default:
			buf[by] = d["by"]
			delete(buf, said)
		}
	}
}

// endNote is the end of a session's turn as a notice, keyed by its event; false when it is no news to a person.
func (sv *Server) endNote(buf map[string]string, e store.Event) (connect.Note, bool) {
	var d map[string]string
	if e.Kind != KindSessionStatus || json.Unmarshal(e.Data, &d) != nil {
		return connect.Note{}, false
	}
	n := connect.Note{Key: "session|" + e.Session + "|" + strconv.FormatInt(e.Seq, 10), Session: e.Session}
	who, isBot := sv.called(e.Session)
	said := buf["said|"+e.Session]
	switch d["status"] {
	case StatusDone:
		if d["detail"] == "stopped" || quiet(said) {
			return connect.Note{}, false
		}
		n.Kind, n.Title, n.Text = KindSessionDone, who+" is done", gist(said)
		if isBot {
			n.Title = who + " answered"
		}
	case StatusFailed:
		n.Kind, n.Title, n.Text = KindSessionFailed, who+" could not finish", line1(strings.TrimPrefix(d["detail"], "smithy agent: "), 300)
	default:
		return connect.Note{}, false
	}
	if from, ok := strings.CutPrefix(buf["by|"+e.Session], "session:"); ok && !sv.worksFor(from, e.Session) {
		return connect.Note{}, false // who asked gets the answer, not the person
	}
	return n, true
}

// called is how a notice names a session: its bot, or its title.
func (sv *Server) called(id string) (name string, isBot bool) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	l := sv.sessions[id]
	switch {
	case l == nil:
		return "A session", false
	case l.s.Bot == bots.Default:
		return "Smithy", true
	case l.s.Bot != "":
		return l.s.Bot, true
	}
	return cmp.Or(line1(l.s.Title, 80), "A session"), false
}

// worksFor reports whether session id does what session boss asked of it.
func (sv *Server) worksFor(id, boss string) bool {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	l, b := sv.sessions[id], sv.sessions[boss]
	return l != nil && b != nil && (l.s.Parent == boss || sv.askedByLocked(l.s, b.s))
}

// gist is the first lines of an answer as plain words.
func gist(said string) string {
	var out []string
	for l := range strings.Lines(said) {
		l = strings.TrimSpace(strings.NewReplacer("**", "", "`", "").Replace(strings.TrimLeft(strings.TrimSpace(l), "#>*- ")))
		if l != "" {
			out = append(out, l)
		}
	}
	return line1(strings.Join(out, " "), 300)
}

// asksYou names who asks, on a decision that says only that there is one.
func (sv *Server) asksYou(n connect.Note) connect.Note {
	if n.Title == decisionTitle && n.Server == "" {
		if name, _ := sv.called(n.Session); name != "A session" {
			n.Title = name + " asks you"
		}
	}
	n.Quiet = muted().has(n.Kind, sv.botOf(n.Server, n.Session))
	return n
}

// botOf is the bot of session id of this daemon, "" for none.
func (sv *Server) botOf(server, id string) string {
	if server != "" {
		return ""
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if l := sv.sessions[id]; l != nil {
		return l.s.Bot
	}
	return ""
}

// mutes is notify.mute: the kinds of notices, and the bots as bot:<name>, that only wait in the inbox.
type mutes []string

func muted() mutes {
	return strings.FieldsFunc(config.Get("notify.mute", ""), func(r rune) bool { return r == ',' || r == ' ' })
}

func (m mutes) has(kind, bot string) bool {
	return slices.Contains(m, kind) || bot != "" && slices.Contains(m, "bot:"+bot)
}
