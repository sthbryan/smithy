package daemon

import (
	"context"
	"errors"
	"unicode/utf8"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/work/proof"
)

// The summary of a long API conversation is written before its context is full (apiloop.Early). A
// CLI keeps its own context and sums it up inside its turn, where smithy cannot put a summary.

const earlyTitle = "Early summary"

// earlyOn reports whether the conversations of provider are summed up ahead. A provider without a key is a
// model on this machine, which answers one request after the other: the turn would wait all the same.
func earlyOn(provider string) bool {
	info, _ := apiloop.Lookup(provider)
	return config.Get("session.early_summary", "true") == "true" && info.Service != ""
}

// readyEarlyLocked gives l's runner the means to write a summary ahead in the turn that begins now.
func (sv *Server) readyEarlyLocked(l *live, r Runner) {
	a, ok := r.(*apiRunner)
	if !ok {
		return
	}
	if !earlyOn(a.chat.Name) {
		a.early.Drop()
		a.early = nil
		return
	}
	if a.early == nil {
		id := l.s.ID
		a.early = &apiloop.Early{Began: func(stop func()) func(string, usage.Usage, error) { return sv.earlyJob(id, stop) }}
	}
	a.early.Through = l.saidBefore()
}

// saidBefore is how many exchanges came before the message of the turn that begins: those in the inbox are in the
// history too, and nobody has read them.
func (l *live) saidBefore() int {
	skip := len(l.inbox)
	for i := len(l.history) - 1; i >= 0; i-- {
		if l.history[i].Role != "user" {
			continue
		}
		if skip == 0 {
			return i
		}
		skip--
	}
	return 0
}

// dropEarlyLocked forgets the summary written ahead for l, which goes on elsewhere.
func (l *live) dropEarlyLocked() {
	if a, ok := l.runner.(*apiRunner); ok {
		a.early.Drop()
	}
}

// useEarly puts the summary that was written ahead in place of what it sums up, and keeps every message
// after it as it is. false when there is none that says more than the summary that ends at through.
func (r *apiRunner) useEarly(ctx context.Context, through int) (compactionRecord, bool) {
	if r.cli != nil || !earlyOn(r.chat.Name) {
		return compactionRecord{}, false
	}
	msgs, d, ok := r.early.Take(ctx, r.msgs, func(d apiloop.Draft) bool {
		return d.Through > through && len(d.Summary) <= compactMaxSummary && utf8.ValidString(d.Summary)
	})
	if !ok {
		return compactionRecord{}, false
	}
	r.msgs, r.told = msgs, told{}
	return compactionRecord{State: "done", Summary: d.Summary, Through: d.Through}, true
}

// earlyJob shows a summary that is written ahead among session id's background jobs, and counts what it
// cost when it ends.
func (sv *Server) earlyJob(id string, stop func()) func(string, usage.Usage, error) {
	j := sv.addJob(api.Job{Session: id, Agent: true, Quiet: true, Cmd: earlyTitle}, stop)
	return func(sum string, u usage.Usage, err error) {
		if u.Input+u.Output+u.CacheRead+u.CacheWrite > 0 {
			u.Side = true
			(&emitter{sv: sv, id: id}).Usage(u)
		}
		_, _ = j.out.stream(false).Write([]byte(proof.Redact(sum)))
		if errors.Is(err, context.Canceled) {
			j.Stop()
		}
		j.close(j.settle(err))
	}
}
