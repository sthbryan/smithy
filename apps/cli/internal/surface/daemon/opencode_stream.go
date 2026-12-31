package daemon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

// opencodeStream reads `opencode run --format json` lines and reports them as a session's events:
// each text part, each finished tool call as a tool row, and the tokens, cost and time (step start
// to finish) every step reports. The reply is the text parts joined; the "> build · model" banner the
// plain format prints never appears in this format. Lines that are not its events are left to the caller.
//
// That format has each text part whole. Its pieces come before it through delta, when opencode loaded
// livePlugin; the part then only adds what is missing.
type opencodeStream struct {
	texts []string
	usage *usage.Usage
	err   string
	step  int64

	session, message string          // whose step runs now
	past             map[string]bool // the messages before it
	ended            int             // how many of its text parts came whole
	said             string          // of the next part, what its pieces said
	early            []opencodeDelta // pieces read before the line that says whose they are
}

// opencodeDelta is a piece of a text part, as livePlugin writes it.
type opencodeDelta struct {
	Session string `json:"sessionID"`
	Message string `json:"assistantMessageID"`
	Ordinal int    `json:"ordinal"` // which of its message's text parts it is of
	Text    string `json:"delta"`
}

// livePlugin is the opencode plugin that writes each piece of text to FILE as the model writes it,
// which run --format json leaves out. An emoji cut in two waits for its other half.
const livePlugin = `import { appendFileSync } from "node:fs"
export default {
  id: "smithy-live-text",
  setup(ctx) {
    const cut = {}
    ;(async () => {
      for await (const { type, data } of ctx.event.subscribe()) {
        if (type !== "session.text.delta") continue
        const { sessionID, assistantMessageID, ordinal } = data
        const key = assistantMessageID + ordinal
        let delta = (cut[key] ?? "") + data.delta
        cut[key] = /[\ud800-\udbff]$/.test(delta) ? delta.slice(-1) : ""
        if (cut[key]) delta = delta.slice(0, -1)
        appendFileSync(FILE, JSON.stringify({ sessionID, assistantMessageID, ordinal, delta }) + "\n")
      }
    })().catch(() => {})
  },
}
`

const opencodeContent = "OPENCODE_CONFIG_CONTENT"

// opencodeLive writes livePlugin for one turn next to base. It returns the variable that loads it, the
// file the pieces come in, which is not in the plugin's folder because opencode watches that one, and
// the call that deletes both. A person's own OPENCODE_CONFIG_CONTENT is left alone: env is "" then, as
// when the plugin cannot be written, and the text comes in whole parts.
func opencodeLive(base string) (env, file string, done func()) {
	dir, file := base+".live", base+".live.jsonl"
	done = func() { _, _ = os.RemoveAll(dir), os.Remove(file) }
	if os.Getenv(opencodeContent) != "" {
		return "", "", done
	}
	name, _ := json.Marshal(file)
	conf, _ := json.Marshal(map[string][]string{"plugins": {dir}})
	js := strings.Replace(livePlugin, "(FILE,", "("+string(name)+",", 1)
	if os.MkdirAll(dir, 0o700) != nil || os.WriteFile(file, nil, 0o600) != nil || os.WriteFile(filepath.Join(dir, "index.js"), []byte(js), 0o600) != nil {
		return "", "", done
	}
	return opencodeContent + "=" + string(conf), file, done
}

type opencodePart struct {
	ID      string `json:"id"`
	Message string `json:"messageID"`
	Type    string `json:"type"`
	Text    string `json:"text"`
	Tool    string `json:"tool"`
	State   struct {
		Status string          `json:"status"`
		Input  json.RawMessage `json:"input"`
		Output string          `json:"output"`
		Error  string          `json:"error"`
		Time   struct {
			Start int64 `json:"start"`
			End   int64 `json:"end"`
		} `json:"time"`
	} `json:"state"`
	Cost   float64 `json:"cost"`
	Tokens struct {
		Input, Output, Reasoning int64
		Cache                    *struct{ Read, Write int64 }
	} `json:"tokens"`
}

// opencodeTools maps opencode's tool names to the ones the transcript groups and labels.
var opencodeTools = map[string]string{"read": "Read", "shell": "Bash", "bash": "Bash", "edit": "Edit", "write": "Write", "patch": "Edit",
	"grep": "Grep", "glob": "Glob", "list": "LS", "webfetch": "WebFetch", "websearch": "WebSearch", "todowrite": "TodoWrite", "task": "Task"}

func opencodeTool(n string) string {
	if t, ok := opencodeTools[n]; ok {
		return t
	}
	if n == "" {
		return "Tool"
	}
	return strings.ToUpper(n[:1]) + n[1:]
}

