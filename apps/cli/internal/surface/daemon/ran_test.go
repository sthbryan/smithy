package daemon

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func TestTheChatShowsTheCallsOfAProgram(t *testing.T) {
	sv, url, _ := setupTest(t)
	_, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`","message":"hi"}`)
	id, _ := m["id"].(string)
	waitStatus(t, sv, id, StatusDone)
	key := sv.BusKey(id)
	ctx := context.Background()
	if _, err := sv.showRan(ctx, "wrong", api.NewRan("r/1", "search", nil, "", false)); err != errBusKey {
		t.Errorf("a wrong key: %v", err)
	}
	if _, err := sv.showRan(ctx, key, api.NewRan("r/1", "Bash", nil, "", false)); err == nil {
		t.Error("a call that no program can make is shown")
	}
	long := json.RawMessage(`{"query":"` + strings.Repeat(`<\"`, 9<<10) + `"}`)
	c := &api.BusClient{C: &Client{Base: url, Token: testToken}, Key: key}
	for _, q := range []api.Ran{
		api.NewRan("r/1", "memory_search", long, strings.Repeat("<\n", 60<<10), false),
		api.NewRan("r/2", "apps_run", json.RawMessage(`{"tool":"GMAIL_READ"}`), "no", true),
	} {
		if err := c.Ran(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	evs, err := sv.st.Since(0)
	if err != nil {
		t.Fatal(err)
	}
	var got []ToolEvent
	for _, e := range evs {
		if e.Kind == KindSessionTool && e.Session == id {
			var x ToolEvent
			if err := json.Unmarshal(e.Data, &x); err != nil {
				t.Fatal(err)
			}
			got = append(got, x)
		}
	}
	if len(got) != 2 || got[0].Name != "mcp__smithy__memory_search" || got[0].IsError || got[1].Name != "mcp__composio__apps_run" || !got[1].IsError || got[1].Output != "no" || !strings.Contains(string(got[1].Args), "GMAIL_READ") {
		t.Fatalf("rows: %+v", got)
	}
	_, l, _ := reply[api.ToolList](t, "GET", url+"/v1/tools", "")
	if u := tool(t, server(t, l, "smithy"), "memory_search").Use; u.Total != 1 {
		t.Errorf("it does not count as a use: %+v", u)
	}
}

func TestAgentsAreToldOfCodeModeAsItIs(t *testing.T) {
	setupTest(t)
	r := &cliRunner{agent: "claude", dir: t.TempDir()}
	on := "agent.code_mode): on."
	if !strings.Contains(r.system(), on) {
		t.Fatal("off by default")
	}
	before := r.sessionRuns()
	set := func(v string) {
		if err := config.Set(config.UserFile(), "agent.code_mode", v); err != nil {
			t.Fatal(err)
		}
	}
	if set("false"); strings.Contains(r.system(), on) || r.sessionRuns() == before {
		t.Error("turned off, and the agent is not told")
	}
	set("true")
	if r.noTools = true; strings.Contains(r.system(), on) {
		t.Error("an agent without tools is told of one")
	}
	r.noTools = false
	if err := config.Set(config.UserFile(), "kit.mcp", "false"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.system(), on) {
		t.Error("without smithy's MCP server nobody offers it")
	}
}
