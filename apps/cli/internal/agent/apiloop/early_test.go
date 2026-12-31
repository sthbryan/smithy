package apiloop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

// longProvider answers the turn's requests with the given context sizes, a tool call each until the
// last, and a summary when its gate opens.
type longProvider struct {
	sizes []int64
	size  int // bytes each tool call carries
	gate  chan struct{}
	fail  error

	mu       sync.Mutex
	turns    []Request
	sums     []Request
	canceled int
}

func isSummary(r Request) bool {
	last := r.Messages[len(r.Messages)-1].Parts
	return strings.HasPrefix(last[len(last)-1].Text, compactPrompt)
}

func (p *longProvider) Stream(ctx context.Context, r Request, _ func(string)) (Reply, error) {
	if isSummary(r) {
		p.mu.Lock()
		p.sums = append(p.sums, r)
		n := len(p.sums)
		p.mu.Unlock()
		select {
		case <-p.gate:
		case <-ctx.Done():
			p.mu.Lock()
			p.canceled++
			p.mu.Unlock()
			return Reply{}, ctx.Err()
		}
		_, _ = json.Marshal(r) // reads all of it, so -race sees who else writes to it
		if p.fail != nil {
			return Reply{}, p.fail
		}
		return Reply{Parts: []Part{{Text: fmt.Sprintf("SUMMARY-%d", n)}}, Stop: StopEnd, Usage: usage.Usage{Input: 9}}, nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.turns = append(p.turns, r)
	i := len(p.turns) - 1
	if i >= len(p.sizes) {
		return Reply{}, errors.New("no more steps")
	}
	rep := Reply{Stop: StopEnd, Parts: []Part{{Text: "done"}}, Usage: usage.Usage{Input: p.sizes[i]}}
	if i < len(p.sizes)-1 {
		c := echoCall(fmt.Sprint(i), fmt.Sprintf("step-%d %s", i, strings.Repeat("x", p.size)))
		rep.Stop, rep.Parts = StopTool, []Part{{ToolCall: &c}}
	}
	return rep, nil
}

func (p *longProvider) counts() (turns, sums, canceled int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.turns), len(p.sums), p.canceled
}

func open() chan struct{} { c := make(chan struct{}); close(c); return c }

func runLong(t *testing.T, p Provider, e *Early, msgs ...Message) Result {
	t.Helper()
	if len(msgs) == 0 {
		msgs = []Message{UserText("task")}
	}
	res, err := Run(context.Background(), p, Request{Messages: msgs}, echoTools{}, &rec{}, Options{Sleep: noSleep, Compact: true, Window: 1000, CompactPercent: 95, Early: e})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func said(msgs []Message) string { b, _ := json.Marshal(msgs); return string(b) }

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 500 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("never: " + what)
}

