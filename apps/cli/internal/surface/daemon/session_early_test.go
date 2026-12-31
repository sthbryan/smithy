package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// aheadProvider is a model whose conversation fills its context as the test says.
type aheadProvider struct {
	mu       sync.Mutex
	size     int64         // the prompt of the next answer
	gate     chan struct{} // a summary waits for it
	fail     bool
	turns    []string // what each request of a turn said
	sums     []string // and each request for a summary
	canceled int
}

func (p *aheadProvider) Stream(ctx context.Context, r apiloop.Request, onText func(string)) (apiloop.Reply, error) {
	b, _ := json.Marshal(r.Messages)
	p.mu.Lock()
	defer p.mu.Unlock()
	ahead := strings.Contains(string(b), "Write a summary of the work so far")
	if ahead || strings.HasPrefix(r.System, "You summarize") {
		p.sums = append(p.sums, string(b))
		n, gate := len(p.sums), p.gate
		p.mu.Unlock()
		select {
		case <-gate:
		case <-ctx.Done():
			time.Sleep(30 * time.Millisecond) // a request takes a moment to end
		}
		p.mu.Lock()
		if ctx.Err() != nil {
			p.canceled++
			return apiloop.Reply{}, ctx.Err()
		}
		if ahead && p.fail {
			return apiloop.Reply{}, errors.New("no")
		}
		cost := 0.25
		return apiloop.Reply{Parts: []apiloop.Part{{Text: fmt.Sprintf("SUM-%d", n)}}, Stop: apiloop.StopEnd, Usage: usage.Usage{Input: 500, Output: 10, CostUSD: &cost}}, nil
	}
	p.turns = append(p.turns, string(b))
	t := fmt.Sprintf("answer-%d", len(p.turns))
	onText(t)
	return apiloop.Reply{Parts: []apiloop.Part{{Text: t}}, Stop: apiloop.StopEnd, Usage: usage.Usage{Input: p.size}}, nil
}

func (p *aheadProvider) counts() (sums, canceled int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.sums), p.canceled
}

type noTools struct{}

func (noTools) Specs() []apiloop.ToolSpec                               { return nil }
func (noTools) Permit(context.Context, apiloop.ToolCall) (bool, string) { return true, "" }
func (noTools) Call(context.Context, apiloop.ToolCall) (string, error)  { return "", nil }

type aheadTest struct {
	t      *testing.T
	sv     *Server
	p      *aheadProvider
	id     string
	runner *apiRunner
}

