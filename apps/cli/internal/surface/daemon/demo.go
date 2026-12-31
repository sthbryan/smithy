package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
)

// DemoReady is the demo's agent list: CLIs on its PATH only, so the host's own agents in
// ~/.local/bin, /opt/homebrew/bin or /usr/local/bin never show.
func DemoReady() []agents.Ready {
	d := agents.DefaultReadyDeps()
	d.PathOnly = true
	return agents.DetectReady(d)
}

// DemoRunner is the scripted agent of `smithy daemon --demo`: every turn reads a file, runs the
// tests, asks one decision and answers, with no CLI, key or network. The recorded demo uses it.
// "Ask <bot>[, <bot>]: <text>" asks other bots with the real tool, and a question gets an answer. In a group each bot
// says a few words: "check" has one ask another and go on with the answer, "commit" makes one work and ask, "argue" has
// two of them go on until the limit.
func DemoRunner(sv *Server) RunnerFor {
	return func(_, _, dir, sessionDir string) (Runner, error) {
		return demoRunner{dir: dir, id: filepath.Base(sessionDir), sv: sv}, nil
	}
}

type demoRunner struct {
	dir, id string
	sv      *Server
}

var demoAsk = regexp.MustCompile(`^(?i:ask) ([a-z0-9_-]+(?:, [a-z0-9_-]+)*): (?s:(.+))$`)

// talk is the turn of a bot that asks others, gets their answer or is asked; ok false when msg is for none.
func (r demoRunner) talk(ctx context.Context, msg string, e Emit, pause func() error) (said string, ok bool) {
	switch m := demoAsk.FindStringSubmatch(msg); {
	case strings.Contains(msg, "\n<question from="):
		_ = pause()
		_ = pause()
		return "Yes, it can go out. The tests cover both cases, and the two errors it had are gone.", true
	case strings.Contains(msg, "\n<answer from="):
		_ = pause()
		return "They agree: it can go out today.", true
	case m != nil:
		for i, name := range strings.Split(m[1], ", ") {
			q := api.BotReq{Action: "ask", Name: name, Text: m[2]}
			raw, _ := json.Marshal(q)
			t := ToolEvent{ID: fmt.Sprint("a", i), Name: "mcp__smithy__bot", Args: raw, Took: "0.1s"}
			toolStart(e, t)
			_ = pause()
			out, err := r.sv.Bot(ctx, r.sv.BusKey(r.id), q)
			if t.Output = out; err != nil {
				t.Output, t.IsError = err.Error(), true
			}
			e.Tool(t)
		}
		return "I asked them. I will tell you what they say.", true
	}
	return "", false
}

var (
	demoGroup = regexp.MustCompile(`^You are (\S+) in the group "[^\n]*?", with the person(?: and ([^.\n]+))?\.`)
	demoSaid  = regexp.MustCompile(`(?s)<said by="the person">\n(.*?)\n</said>`)
)

// inGroup is the turn of a bot in a group; ok false when it is to do the usual work, on ask.
func (r demoRunner) inGroup(msg string, pause func() error) (said, ask string, ok bool) {
	m := demoGroup.FindStringSubmatch(msg)
	if m == nil {
		return "", msg, false
	}
	if all := demoSaid.FindAllStringSubmatch(msg, -1); len(all) > 0 {
		ask = all[len(all)-1][1]
	}
	other, _, _ := strings.Cut(strings.ReplaceAll(m[2], " and ", ", "), ", ")
	back := strings.Contains(msg, "They answered what you asked.")
	asked := back || strings.Contains(msg, " asks you this. ")
	for range 1 + len(m[1])%5 { // so they do not end at once
		_ = pause()
	}
	switch {
	case strings.Contains(ask, "argue") || asked && strings.Contains(msg, "I see it the other way"):
		return "@" + other + " I see it the other way: ship the small part first and keep the rest for next week.", ask, true
	case strings.Contains(ask, "commit") && !asked:
		return "", ask, false
	case back:
		return "The tests pass, so the change can go in.", ask, true
	case asked:
		return "Checked it. The two failing tests are fixed and nothing else changed.", ask, true
	case strings.Contains(ask, "check") && other != "":
		return "The change is small: one new route and its test.\n\n- No new dependency\n- The port comes from the settings\n\n@" + other + " can you check the tests?", ask, true
	}
	return "From my side it can go out today. The change is small and it is easy to take back.", ask, true
}

func (demoRunner) Close() {}

// Side gives /btw a canned answer, so the demo shows side questions with no CLI.
func (demoRunner) Side(ctx context.Context, _ string, _ Emit) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(400 * time.Millisecond):
	}
	return "It is adding a health check: " + demoFile + " answers the load balancer's probe with 200 ok, then the tests run. Nothing else in the repo changes.", nil
}