// 760 of 1000 tokens is 80% of the way to compaction at 95%: the summary starts there, the turn goes on, and
// at 960 it is used, with the steps after it whole and no second summary.
func TestEarlySummaryIsUsedAtTheLimit(t *testing.T) {
	t.Parallel()
	p := &longProvider{sizes: []int64{700, 760, 800, 960, 100, 100}, gate: make(chan struct{})}
	e := &Early{}
	defer e.Close()
	go func() {
		for {
			if n, _, _ := p.counts(); n >= 4 { // three steps went on while it was written
				close(p.gate)
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()
	runLong(t, p, e)
	turns, sums, _ := p.counts()
	if turns != 6 || sums != 1 {
		t.Fatalf("turns %d, summaries %d: want 6 and 1", turns, sums)
	}
	if got := said(p.sums[0].Messages); !strings.Contains(got, "step-1") || strings.Contains(got, "step-2") {
		t.Fatalf("it sums up %s", got)
	}
	after := p.turns[4].Messages
	got := said(after)
	for _, want := range []string{"task", "SUMMARY-1", "step-2", "step-3"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is lost: %s", want, got)
		}
	}
	if strings.Contains(got, "step-0") || strings.Contains(got, "step-1") {
		t.Errorf("what was summed up is still there: %s", got)
	}
	for i, m := range after {
		if want := []string{RoleUser, RoleAssistant}[i%2]; m.Role != want {
			t.Errorf("message %d is of the %s, want %s", i, m.Role, want)
		}
	}
}

func TestNoEarlySummaryWithoutIt(t *testing.T) {
	t.Parallel()
	p := &longProvider{sizes: []int64{700, 800, 800, 960, 100}, gate: open()}
	runLong(t, p, nil)
	if got := said(p.turns[4].Messages); len(p.sums) != 1 || !strings.Contains(said(p.sums[0].Messages), "step-3") || strings.Contains(got, "step-3") {
		t.Fatalf("%d summaries, then %s", len(p.sums), got)
	}
}

func TestEarlySummaryThatFailsLeavesTheUsualWay(t *testing.T) {
	t.Parallel()
	p := &longProvider{sizes: []int64{800, 800, 960, 100}, gate: open(), fail: errors.New("no")}
	e := &Early{Began: func(func()) func(string, usage.Usage, error) {
		return func(string, usage.Usage, error) { p.mu.Lock(); p.fail = nil; p.mu.Unlock() }
	}}
	defer e.Close()
	runLong(t, p, e)
	if got := said(p.turns[3].Messages); len(p.sums) != 2 || !strings.Contains(got, "SUMMARY-2") {
		t.Fatalf("%d summaries, then %s", len(p.sums), got)
	}
}

// Half of the 950 tokens at which it compacts may follow the summary: 475, some 1900 bytes.
func TestEarlySummaryGoesStale(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ size, sums int }{{300, 1}, {1200, 2}} {
		p := &longProvider{sizes: []int64{800, 800, 800}, size: tc.size, gate: open()}
		e := &Early{}
		runLong(t, p, e)
		e.Close()
		if _, sums, _ := p.counts(); sums != tc.sums {
			t.Errorf("steps of %d bytes: %d summaries, want %d", tc.size, sums, tc.sums)
		}
	}
}

// The summary of a turn is there for the next one, and not for a conversation that reads otherwise.
func TestEarlySummaryLastsOverTurns(t *testing.T) {
	t.Parallel()
	for _, same := range []bool{true, false} {
		p := &longProvider{sizes: []int64{100, 800}, gate: open()}
		e := &Early{Through: 7}
		res := runLong(t, p, e)
		msgs := slices.Clone(res.Messages)
		if !same {
			msgs = snapshotOf(msgs)
		}
		msgs = append(msgs, UserText("later"))
		out, d, ok := e.Take(context.Background(), msgs, nil)
		e.Close()
		if ok != same {
			t.Fatalf("same %v: taken %v", same, ok)
		}
		if ok && (d.Through != 7 || d.Summary != "SUMMARY-1" || len(out) != 2 || out[1].Parts[0].Text != "later") {
			t.Fatalf("%+v %+v", d, out)
		}
	}
}

// A second summary takes the place of the first, else a long conversation carries all of them.
func TestEarlySummaryReplacesTheOneBefore(t *testing.T) {
	t.Parallel()
	p := &longProvider{sizes: []int64{800, 960, 800, 960, 100}, gate: open()}
	e := &Early{}
	defer e.Close()
	runLong(t, p, e)
	if got := said(p.turns[4].Messages); !strings.Contains(got, "task") || !strings.Contains(got, "SUMMARY-2") || strings.Contains(got, "SUMMARY-1") {
		t.Fatalf("%s", got)
	}
}

func TestDroppedOrClosedEarlySummaryEnds(t *testing.T) {
	before := runtime.NumGoroutine()
	for _, end := range []func(*Early){(*Early).Drop, (*Early).Close} {
		p := &longProvider{sizes: []int64{100, 800}, gate: make(chan struct{})}
		e := &Early{}
		res := runLong(t, p, e)
		waitFor(t, "it began", func() bool { _, n, _ := p.counts(); return n == 1 })
		end(e)
		if _, _, ok := e.Take(context.Background(), res.Messages, nil); ok {
			t.Fatal("a dropped summary was used")
		}
		waitFor(t, "it ended", func() bool { _, _, n := p.counts(); return n == 1 })
	}
	waitFor(t, "its goroutines ended", func() bool { return runtime.NumGoroutine() <= before })
}

func TestEarlySummaryWhileResultsAreForgotten(t *testing.T) {
	t.Parallel()
	gate := make(chan struct{})
	p := &longProvider{sizes: []int64{100, 800}, gate: gate}
	e := &Early{}
	defer e.Close()
	res := runLong(t, p, e)
	waitFor(t, "it began", func() bool { _, n, _ := p.counts(); return n == 1 })
	close(gate)
	if _, _, err := forget(res.Messages, 1, 1); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(said(p.sums[0].Messages), ForgottenNote) {
		t.Fatal("the summary reads what the loop writes")
	}
}
