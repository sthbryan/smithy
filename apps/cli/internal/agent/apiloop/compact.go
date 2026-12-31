package apiloop

import (
	"context"
	"errors"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

const compactAt = 80

func compactPercent(o Options) int {
	if o.CompactPercent > 0 && o.CompactPercent < 100 {
		return o.CompactPercent
	}
	return compactAt
}

const compactPrompt = "Stop using tools. Write a summary of the work so far for yourself to continue from: the goal, what was done (files changed, commands run and their outcomes), what is left, and any facts you still need. Plain text only."

// compactedNote stands between the first message and the summary of the ones after it.
const compactedNote = "\n\n[The earlier work was compacted. Summary of it:]\n"

type nopSink struct{}

func (nopSink) Text(string)                       {}
func (nopSink) Tool(ToolCall, ToolResult)         {}
func (nopSink) Permission(ToolCall, bool, string) {}
func (nopSink) Usage(usage.Usage)                 {}

func compact(ctx context.Context, p Provider, req Request, o Options) ([]Message, usage.Usage, error) {
	if len(req.Messages) < 2 {
		return nil, usage.Usage{}, errors.New("nothing to compact")
	}
	sum, u, err := summarize(ctx, p, req, o, compactPrompt)
	if err != nil {
		return nil, u, err
	}
	return compacted(req.Messages, sum), u, nil
}

// summarize asks for a summary of req's messages as their next message, so that the provider still has
// them in its cache.
func summarize(ctx context.Context, p Provider, req Request, o Options, prompt string) (string, usage.Usage, error) {
	msgs := make([]Message, len(req.Messages), len(req.Messages)+1)
	copy(msgs, req.Messages)
	if last := msgs[len(msgs)-1]; last.Role == RoleUser {
		msgs[len(msgs)-1] = Message{Role: RoleUser, Parts: append(append([]Part{}, last.Parts...), Part{Text: prompt})}
	} else {
		msgs = append(msgs, UserText(prompt))
	}
	req.Messages = msgs
	rep, err := stream(ctx, p, req, nopSink{}, o)
	if err != nil {
		return "", usage.Usage{}, err
	}
	if rep.Usage.CostUSD == nil {
		rep.Usage.CostUSD = Cost(o.Provider, req.Model, rep.Usage)
	}
	var sum strings.Builder
	for _, part := range rep.Parts {
		sum.WriteString(part.Text)
	}
	if strings.TrimSpace(sum.String()) == "" {
		return "", rep.Usage, errors.New("empty summary")
	}
	return strings.TrimSpace(sum.String()), rep.Usage, nil
}

// compacted is the conversation msgs as its first message and the summary sum.
func compacted(msgs []Message, sum string) []Message {
	var first strings.Builder
	for _, part := range msgs[0].Parts {
		first.WriteString(part.Text)
	}
	return []Message{UserText(first.String() + compactedNote + sum + "\n\nContinue the task from here.")}
}