// newAhead is a conversation of five answers with an API agent whose context holds 1000 tokens: it
// compacts at 950, so its summary starts at 760.
func newAhead(t *testing.T, session string) *aheadTest {
	t.Helper()
	t.Setenv("SMITHY_HOME", t.TempDir())
	cfg := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	if err := os.WriteFile(cfg, []byte(`{"context":{"limit":"1000"},"session":{`+session+`},"provider":{"acme":{"url":"https://acme.test/v1","protocol":"openai"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	sv, _ := compactionTestServer(t)
	a := &aheadTest{t: t, sv: sv, p: &aheadProvider{size: 100, gate: make(chan struct{})}}
	sv.Runners = func(agent, _, dir, sdir string) (Runner, error) {
		_, model, err := apiloop.ParseTarget(agent)
		a.runner = &apiRunner{chat: &agents.APIChat{Provider: a.p, Name: "acme", Model: model, Tools: noTools{}, Hard: noTools{}, Close: func() {}}, dir: dir, sdir: sdir}
		return a.runner, err
	}
	s, err := sv.StartSession("api:acme/m", t.TempDir(), "question-1", "local")
	if err != nil {
		t.Fatal(err)
	}
	a.id = s.ID
	t.Cleanup(func() { _ = sv.StopSession(a.id) })
	a.idle()
	for i := 2; i <= 5; i++ {
		a.ask(fmt.Sprintf("question-%d", i), 100)
	}
	return a
}

func (a *aheadTest) idle() {
	a.t.Helper()
	a.wait("the turn ended", func(l *live) bool {
		return l.s.Status == StatusDone && completedHistoryEnd(l.history) == len(l.history)
	})
}

func (a *aheadTest) wait(what string, ok func(*live) bool) {
	a.t.Helper()
	waitUntil(a.t, what, func() bool {
		a.sv.mu.Lock()
		defer a.sv.mu.Unlock()
		return ok(a.sv.sessions[a.id])
	})
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 1000 {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("never: " + what)
}

// ask says q in a turn that leaves the context with size tokens.
func (a *aheadTest) ask(q string, size int64) {
	a.t.Helper()
	a.p.mu.Lock()
	a.p.size = size
	a.p.mu.Unlock()
	if err := a.sv.SendSession(a.id, q, "local"); err != nil {
		a.t.Fatal(err)
	}
	a.idle()
}

func (a *aheadTest) summing(n int) {
	a.t.Helper()
	waitUntil(a.t, fmt.Sprintf("summary %d began", n), func() bool { got, _ := a.p.counts(); return got == n })
}

func (a *aheadTest) compacted() compactionRecord {
	a.t.Helper()
	var c compactionRecord
	a.wait("compacted", func(l *live) bool { c = l.compaction; return c.State == "done" })
	return c
}

func (a *aheadTest) lastTurn() string {
	a.p.mu.Lock()
	defer a.p.mu.Unlock()
	return a.p.turns[len(a.p.turns)-1]
}

// The one summary, written while the conversation goes on, is the one of the limit, and its cost counts.
func TestEarlySummaryServesTheLimit(t *testing.T) {
	a := newAhead(t, "")
	a.ask("question-6", 800)
	a.summing(1)
	a.ask("question-7", 850) // the turns do not wait for it
	jobs := a.sv.Jobs()
	if len(jobs) != 1 || jobs[0].State != api.JobRunning || !jobs[0].Quiet || jobs[0].Session != a.id {
		t.Fatalf("it does not show as background work: %+v", jobs)
	}
	a.ask("question-8", 960)
	a.wait("the limit waits for it", func(l *live) bool { return l.compaction.State == "running" })
	close(a.p.gate)
	if c := a.compacted(); c.Summary != "SUM-1" || c.Through != 10 {
		t.Fatalf("%+v", c)
	}
	a.ask("question-9", 100)
	if sums, _ := a.p.counts(); sums != 1 {
		t.Fatalf("%d summaries, want one", sums)
	}
	got := a.lastTurn()
	for _, want := range []string{"SUM-1", "question-7", "answer-7", "question-8", "answer-8", "question-9"} {
		if !strings.Contains(got, want) {
			t.Errorf("%s is lost: %s", want, got)
		}
	}
	if strings.Contains(got, "question-3") || strings.Contains(got, "answer-5") {
		t.Errorf("what was summed up is still there: %s", got)
	}
	a.wait("its cost counts", func(l *live) bool { return l.s.Usage != nil && l.s.Usage.CostUSD != nil && *l.s.Usage.CostUSD == 0.25 })
	if j := a.sv.Jobs()[0]; j.State != api.JobDone {
		t.Errorf("job: %+v", j)
	}
	evs, _ := a.sv.st.SessionEvents(a.id, 1<<62)
	aside := 0
	for _, e := range evs {
		if e.Kind == KindSessionUsage && strings.Contains(string(e.Data), `"side":true`) {
			aside++
		}
	}
	if aside != 1 {
		t.Errorf("%d usage events beside the conversation, want one", aside)
	}
	a.sv.mu.Lock()
	defer a.sv.mu.Unlock()
	if used := a.sv.sessions[a.id].context.Used; used != 100 {
		t.Errorf("the summary's prompt shows as the context in use: %d", used)
	}
}

// A message that waits in the inbox is in the history, but no summary has it.
func TestEarlySummaryLeavesWaitingMessages(t *testing.T) {
	l := &live{inbox: make(chan heard, 4), history: []Exchange{{"user", "one"}, {"user", "two"}, {"user", "three"}, {"agent", "first"}}}
	l.inbox <- heard{text: "three"}
	if n := l.saidBefore(); n != 1 {
		t.Fatalf("turn two begins after %d exchanges, want 1", n)
	}
}

func TestEarlySummaryOff(t *testing.T) {
	a := newAhead(t, `"early_summary":false`)
	close(a.p.gate)
	a.ask("question-6", 800)
	a.ask("question-7", 940)
	if sums, _ := a.p.counts(); sums != 0 || len(a.sv.Jobs()) != 0 {
		t.Fatalf("%d summaries before the limit", sums)
	}
	a.ask("question-8", 960)
	if c := a.compacted(); c.Summary != "SUM-1" || c.Through != 16-compactKeepExchanges {
		t.Fatalf("not today's way: %+v", c)
	}
	if !strings.Contains(a.p.sums[0], "User: question-1") {
		t.Fatalf("not today's request: %s", a.p.sums[0])
	}
}

func TestEarlySummaryThatFailedIsSilent(t *testing.T) {
	a := newAhead(t, "")
	a.p.fail = true
	close(a.p.gate)
	a.ask("question-6", 800)
	a.ask("question-7", 960)
	if c := a.compacted(); c.Summary != "SUM-2" || c.Through != 14-compactKeepExchanges {
		t.Fatalf("%+v", c)
	}
	evs, _ := a.sv.st.SessionEvents(a.id, 1<<62)
	for _, e := range evs {
		if e.Kind == KindSessionNotice || strings.Contains(string(e.Data), `"failed"`) {
			t.Errorf("the person is told: %s %s", e.Kind, e.Data)
		}
	}
}

// What makes the conversation another one ends the summary that is being written.
func TestEarlySummaryIsDropped(t *testing.T) {
	for name, do := range map[string]func(*aheadTest) error{
		"fork":    func(a *aheadTest) error { _, err := a.sv.ForkSession(a.id, 0); return err },
		"model":   func(a *aheadTest) error { _, err := a.sv.SetSessionAgent(a.id, "api:acme/other", "", ""); return err },
		"stop":    func(a *aheadTest) error { return a.sv.StopSession(a.id) },
		"archive": func(a *aheadTest) error { _, err := a.sv.SetSessionArchived(a.id, true); return err },
		"cut": func(a *aheadTest) error {
			a.sv.mu.Lock()
			_ = a.sv.writeCompactionLocked(a.id, compactionRecord{State: "done", Summary: "before", Through: 2})
			a.sv.mu.Unlock()
			_, err := a.sv.CutSession(context.Background(), a.id)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := newAhead(t, "")
			a.ask("question-6", 800)
			a.summing(1)
			if err := do(a); err != nil {
				t.Fatal(err)
			}
			waitUntil(t, "it ended", func() bool { _, n := a.p.counts(); return n == 1 })
			waitUntil(t, "its job ended", func() bool { return a.sv.Jobs()[0].State == api.JobStopped })
			close(a.p.gate)
			a.ask("question-7", 100)
			if got := a.lastTurn(); strings.Contains(got, "SUM-1") || !strings.Contains(got, "question-6") {
				t.Errorf("then: %s", got)
			}
		})
	}
}

func TestNoEarlySummaryOutlivesTheDaemon(t *testing.T) {
	before := runtime.NumGoroutine()
	ctx, stop := context.WithCancel(context.Background())
	a := newAhead(t, "")
	a.ask("question-6", 100)
	a.sv.mu.Lock()
	l := a.sv.sessions[a.id]
	a.sv.mu.Unlock()
	_ = a.sv.StopSession(a.id) // the next message starts a loop that ends with the daemon
	a.sv.Ctx = ctx
	a.ask("question-7", 800)
	a.summing(1)
	stop()
	<-l.done
	if _, n := a.p.counts(); n != 1 {
		t.Fatal("the loop ended before its summary")
	}
	waitUntil(t, "its goroutines ended", func() bool { return runtime.NumGoroutine() <= before+2 }) // the store's own
}