// line handles one log line; false when it is not an opencode json event.
func (o *opencodeStream) line(l []byte, e Emit) bool {
	l = bytes.TrimSpace(l)
	if len(l) == 0 || l[0] != '{' {
		return false
	}
	var ev struct {
		Type    string       `json:"type"`
		At      int64        `json:"timestamp"`
		Session string       `json:"sessionID"`
		Part    opencodePart `json:"part"`
		Error   struct {
			Message      string `json:"message"`
			RetryAfterMs int64  `json:"retryAfterMs"`
		} `json:"error"`
	}
	if json.Unmarshal(l, &ev) != nil || ev.Type == "" {
		return false
	}
	p := ev.Part
	switch ev.Type {
	case "error":
		o.err = strings.TrimSpace(ev.Error.Message)
		if d := time.Duration(ev.Error.RetryAfterMs) * time.Millisecond; d >= time.Minute && o.err != "" {
			o.err += fmt.Sprintf(" (retry in ~%dh %dm)", int(d.Hours()), int(d.Minutes())%60)
		}
	case "step_start":
		o.step = ev.At
		if p.Message != o.message {
			if o.past == nil {
				o.past = map[string]bool{}
			}
			o.past[o.message] = true
			o.session, o.message, o.ended, o.said = ev.Session, p.Message, 0, ""
			o.replay(e)
		}
	case "text":
		// A part that says something else than its pieces did cannot take them back: the reply has it.
		if rest, ok := strings.CutPrefix(p.Text, o.said); ok && rest != "" && strings.TrimSpace(p.Text) != "" {
			o.say(rest, e)
		}
		if f, ok := e.(interface{ flush() }); ok {
			f.flush() // its last word waits for no more
		}
		if strings.TrimSpace(p.Text) != "" {
			o.texts = append(o.texts, p.Text)
		}
		o.ended++
		o.said = ""
		o.replay(e)
	case "tool_use":
		if p.State.Status != "completed" && p.State.Status != "error" {
			return true
		}
		out := p.State.Output
		if p.State.Status == "error" && out == "" {
			out = p.State.Error
		}
		t := ToolEvent{ID: p.ID, Name: opencodeTool(p.Tool), Args: p.State.Input, Output: out, IsError: p.State.Status == "error"}
		if d := p.State.Time.End - p.State.Time.Start; p.State.Time.Start > 0 && d >= 0 {
			t.Took = fmt.Sprintf("%.1fs", float64(d)/1000)
		}
		e.Tool(t)
	case "step_finish":
		u := usage.Usage{Input: p.Tokens.Input, Output: p.Tokens.Output + p.Tokens.Reasoning}
		if c := p.Tokens.Cache; c != nil {
			u.CacheRead, u.CacheWrite, u.CacheReadKnown = c.Read, c.Write, true
		}
		u.Context = u.Input + u.CacheRead + u.CacheWrite
		if o.step > 0 && ev.At >= o.step {
			u.GenMS = ev.At - o.step
		}
		o.step = 0
		if p.Cost > 0 {
			c := p.Cost
			u.CostUSD = &c
		}
		if o.usage == nil {
			o.usage = &u
		} else {
			s := o.usage.Add(u)
			o.usage = &s
		}
	}
	return true
}

// delta handles one line of livePlugin's file. opencode writes the two files at the same time, so a
// piece can be read before the line that starts its step, and after the one that has its part whole.
func (o *opencodeStream) delta(l []byte, e Emit) {
	var d opencodeDelta
	if json.Unmarshal(l, &d) == nil && d.Text != "" {
		o.piece(d, e)
	}
}

func (o *opencodeStream) piece(d opencodeDelta, e Emit) {
	switch {
	case o.session != "" && d.Session != o.session: // a subagent's
	case o.past[d.Message], d.Message == o.message && d.Ordinal < o.ended: // it came whole
	case d.Message != o.message, d.Ordinal > o.ended:
		o.early = append(o.early, d)
	default:
		o.say(d.Text, e)
	}
}

func (o *opencodeStream) replay(e Emit) {
	early := o.early
	o.early = nil
	for _, d := range early {
		o.piece(d, e)
	}
}

// say reports more of the part that is being written, set apart from the one before as in the reply.
func (o *opencodeStream) say(t string, e Emit) {
	if o.said == "" && len(o.texts) > 0 {
		e.Text("\n\n")
	}
	o.said += t
	e.Text(t)
}

// reply is the turn's answer: its text parts, in order, and what a stopped turn had of the next one.
func (o *opencodeStream) reply() string {
	return strings.TrimSpace(strings.Join(append(slices.Clone(o.texts), o.said), "\n\n"))
}