// demoFile is what the scripted Write fills in, so the session's Changes show a real diff: it is
// created, or replaced only while it holds just demoStub (tools/demo/run.sh commits that stub so git
// diff HEAD shows the change). Any other content is left alone.
const demoFile, demoStub = "health.go", "package main\n"

const demoHealth = `package main

import "net/http"

// health answers the load balancer's probe.
func health(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("ok"))
}
`

// demoRefined is what the refine skill ends with, so the harness's copy and new-session buttons show.
const demoRefined = "You want dark mode that follows the system setting.\n\n```refined\n# Goal\nAdd a dark theme that follows the OS setting.\n\n# Context\nThemes live in apps/web/src/theme.\n\n# Constraints\nNo new dependencies.\n\n# Acceptance criteria\n- prefers-color-scheme: dark switches the theme\n\n# Output format\nA PR with screenshots.\n```\n\nCopy it, or start a new chat with it."

func (r demoRunner) Turn(ctx context.Context, msg string, _ []Exchange, e Emit) (string, error) {
	pause := func() error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(400 * time.Millisecond):
			return nil
		}
	}
	said, msg, ok := r.inGroup(msg, pause)
	if ok {
		return said, ctx.Err()
	}
	if strings.Contains(strings.ToLower(msg), "refine") {
		return demoRefined, pause()
	}
	if said, ok := r.talk(ctx, msg, e, pause); ok {
		return said, ctx.Err()
	}
	args := func(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
	e.Text("Looking at the server first.")
	read := ToolEvent{ID: "t1", Name: "Read", Args: args(map[string]string{"path": "main.go"}), Output: "1 line", Took: "0.1s"}
	toolStart(e, read)
	if err := pause(); err != nil {
		return "", err
	}
	e.Tool(read)
	edit := ToolEvent{ID: "t2", Name: "Write", Args: args(map[string]string{"path": demoFile}), Output: "+8", Took: "0.2s"}
	toolStart(e, edit)
	if err := pause(); err != nil {
		return "", err
	}
	path := filepath.Join(r.dir, demoFile)
	if b, err := os.ReadFile(path); err == nil && string(b) != demoStub {
		edit.Output = demoFile + " exists, left as is"
	} else if err := os.WriteFile(path, []byte(demoHealth), 0o644); err != nil {
		edit.Output, edit.IsError = err.Error(), true
	}
	e.Tool(edit)
	test := ToolEvent{ID: "t3", Name: "Bash", Args: args(map[string]string{"command": "go test ./..."}), Output: "ok  ./cmd/server  0.4s", Took: "1.2s"}
	toolStart(e, test)
	if err := pause(); err != nil {
		return "", err
	}
	e.Tool(test)
	e.Usage(usage.Usage{Input: 1800, Output: 240})
	a, err := e.Ask(ctx, "Tests pass. Commit the change?", []string{"commit", "not yet"})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Done: %q is handled, tests pass, you answered %q.", msg, a), nil
}

// DemoLinker links every demo session to one PR, one Linear issue and one GitHub issue, with
// the PR's checks going green a minute after the daemon starts: live links with no network.
func DemoLinker() *Linker {
	start := time.Now()
	const pr = "https://github.com/acme/app/pull/42"
	return &Linker{
		Repo:   func(string) string { return "acme/app" },
		Branch: func(string) string { return "feat/tk-112-health" },
		BranchPR: func(string, string) (string, error) {
			return pr, nil
		},
		PR: func(string) (ghx.PRLink, error) {
			checks := "pending"
			if time.Since(start) > time.Minute {
				checks = "green"
			}
			return ghx.PRLink{URL: pr, Number: 42, Title: "Add a health check endpoint", Body: "Closes #12", State: "OPEN",
				Mergeable: "MERGEABLE", Review: "REVIEW_REQUIRED", Checks: checks, Additions: 48, Deletions: 3, Head: "feat/tk-112-health"}, nil
		},
		Linear: func(id string) (linear.Issue, error) {
			if id != "TK-112" {
				return linear.Issue{}, linear.ErrNotFound
			}
			return linear.Issue{ID: id, Title: "Health check for the load balancer", URL: "https://linear.app/acme/issue/TK-112",
				Status: "In Progress", StateType: "started", Assignee: "Ana", Milestone: "v0.26"}, nil
		},
		GHIssue: func(_ string, n int) (ghx.IssueLink, error) {
			if n != 12 {
				return ghx.IssueLink{}, ghx.ErrNotFound
			}
			return ghx.IssueLink{Number: 12, Title: "Load balancer marks the app down", URL: "https://github.com/acme/app/issues/12", State: "OPEN", Assignee: "ana"}, nil
		},
		Base: 20 * time.Second,
		Max:  time.Minute,
	}
}
