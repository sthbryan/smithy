package daemon

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/catalog"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

// errLostSession is a harness session that could not be continued; nothing ran.
var errLostSession = errors.New("the harness session is gone")

// harnessSession is the harness's own session behind a smithy session, kept in the session's
// folder so that the next turn, also after a restart, sends only what that session has not seen.
type harnessSession struct {
	ID      string  `json:"id"`
	Runs    string  `json:"runs"`             // what the session runs on (sessionRuns); another agent, model or folder starts a new one
	Seen    int     `json:"seen"`             // the exchanges of the conversation it had before Sent
	Summary string  `json:"summary"`          // the compaction summary it started from, hashed
	Sent    string  `json:"sent"`             // the last message sent to it
	Reply   string  `json:"reply,omitempty"`  // and what it answered
	Cost    float64 `json:"cost,omitempty"`   // the total cost it reported, when it reports totals
	Gen     int64   `json:"gen_ms,omitempty"` // and the time of the model, the same way
	Told    told    `json:"told,omitzero"`    // of the person
}

// keyOf hashes parts, told apart by their lengths.
func keyOf(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%d:%s", len(p), p)
	}
	return hex.EncodeToString(h.Sum(nil)[:12])
}

func summaryOf(history []Exchange) string {
	var parts []string
	for _, x := range history {
		if x.Role == "summary" {
			parts = append(parts, x.Text)
		}
	}
	return keyOf(parts...)
}

func (r *cliRunner) harness() (cli, protocol string) {
	if a, ok := strings.CutPrefix(r.agent, "acp:"); ok {
		return a, "acp"
	}
	return r.agent, os.Getenv("AGENT_PROTOCOL")
}

// keepsSession reports whether the runner's turns continue one harness session. A side question
// has none of its own, and an agent smithy was not told by name may be another one next time.
func (r *cliRunner) keepsSession() bool {
	cli, protocol := r.harness()
	return cli != "" && !r.side && !r.noTools && !r.readonly && agents.CanResume(cli, protocol)
}

func (r *cliRunner) system() string {
	return SystemPrompt(r.agent, !r.noTools && kitCodeMode(r.dir))
}

func (r *cliRunner) sessionRuns() string {
	return keyOf(r.agent, r.model, r.provider, r.dir, r.system(), r.instr)
}

func (r *cliRunner) sessionPath() string { return filepath.Join(r.sdir, "harness.json") }

func (r *cliRunner) forgetSession() { _ = os.Remove(r.sessionPath()) }

// resumable is the harness session the next turn can continue, and what was said in the
// conversation since its last turn. A conversation that was compacted starts a new one.
func (r *cliRunner) resumable(history []Exchange) (s harnessSession, unseen []Exchange, ok bool) {
	if !r.keepsSession() {
		return s, nil, false
	}
	b, err := os.ReadFile(r.sessionPath())
	if err != nil || json.Unmarshal(b, &s) != nil || s.ID == "" ||
		s.Runs != r.sessionRuns() || s.Seen > len(history) || s.Summary != summaryOf(history) {
		return s, nil, false
	}
	sent, replied := false, s.Reply == ""
	for _, x := range history[s.Seen:] {
		switch {
		case !sent && x.Role == "user" && strings.Contains(s.Sent, x.Text):
			sent = true
		case !replied && x.Role == "agent" && x.Text == s.Reply:
			replied = true
		default:
			unseen = append(unseen, x)
		}
	}
	return s, unseen, true
}

// keepSession records the harness session a turn ran in. A turn that never reached the harness
// (no id) leaves the record as it was, so the next one says that message too.
func (r *cliRunner) keepSession(id, msg, reply string, seen int, summary string, total sessionTotal) {
	if id == "" || !r.keepsSession() {
		return
	}
	b, _ := json.Marshal(harnessSession{ID: id, Runs: r.sessionRuns(), Seen: seen, Summary: summary, Sent: msg, Reply: strings.TrimSpace(reply), Cost: total.cost, Gen: total.gen, Told: r.told})
	_ = os.WriteFile(r.sessionPath(), append(b, '\n'), 0o600)
}

// sessionTotal is what a harness session has cost so far, and how long its model took.
type sessionTotal struct {
	cost float64
	gen  int64
}

// turnAlone makes u the cost and the model's time of this turn alone when the harness reports its
// session's totals, and returns those totals for the next turn.
func (r *cliRunner) turnAlone(prev *harnessSession, u *usage.Usage) sessionTotal {
	var last sessionTotal
	if prev != nil {
		last = sessionTotal{prev.Cost, prev.Gen}
	}
	if u == nil {
		return last
	}
	cli, protocol := r.harness()
	a, _ := catalog.Lookup(cli)
	if protocol != "acp" && !a.SessionSum {
		return sessionTotal{}
	}
	total := last
	if a.SessionSum && protocol != "acp" && u.GenMS > 0 {
		total.gen = u.GenMS
		switch {
		case prev != nil && prev.Gen == 0: // kept by a smithy that did not note it: this turn's part is not known
			u.GenMS = 0
		case total.gen >= last.gen:
			u.GenMS -= last.gen
		}
	}
	if u.CostUSD != nil {
		total.cost = *u.CostUSD
		if total.cost >= last.cost {
			c := total.cost - last.cost
			u.CostUSD = &c
		}
	}
	return total
}

// unseenPrompt is the prompt of a turn in a continued session: the message, after what was said
// in the conversation without the agent.
func unseenPrompt(unseen []Exchange, msg string, limit int) string {
	if len(unseen) == 0 {
		return msg
	}
	var b strings.Builder
	for _, x := range unseen {
		who := "User"
		if x.Role == "agent" {
			who = "Smithy, in your name"
		}
		fmt.Fprintf(&b, "%s: %s\n\n", who, x.Text)
	}
	said := b.String()
	if len(said) > limit {
		said = "…" + strings.ToValidUTF8(said[len(said)-limit:], "")
	}
	return "Said in this conversation since your last answer:\n\n" + said + "---\nThe user's new message:\n\n" + msg
}
