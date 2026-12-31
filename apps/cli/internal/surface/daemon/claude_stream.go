package daemon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

// claudeStream reads `claude -p --output-format stream-json --verbose` lines and reports them as a
// session's events: assistant text, each tool call when it starts and again with its result, and
// the final result's text and usage. With --include-partial-messages the text comes as it is written,
// and once more whole, which then only adds what is missing. Lines that are not stream JSON are left to
// the caller.
type claudeStream struct {
	said    strings.Builder // of the text block that is being written
	pending map[string]pendingTool
	result  string
	usage   *usage.Usage
	prompt  int64
	init    *claudeInit
	now     func() time.Time
}

type pendingTool struct {
	name  string
	input json.RawMessage
	at    time.Time
}

func newClaudeStream() *claudeStream {
	return &claudeStream{pending: map[string]pendingTool{}, now: time.Now}
}

type streamBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

// line handles one log line; false when it is not a claude stream event.
func (c *claudeStream) line(l []byte, e Emit) bool {
	l = bytes.TrimSpace(l)
	if len(l) == 0 || l[0] != '{' {
		return false
	}
	var ev struct {
		Type    string `json:"type"`
		Subtype string `json:"subtype"`
		Message struct {
			Content []streamBlock `json:"content"`
			Usage   *struct {
				Input      int64 `json:"input_tokens"`
				CacheRead  int64 `json:"cache_read_input_tokens"`
				CacheWrite int64 `json:"cache_creation_input_tokens"`
			} `json:"usage"`
		} `json:"message"`
		Parent string          `json:"parent_tool_use_id"` // a subagent's
		Event  json.RawMessage `json:"event"`
	}
	if json.Unmarshal(l, &ev) != nil || ev.Type == "" {
		return false
	}
	switch ev.Type {
	case "system":
		if ev.Subtype == "init" {
			var in claudeInit
			if json.Unmarshal(l, &in) == nil {
				c.init = &in
			}
		}
	case "stream_event":
		if ev.Parent == "" {
			c.partial(ev.Event, e)
		}
	case "assistant":
		if u := ev.Message.Usage; u != nil {
			c.prompt = u.Input + u.CacheRead + u.CacheWrite
		}
		for _, b := range ev.Message.Content {
			switch b.Type {
			case "text":
				t := b.Text
				if ev.Parent == "" {
					t = strings.TrimPrefix(t, c.said.String())
					c.said.Reset()
				}
				if strings.TrimSpace(t) != "" {
					e.Text(t)
				}
				if f, ok := e.(interface{ flush() }); ok {
					f.flush() // its last word waits for no more
				}
			case "tool_use":
				c.pending[b.ID] = pendingTool{name: b.Name, input: b.Input, at: c.now()}
				toolStart(e, ToolEvent{ID: b.ID, Name: b.Name, Args: b.Input})
			}
		}
	case "user":
		for _, b := range ev.Message.Content {
			if b.Type != "tool_result" {
				continue
			}
			p, ok := c.pending[b.ToolUseID]
			if !ok {
				continue
			}
			delete(c.pending, b.ToolUseID)
			e.Tool(ToolEvent{ID: b.ToolUseID, Name: p.name, Args: p.input, Output: blockText(b.Content), IsError: b.IsError,
				Took: fmt.Sprintf("%.1fs", c.now().Sub(p.at).Seconds())})
		}
	case "rate_limit_event":
		if lim, ok := e.(interface{ Limits(PlanLimits) }); ok {
			if p, ok := planLimits(l); ok {
				lim.Limits(p)
			}
		}
	case "result":
		if u, text, ok := usage.FromClaude(l); ok {
			u.Context = c.prompt
			c.result, c.usage = text, &u
		}
	}
	return true
}

// partial reports the text of a message while it is written.
func (c *claudeStream) partial(raw json.RawMessage, e Emit) {
	var ev struct {
		Type  string `json:"type"`
		Delta struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	}
	if json.Unmarshal(raw, &ev) != nil {
		return
	}
	switch {
	case ev.Type == "message_start" && c.said.Len() > 0: // the one before broke off, and is written again
		c.said.Reset()
		e.Text("\n\n")
	case ev.Delta.Type == "text_delta" && ev.Delta.Text != "":
		c.said.WriteString(ev.Delta.Text)
		e.Text(ev.Delta.Text)
	}
}

// blockText is a tool_result's content: a string, or the text of its text blocks.
func blockText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []streamBlock
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	var out []string
	for _, p := range parts {
		if p.Type == "text" {
			out = append(out, p.Text)
		}
	}
	return strings.Join(out, "\n")
}
