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

// hear follows what the agent of a session said since somebody wrote to it, for the notice of its end.
func hear(buf map[string]string, e store.Event) {
	said := "said|" + e.Session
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
			delete(buf, said)
		}
	}
}

// endNote is the end of a session's turn as a notice, keyed by its event; false when it is no news to a person.
func (sv *Server) endNote(buf map[string]string, e store.Event) (connect.Note, bool) {
	var d map[string]string
	if e.Kind != KindSessionStatus || json.Unmarshal(e.Data, &d) != nil || d["aside"] != "" {
		return connect.Note{}, false // who asked gets the answer, not the person
	}
	g, _ := sv.session(e.Session)
	if g.Group != "" {
		return connect.Note{}, false // the group tells it
	}
	n := connect.Note{Key: "session|" + e.Session + "|" + strconv.FormatInt(e.Seq, 10), Session: e.Session}
	who, isBot := sv.called(e.Session)
	said := buf["said|"+e.Session]
	if d["answered"] != "" { // a person, while it goes on with what others wrote to it
		d["status"] = StatusDone
	}
	switch d["status"] {
	case StatusDone:
		if g.Bots != nil {
			said = cmp.Or(said, d["detail"])
		}
		if d["detail"] == "stopped" || quiet(said) || g.Bots != nil && said == "" {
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
	case l.s.Bots != nil:
		return cmp.Or(line1(l.s.Title, 48), "A group"), true
	}
	return cmp.Or(line1(l.s.Title, 48), "A session"), false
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

// asksYou names who asks, on a decision that says only that there is one. What a bot of a group asks is answered there.
func (sv *Server) asksYou(n connect.Note) connect.Note {
	if n.Title == decisionTitle && n.Server == "" {
		if name, _ := sv.called(n.Session); name != "A session" {
			n.Title = name + " asks you"
		}
	}
	n.Quiet = muted().has(n.Kind, sv.botOf(n.Server, n.Session))
	if s, ok := sv.session(n.Session); ok && n.Server == "" && s.Group != "" {
		n.Session = s.Group
	}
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
