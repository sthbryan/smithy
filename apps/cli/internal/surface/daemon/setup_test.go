package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/skills"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/person"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

func setupTest(t *testing.T) (*Server, string, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	cfg := filepath.Join(home, "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	sv, url, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) { return "ok", nil })
	sv.Ready = func() []agents.Ready {
		return []agents.Ready{{Name: "claude", Kind: "cli", Ready: true, Detail: "/bin/claude"}, {Name: "codex", Kind: "cli", Fix: "npm install -g @openai/codex"}}
	}
	return sv, url, home
}

func getSetup(t *testing.T, url string) Setup {
	t.Helper()
	res := do(t, "GET", url+"/v1/setup", "", auth)
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("GET /v1/setup: %d", res.StatusCode)
	}
	var s Setup
	if err := json.NewDecoder(res.Body).Decode(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSetupReportsAgentsSkillsAndKit(t *testing.T) {
	_, url, home := setupTest(t)
	os.MkdirAll(filepath.Join(home, ".claude", "skills", "smelt"), 0o755)
	os.WriteFile(filepath.Join(home, ".claude", "skills", "smelt", "SKILL.md"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"mcpServers":{"linear":{}}}`), 0o644)
	s := getSetup(t, url)
	if len(s.Agents) != 2 || s.Agents[0].Name != "claude" || !s.Agents[0].Ready || s.Agents[1].Fix == "" {
		t.Fatalf("agents: %+v", s.Agents)
	}
	if s.Default.Agent != "claude" || s.Chosen {
		t.Fatalf("with nothing chosen yet the default is the first ready agent: %+v", s.Default)
	}
	if !s.Kit.MCP || len(s.Kit.Skills) != 0 {
		t.Fatalf("default kit: %+v", s.Kit)
	}
	var claude *skills.HarnessInventory
	for i := range s.Harnesses {
		if s.Harnesses[i].Harness == "claude" {
			claude = &s.Harnesses[i]
		}
	}
	if claude == nil || !claude.Present || len(claude.Smithy) != 1 || len(claude.MCP) != 1 {
		t.Fatalf("claude inventory: %+v", claude)
	}
	if !slices.Contains(s.Skills, "smelt") {
		t.Fatalf("installed skills to toggle: %v", s.Skills)
	}
}

func TestSetupReportsTheEffortRules(t *testing.T) {
	_, url, _ := setupTest(t)
	e := getSetup(t, url).Effort
	if !slices.Equal(e.Agents, []string{"claude", "codex"}) || !slices.Equal(e.Levels, agents.Efforts) || e.Max != agents.MaxEffort {
		t.Fatalf("effort rules: %+v", e)
	}
	for _, a := range e.Agents {
		for _, l := range e.Levels {
			if err := ValidEffort(a, l); err != nil {
				t.Errorf("ValidEffort(%s, %s): %v", a, l, err)
			}
		}
	}
	for _, c := range [][2]string{{"claude", "high"}, {"claude", "minimal"}, {"claude", "Low"}, {"opencode", "low"}} {
		if ValidEffort(c[0], c[1]) == nil {
			t.Errorf("ValidEffort(%s, %s) accepted", c[0], c[1])
		}
	}
	if ValidEffort("opencode", "") != nil {
		t.Error("an empty effort is always fine")
	}
}

func TestSetupDefaultIsSavedAndUsed(t *testing.T) {
	sv, url, home := setupTest(t)
	if code, m := put(t, url+"/v1/setup/default", `{"agent":"codex","model":"gpt-5"}`); code != 200 || m["agent"] != "codex" {
		t.Fatalf("set default: %d %v", code, m)
	}
	if v, _ := config.UserGet("session.agent", ""); v != "codex" {
		t.Fatalf("session.agent saved: %q", v)
	}
	if s := getSetup(t, url); s.Default.Agent != "codex" || s.Default.Model != "gpt-5" || !s.Chosen {
		t.Fatalf("default: %+v", s.Default)
	}
	code, m := post(t, url+"/v1/sessions", `{"dir":"`+home+`"}`)
	if code != 201 || m["agent"] != "codex" || m["model"] != "gpt-5" {
		t.Fatalf("a session with no agent starts with the picked one: %d %v", code, m)
	}
	code, m = post(t, url+"/v1/sessions", `{"agent":"claude","model":"opus","dir":"`+home+`"}`)
	if code != 201 || m["model"] != "opus" {
		t.Fatalf("explicit model: %d %v", code, m)
	}
	if a, md := sv.Defaults(); a != "codex" || md != "gpt-5" {
		t.Fatalf("a session naming its own agent leaves the picked default: %s %s", a, md)
	}
	for _, bad := range []string{`{"agent":"rm -rf"}`, `{"agent":"claude","model":"--dangerously"}`, `{`} {
		if code, _ := put(t, url+"/v1/setup/default", bad); code != 400 {
			t.Errorf("%s: want 400, got %d", bad, code)
		}
	}
	if code, m := post(t, url+"/v1/sessions", `{"agent":"claude","model":"-x","dir":"`+home+`"}`); code != 400 || !strings.Contains(m["error"].(string), "model") {
		t.Errorf("a flag-like model is refused: %d %v", code, m)
	}
}

func TestSetupKitToggles(t *testing.T) {
	_, url, home := setupTest(t)
	os.MkdirAll(filepath.Join(home, ".claude", "skills", "hush"), 0o755)
	os.WriteFile(filepath.Join(home, ".claude", "skills", "hush", "SKILL.md"), []byte("x"), 0o644)
	if code, m := put(t, url+"/v1/setup/kit", `{"mcp":false,"skills":["hush"]}`); code != 200 {
		t.Fatalf("set kit: %d %v", code, m)
	}
	mcp, skills := agents.KitChoice()
	if mcp || len(skills) != 1 || skills[0] != "hush" {
		t.Fatalf("kit saved: %v %v", mcp, skills)
	}
	if s := getSetup(t, url); s.Kit.MCP || len(s.Kit.Skills) != 1 {
		t.Fatalf("kit read back: %+v", s.Kit)
	}
	for _, bad := range []string{`{"mcp":true,"skills":["nope"]}`, `{"mcp":true,"skills":["../x"]}`} {
		if code, _ := put(t, url+"/v1/setup/kit", bad); code != 400 {
			t.Errorf("%s: want 400, got %d", bad, code)
		}
	}
}

func TestSetupNeedsSameOrigin(t *testing.T) {
	_, url, _ := setupTest(t)
	h := map[string]string{"Authorization": auth["Authorization"], "Origin": "https://evil.example"}
	res := do(t, "PUT", url+"/v1/setup/kit", `{"mcp":false}`, h)
	if res.StatusCode != 403 {
		t.Fatalf("cross-origin write: %d", res.StatusCode)
	}
}

func put(t *testing.T, url, body string) (int, map[string]any) {
	t.Helper()
	res := do(t, "PUT", url, body, auth)
	defer res.Body.Close()
	var m map[string]any
	json.NewDecoder(res.Body).Decode(&m)
	return res.StatusCode, m
}

func TestSetupAgentInstallRunsOnlyTheCatalogCommand(t *testing.T) {
	sv, url, _ := setupTest(t)
	sv.SkillsInstall = func(context.Context, string) (string, error) { return "", nil }
	sv.Managers = func() agents.Managers { return agents.Managers{Mise: true, Curl: true} }
	var got []string
	sv.AgentInstall = func(ctx context.Context, command string) (string, error) {
		got = append(got, command)
		return "added 1 package", nil
	}
	if code, m := post(t, url+"/v1/setup/agents/install", `{"agent":"claude"}`); code != 200 || m["output"] != "added 1 package" {
		t.Fatalf("install claude: %d %v", code, m)
	}
	if len(got) != 1 || got[0] != "mise use -g claude" {
		t.Fatalf("ran %q, want the catalog command for claude", got)
	}
	// An extra field is ignored: the command comes from the catalog only.
	if code, _ := post(t, url+"/v1/setup/agents/install", `{"agent":"claude","command":"rm -rf ~"}`); code != 200 {
		t.Fatalf("extra field: %d", code)
	}
	if got[len(got)-1] != "mise use -g claude" {
		t.Fatalf("request text reached the shell: %q", got[len(got)-1])
	}
	if code, _ := post(t, url+"/v1/setup/agents/install", `{"agent":"claude","with":"maker"}`); code != 200 || got[len(got)-1] != agents.InstallHint["claude"] {
		t.Fatalf("another way: %d %q", code, got)
	}
	// An entry that only names a page is not run, and neither is an unknown name or no name.
	for _, body := range []string{`{"agent":"dsh"}`, `{"agent":"nope"}`, `{"agent":"claude","with":"brew"}`, `{"agent":"claude","with":"rm -rf ~"}`, `{}`} {
		if code, _ := post(t, url+"/v1/setup/agents/install", body); code != 400 {
			t.Fatalf("%s: %d, want 400", body, code)
		}
	}
	if len(got) != 3 {
		t.Fatalf("refused requests ran a command: %q", got)
	}
	sv.AgentInstall = func(ctx context.Context, command string) (string, error) {
		return "npm ERR! fail", errors.New("exit 1")
	}
	if code, m := post(t, url+"/v1/setup/agents/install", `{"agent":"claude"}`); code != 502 || m["output"] != "npm ERR! fail" || m["error"] != "install failed: npm ERR! fail" {
		t.Fatalf("a failed install shows its output: %d %v", code, m)
	}
}

// An agent installed after smithy gets smithy's skills too, and works when they cannot be had.
func TestAnAgentInstalledLaterGetsTheSkills(t *testing.T) {
	sv, url, _ := setupTest(t)
	sv.AgentInstall = func(context.Context, string) (string, error) { return "done", nil }
	sv.Managers = func() agents.Managers { return agents.Managers{Curl: true} }
	var got []string
	var fail error
	sv.SkillsInstall = func(_ context.Context, h string) (string, error) {
		got = append(got, h)
		return "no network", fail
	}
	for _, c := range []struct {
		agent string
		fail  error
		want  any
	}{{"claude", nil, nil}, {"claude", errors.New("exit 1"), "no network"}, {"codex", nil, nil}} { // codex is not found after its install
		fail = c.fail
		code, m := post(t, url+"/v1/setup/agents/install", `{"agent":"`+c.agent+`"}`)
		if code != 200 || m["ok"] != true || m["skills_error"] != c.want {
			t.Errorf("%s: %d %v", c.agent, code, m)
		}
	}
	if strings.Join(got, ",") != "claude,claude" {
		t.Errorf("skills went to %q", got)
	}
}

// An install whose download fails is a failure that says why, though the shell it is piped to got nothing.
func TestAFailedDownloadIsAFailedInstall(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	if out, err := runAgentInstall(context.Background(), "(echo 'could not resolve host' >&2; exit 6) | sh"); err == nil || !strings.Contains(out, "could not resolve host") {
		t.Fatalf("%q %v", out, err)
	}
	if out, err := runAgentInstall(context.Background(), "echo 'echo done' | sh"); err != nil || out != "done\n" {
		t.Fatalf("%q %v", out, err)
	}
}

// Only the daemon token installs: other devices get the command, not the button.
func TestOnlyTheOwnerIsOfferedAnInstall(t *testing.T) {
	all := []agents.Ready{{Name: "codex", Fix: "x", Installable: true}}
	for who, want := range map[string]bool{"local": true, "device:1": false} {
		r := httptest.NewRequest("GET", "http://127.0.0.1/v1/setup", nil)
		r.Header.Set("X-Smithy-Who", who)
		if got := runnable(all, r)[0].Installable; got != want {
			t.Errorf("%s: %v", who, got)
		}
	}
	if !all[0].Installable {
		t.Error("it changed the list it was given")
	}
}

func TestAgentLoginAsksTheCLI(t *testing.T) {
	sv, url, home := setupTest(t)
	ask := func(name, script string) (api.AgentLogin, int) {
		t.Helper()
		bin := filepath.Join(home, name)
		testkit.Exe(bin, "#!/bin/sh\n"+script+"\n")
		sv.Ready = func() []agents.Ready { return []agents.Ready{{Name: name, Kind: "cli", Ready: true, Detail: bin}} }
		res := do(t, "GET", url+"/v1/agents/"+name+"/login", "", auth)
		defer res.Body.Close()
		var l api.AgentLogin
		json.NewDecoder(res.Body).Decode(&l)
		return l, res.StatusCode
	}
	for script, want := range map[string]string{
		`[ "$*" = "auth status" ] && echo '{"loggedIn": true}'`: "in",
		`echo '{"loggedIn": false}'; exit 1`:                    "out",
		`echo "unknown command"; exit 2`:                        "",
	} {
		if l, _ := ask("claude", script); l.State != want || l.Command != "claude auth login" {
			t.Errorf("%s: %+v, want %q", script, l, want)
		}
	}
	if l, _ := ask("codex", `echo "Not logged in"; exit 1`); l.State != "out" {
		t.Errorf("codex: %+v", l)
	}
	if l, _ := ask("opencode", "exit 0"); l.State != "" || l.Command != "opencode auth login --standalone" {
		t.Errorf("a CLI that has no such question: %+v", l)
	}
	if _, code := ask("nope", ""); code != 404 {
		t.Errorf("unknown agent: %d", code)
	}
}

// Sign in runs the CLI's own login, and only for one that needs no terminal.
func TestSignInRunsTheAgentsLogin(t *testing.T) {
	sv, url, home := setupTest(t)
	bin, ran := filepath.Join(home, "claude"), filepath.Join(home, "ran")
	testkit.Exe(bin, "#!/bin/sh\necho \"$*\" >>"+ran+"\n")
	sv.Ready = func() []agents.Ready {
		return []agents.Ready{{Name: "claude", Ready: true, Detail: bin}, {Name: "opencode", Ready: true, Detail: bin}, {Name: "codex"}}
	}
	for _, a := range []string{"opencode", "codex", "nope", ""} {
		if code, _ := post(t, url+"/v1/setup/agents/login", `{"agent":"`+a+`"}`); code != 400 {
			t.Errorf("%s: %d", a, code)
		}
	}
	if code, m := post(t, url+"/v1/setup/agents/login", `{"agent":"claude"}`); code != 202 {
		t.Fatalf("%d %v", code, m)
	}
	waitFor(t, func() bool { b, _ := os.ReadFile(ran); return string(b) == "auth login\n" })
}

// What the welcome still has to do: all of it on a new install, only who you are where there is work.
func TestWelcomeStepsAreWhatIsLeft(t *testing.T) {
	_, url, home := setupTest(t)
	steps := func() string { return strings.Join(getSetup(t, url).Steps, " ") }
	if got := steps(); got != "hello you agents project apps" {
		t.Fatalf("new: %q", got)
	}
	if code, _ := put(t, url+"/v1/setup/default", `{"agent":"claude"}`); code != 200 {
		t.Fatal(code)
	}
	if err := person.Save(person.Owner, map[string]string{"name": "Sam"}); err != nil {
		t.Fatal(err)
	}
	if got := steps(); got != "hello project apps" {
		t.Fatalf("an agent chosen and a name said: %q", got)
	}
	if _, err := AddProject(home, false); err != nil {
		t.Fatal(err)
	}
	if got := steps(); got != "" {
		t.Fatalf("known, with a project: %q", got)
	}
	if err := person.Save(person.Owner, map[string]string{"name": ""}); err != nil {
		t.Fatal(err)
	}
	if got := steps(); got != "you" {
		t.Fatalf("with a project, not known: %q", got)
	}
	if !person.Ask(person.Owner) || steps() != "" {
		t.Fatal("asked before")
	}
}

func TestSetupSkillsInstall(t *testing.T) {
	sv, url, _ := setupTest(t)
	var got []string
	sv.SkillsInstall = func(ctx context.Context, h string) (string, error) {
		got = append(got, h)
		if h == "pi" {
			return "no network", errors.New("exit 1")
		}
		return "installed 8 skills into claude", nil
	}
	if code, m := post(t, url+"/v1/setup/skills/install", `{}`); code != 200 || !strings.Contains(m["output"].(string), "8 skills") {
		t.Fatalf("install all: %d %v", code, m)
	}
	if code, m := post(t, url+"/v1/setup/skills/install", `{"harness":"pi"}`); code != 502 || m["output"] != "no network" {
		t.Fatalf("a failed install shows its output: %d %v", code, m)
	}
	if code, _ := post(t, url+"/v1/setup/skills/install", `{"harness":"; rm"}`); code != 400 {
		t.Fatalf("unknown harness: %d", code)
	}
	if strings.Join(got, ",") != ",pi" {
		t.Fatalf("runs: %q", got)
	}
}

func TestSetupListsUserSkillFolders(t *testing.T) {
	_, url, home := setupTest(t)
	sm := t.TempDir()
	t.Setenv("SMITHY_HOME", sm)
	for _, d := range []string{filepath.Join(home, ".agents", "skills", "pdf"), filepath.Join(sm, "skills", "mine"), filepath.Join(home, ".agents", "skills", "nofile")} {
		os.MkdirAll(d, 0o755)
	}
	os.WriteFile(filepath.Join(home, ".agents", "skills", "pdf", "SKILL.md"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(sm, "skills", "mine", "SKILL.md"), []byte("x"), 0o644)
	s := getSetup(t, url)
	if !slices.Contains(s.Skills, "pdf") || !slices.Contains(s.Skills, "mine") || slices.Contains(s.Skills, "nofile") {
		t.Fatalf("skills from ~/.agents/skills and ~/.smithy/skills: %v", s.Skills)
	}
	if !strings.HasSuffix(s.Paths["mine"], filepath.Join("mine", "SKILL.md")) || !strings.HasSuffix(s.Paths["pdf"], filepath.Join("pdf", "SKILL.md")) {
		t.Fatalf("paths: %v", s.Paths)
	}
	if code, m := put(t, url+"/v1/setup/kit", `{"mcp":true,"skills":["mine"]}`); code != 200 {
		t.Fatalf("a user skill can be toggled on: %d %v", code, m)
	}
}

func TestSkillDescReadsTheFrontmatterDescription(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "SKILL.md")
	long := "Use when planning a change. " + strings.Repeat("More words here. ", 10)
	os.WriteFile(p, []byte("---\nname: x\ndescription: \"Plans and ships a code change\"\n---\n# x\n"), 0o644)
	if got := skillDesc(p); got != "Plans and ships a code change" {
		t.Fatalf("desc = %q", got)
	}
	os.WriteFile(p, []byte("---\ndescription: "+long+"\n---\n"), 0o644)
	if got := skillDesc(p); got != "Use when planning a change." {
		t.Fatalf("long desc = %q", got)
	}
	os.WriteFile(p, []byte("# no frontmatter\ndescription: nope\n"), 0o644)
	if got := skillDesc(p); got != "" {
		t.Fatalf("no frontmatter = %q", got)
	}
}
