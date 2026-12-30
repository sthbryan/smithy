package daemon

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// heardBy records what each runner of sv is asked, and on which agent, model and folder.
type heardBy struct {
	mu  sync.Mutex
	got []struct {
		agent, model, dir, msg string
		hist                   []Exchange
	}
}

func (h *heardBy) on(sv *Server, fail string) {
	sv.Runners = func(agent, model, dir, _ string) (Runner, error) {
		if fail != "" && agent == fail {
			return nil, errors.New("no key for " + agent)
		}
		return &fakeRunner{fn: func(_ context.Context, msg string, hist []Exchange, _ Emit) (string, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.got = append(h.got, struct {
				agent, model, dir, msg string
				hist                   []Exchange
			}{agent, model, dir, msg, slices.Clone(hist)})
			if agent == "opencode" {
				return "", errors.New("usage limit")
			}
			return "ok " + msg, nil
		}}, nil
	}
}

// An agent that ran out gives way to another one in the same conversation, which knows what was said.
func TestAnotherAgentGoesOnWithTheConversation(t *testing.T) {
	sv, url, _ := sessionTest(t, nil)
	h := &heardBy{}
	h.on(sv, "api:nokey/m")
	s, err := sv.StartSessionWith("opencode", "opencode/big-pickle", t.TempDir(), "fix the login", "me")
	if err != nil {
		t.Fatal(err)
	}
	waitStatus(t, sv, s.ID, StatusFailed)
	put := func(body string) int {
		res := do(t, "PUT", url+"/v1/sessions/"+s.ID+"/model", body, auth)
		res.Body.Close()
		return res.StatusCode
	}
	for _, bad := range []string{`{"agent":"no such agent"}`, `{"agent":"api:nokey/m"}`} {
		if code := put(bad); code != 400 {
			t.Errorf("%s: %d", bad, code)
		}
	}
	if code := put(`{"agent":"claude","model":"opus","effort":"low"}`); code != 200 {
		t.Fatalf("switch: %d", code)
	}
	if err := sv.SendSession(s.ID, "go on", "me"); err != nil {
		t.Fatal(err)
	}
	now := waitStatus(t, sv, s.ID, StatusDone)
	if now.Agent != "claude" || now.Model != "opus" || now.Effort != "low" {
		t.Errorf("%+v", now)
	}
	last := h.got[len(h.got)-1]
	if last.agent != "claude" || last.model != "opus" || len(last.hist) != 1 || last.hist[0].Text != "fix the login" {
		t.Errorf("the new agent heard %+v", last)
	}
	// An agent with no effort of its own drops the one that was set; one by key has its model in its name.
	if code := put(`{"agent":"api:openrouter/openai/gpt-5","model":"x","effort":"low"}`); code != 200 {
		t.Fatalf("to a key: %d", code)
	}
	again, err := New(sv.st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if k := again.sessions[s.ID].s; k.Agent != "api:openrouter/openai/gpt-5" || k.Model != "" || k.Effort != "" {
		t.Errorf("after a restart: %+v", k)
	}
}

// A conversation longer than the new agent's prompt is summarized for it first.
func TestALongConversationIsSummarizedForTheNextAgent(t *testing.T) {
	sv, _, _ := sessionTest(t, nil)
	(&heardBy{}).on(sv, "")
	s, err := sv.StartSession("codex", t.TempDir(), "hi", "me")
	if err != nil {
		t.Fatal(err)
	}
	waitStatus(t, sv, s.ID, StatusDone)
	sv.mu.Lock()
	l := sv.sessions[s.ID]
	for range compactKeepExchanges {
		l.history = append(l.history, Exchange{"user", strings.Repeat("x", transcriptCap("claude", "")/4)}, Exchange{"agent", "ok"})
	}
	sv.mu.Unlock()
	if _, err := sv.SetSessionAgent(s.ID, "claude", "", ""); err != nil {
		t.Fatal(err)
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if l.compaction.State == "" {
		t.Error("nothing summarizes it")
	}
}

func TestABotChangesProject(t *testing.T) {
	sv, url, _ := sessionTest(t, nil)
	h := &heardBy{}
	h.on(sv, "")
	one, two := t.TempDir(), t.TempDir()
	two, _ = cleanDir(two)
	s, err := sv.newSessionIn(seat{bot: "smithy", channel: webChannel}, "", "claude", "", "", one, "hola", "me", "be brief")
	if err != nil {
		t.Fatal(err)
	}
	waitStatus(t, sv, s.ID, StatusDone)
	put := func(id, body string) int {
		res := do(t, "PUT", url+"/v1/sessions/"+id+"/dir", body, auth)
		res.Body.Close()
		return res.StatusCode
	}
	if code := put(s.ID, `{"dir":"/no/such/folder"}`); code != 400 {
		t.Errorf("a folder that is not there: %d", code)
	}
	if code := put(s.ID, `{"dir":"`+two+`"}`); code != 200 {
		t.Fatalf("move: %d", code)
	}
	if err := sv.SendSession(s.ID, "go on", "me"); err != nil {
		t.Fatal(err)
	}
	if now := waitStatus(t, sv, s.ID, StatusDone); now.Dir != two {
		t.Errorf("%+v", now)
	}
	if last := h.got[len(h.got)-1]; last.dir != two || len(last.hist) != 2 {
		t.Errorf("the next turn ran with %+v", last)
	}
	again, err := New(sv.st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d := again.sessions[s.ID].s.Dir; d != two {
		t.Errorf("after a restart it works in %s", d)
	}

	code, err2 := sv.StartSession("claude", one, "", "me")
	if err2 != nil {
		t.Fatal(err2)
	}
	chat, err := sv.newSessionIn(seat{bot: "smithy", channel: "discord/1"}, "", "claude", "", "", one, "", "me", "be brief")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{code.ID, chat.ID} {
		if got := put(id, `{"dir":"`+two+`"}`); got != 400 {
			t.Errorf("%s changed project: %d", id, got)
		}
	}
}

// A bot that is asked for work elsewhere takes the conversation there itself, after its answer.
func TestABotTakesItsConversationToAProject(t *testing.T) {
	sv, _, _ := sessionTest(t, nil)
	one, two := t.TempDir(), t.TempDir()
	if _, err := AddProject(two, false); err != nil {
		t.Fatal(err)
	}
	two, _ = cleanDir(two)
	name := two[strings.LastIndexAny(two, `/\`)+1:]
	var said []string
	sv.Runners = func(string, string, string, string) (Runner, error) {
		n := &naming{}
		n.fn = func(ctx context.Context, msg string, _ []Exchange, _ Emit) (string, error) {
			for _, q := range []string{"", "nothing like it", name} {
				out, err := sv.NameProject(ctx, n.key, api.ProjectReq{Name: q})
				if err != nil {
					out = err.Error()
				}
				said = append(said, out)
			}
			return "ok", nil
		}
		return n, nil
	}
	s, err := sv.newSessionIn(seat{bot: "smithy", channel: webChannel}, "", "claude", "", "", one, "work there", "me", "be brief")
	if err != nil {
		t.Fatal(err)
	}
	waitStatus(t, sv, s.ID, StatusDone)
	eventually(t, "the move", func() bool { return sv.Sessions()[0].Dir == two })
	if !strings.Contains(said[0], two) || !strings.Contains(said[1], "Nothing changed") || !strings.Contains(said[2], "After this answer") {
		t.Errorf("%q", said)
	}
}
