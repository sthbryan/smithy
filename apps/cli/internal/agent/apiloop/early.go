package apiloop

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

const (
	// earlyAt is how much of the way to the point of compaction, in percent, starts the summary. The
	// rest is what the conversation may grow while it is written: 38k tokens of a 200k window.
	earlyAt = 80
	// earlyStale is how much of that point, in percent, may be said after the summary. Those messages
	// stay as they are, so past half of it the context would soon be full again.
	earlyStale = 50
	// earlyWait ends a summary that never comes.
	earlyWait = 5 * time.Minute
)

// earlyPrompt also keeps the summary short enough to be the one a conversation is stored with.
const earlyPrompt = compactPrompt + " Keep it under 8 KiB."

// Early writes the summary of a conversation in the background before its context is full, so that
// nobody waits for it at the limit. It holds one at a time and outlives a Run: the session it
// belongs to closes it. A nil Early writes none.
type Early struct {
	// Through is noted with each summary that starts: how much of its own record the owner knows to
	// be in the messages.
	Through int
	// Began, when set, hears of each summary that starts, with the call that stops it; what it returns
	// hears how that one ended.
	Began func(stop func()) func(summary string, u usage.Usage, err error)

	mu  sync.Mutex
	cur *draft
	wg  sync.WaitGroup
}

// Draft is a summary that was written ahead.
type Draft struct {
	Summary string
	Through int
}

type draft struct {
	Draft
	n      int   // the messages it sums up
	last   *Part // where the last of them is kept, which tells that they are still the same
	most   int   // the tokens that may follow them
	cancel context.CancelFunc
	done   chan struct{}
	err    error
}

// good reports whether d still sums up the start of msgs, with little enough after it.
func (d *draft) good(msgs []Message) bool {
	return len(msgs) >= d.n && len(msgs[d.n-1].Parts) > 0 && &msgs[d.n-1].Parts[0] == d.last && tokens(msgs[d.n:]) <= d.most
}

// tokens is about how many msgs take, at 4 bytes each.
func tokens(msgs []Message) int {
	n := 0
	for _, m := range msgs {
		for _, p := range m.Parts {
			n += len(p.Text)
			if p.ToolCall != nil {
				n += len(p.ToolCall.Name) + len(p.ToolCall.Args)
			}
			if p.ToolResult != nil {
				n += len(p.ToolResult.Output)
			}
		}
	}
	return n / 4
}

// snapshotOf is a copy of msgs that the loop does not write to when it forgets a result.
func snapshotOf(msgs []Message) []Message {
	out := make([]Message, len(msgs))
	for i, m := range msgs {
		out[i] = Message{Role: m.Role, Parts: append([]Part(nil), m.Parts...)}
		for j, p := range out[i].Parts {
			if p.ToolResult != nil {
				r := *p.ToolResult
				out[i].Parts[j].ToolResult = &r
			}
		}
	}
	return out
}

// start begins the summary of req's messages once used tokens are near the limit of o, unless there is
// a good one. One that failed is not tried again: the limit then takes its usual way.
func (e *Early) start(ctx context.Context, p Provider, req Request, o Options, used int64) {
	at := int64(compactPercent(o)) * int64(o.Window) / 100
	n := len(req.Messages)
	if e == nil || !o.Compact || at <= 0 || used*100 < earlyAt*at || n < 2 || len(req.Messages[n-1].Parts) == 0 || ctx.Err() != nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cur != nil {
		if e.cur.good(req.Messages) {
			return
		}
		e.cur.cancel()
	}
	ctx, cancel := context.WithTimeout(ctx, earlyWait)
	d := &draft{Draft: Draft{Through: e.Through}, n: n, last: &req.Messages[n-1].Parts[0], most: int(at) * earlyStale / 100, cancel: cancel, done: make(chan struct{})}
	e.cur = d
	req.Messages = snapshotOf(req.Messages)
	o.Retries = 1
	ended := func(string, usage.Usage, error) {}
	if e.Began != nil {
		ended = e.Began(cancel)
	}
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		defer cancel()
		var u usage.Usage
		d.Summary, u, d.err = summarize(ctx, p, req, o, earlyPrompt)
		ended(d.Summary, u, d.err)
		close(d.done)
	}()
}

// Take ends the wait at the limit: it gives msgs with their start replaced by the summary that was
// written ahead, which it waits for when it is still being written, and forgets it. false when there
// is none that is good, or ok refuses it: the caller then sums up as usual.
func (e *Early) Take(ctx context.Context, msgs []Message, ok func(Draft) bool) ([]Message, Draft, bool) {
	if e == nil {
		return nil, Draft{}, false
	}
	defer e.Drop()
	e.mu.Lock()
	d := e.cur
	e.mu.Unlock()
	if d == nil || !d.good(msgs) {
		return nil, Draft{}, false
	}
	select {
	case <-d.done:
	case <-ctx.Done():
		return nil, Draft{}, false
	}
	if d.err != nil || ok != nil && !ok(d.Draft) {
		return nil, Draft{}, false
	}
	out := compacted(msgs, d.Summary)
	// The new summary holds what an earlier one said: only the first message stays before it.
	if first, _, again := strings.Cut(msgs[0].Parts[0].Text, compactedNote); again {
		out = compacted([]Message{UserText(first)}, d.Summary)
	}
	return append(out, msgs[d.n:]...), d.Draft, true
}

// Drop stops and forgets the summary, for a conversation that is no longer the one it sums up.
func (e *Early) Drop() {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cur != nil {
		e.cur.cancel()
		e.cur = nil
	}
}

// Close is Drop that returns once nothing runs any more.
func (e *Early) Close() {
	if e != nil {
		e.Drop()
		e.wg.Wait()
	}
}
