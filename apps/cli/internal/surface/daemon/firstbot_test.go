package daemon

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/person"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func botCall(t *testing.T, url, method, path string, body any) (api.BotList, int) {
	t.Helper()
	b := ""
	if body != nil {
		x, _ := json.Marshal(body)
		b = string(x)
	}
	res := do(t, method, url+path, b, auth)
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var l api.BotList
	_ = json.Unmarshal(raw, &l)
	return l, res.StatusCode
}

func namesOf(l api.BotList) string {
	var out []string
	for _, b := range l.Bots {
		out = append(out, b.Name)
	}
	return strings.Join(out, " ")
}

// A new install shows no bot until the first one is made, and that one is the main bot.
func TestTheFirstBotIsYours(t *testing.T) {
	sv, url, _ := setupTest(t)
	sv.SettleBots()
	if v := config.Get(bots.MainKey, ""); v != "smithy" {
		t.Fatalf("a new install is marked: %q", v)
	}
	if got := strings.Join(getSetup(t, url).Steps, " "); got != "hello bot you agents project apps" {
		t.Fatalf("steps %q", got)
	}
	l, _ := botCall(t, url, "GET", "/v1/bots", nil)
	if namesOf(l) != "" || l.Main != "smithy" || len(l.Starts) != len(bots.Shipped()) || l.Starts[0].Name != "smithy" || l.Starts[1].Name != "ideas" || l.Starts[1].About == "" || l.Starts[0].Face == "" || strings.Contains(l.Starts[0].Text, "face:") {
		t.Fatalf("%+v", l)
	}
	l, code := botCall(t, url, "PUT", "/v1/bots/atlas", api.BotEdit{Text: l.Starts[0].Text})
	if code != 200 || namesOf(l) != "atlas" || l.Main != "atlas" {
		t.Fatalf("%d %+v", code, l)
	}
	if got := strings.Join(getSetup(t, url).Steps, " "); got != "hello you agents project apps" {
		t.Fatalf("made: %q", got)
	}
	// Before the welcome ends it can still get another name.
	if l, _ = botCall(t, url, "DELETE", "/v1/bots/atlas", nil); namesOf(l) != "" {
		t.Fatalf("%+v", l)
	}
	if l, _ = botCall(t, url, "PUT", "/v1/bots/nova", api.BotEdit{Text: l.Starts[0].Text}); l.Main != "nova" {
		t.Fatalf("main %s", l.Main)
	}
	botCall(t, url, "DELETE", "/v1/bots/nova", nil)
	if l, _ = botCall(t, url, "PUT", "/v1/bots/atlas", api.BotEdit{Text: l.Starts[0].Text}); l.Main != "atlas" {
		t.Fatalf("main %s", l.Main)
	}
	// The next ones are not, and one that ships can be made as any other.
	if l, code = botCall(t, url, "PUT", "/v1/bots/ideas", api.BotEdit{Text: l.Starts[1].Text}); code != 200 || namesOf(l) != "atlas ideas" || l.Main != "atlas" {
		t.Fatalf("%d %s, main %s", code, namesOf(l), l.Main)
	}
	if l, _ = botCall(t, url, "DELETE", "/v1/bots/ideas", nil); namesOf(l) != "atlas" {
		t.Fatalf("deleted: %s", namesOf(l))
	}
	// A conversation with one that is not listed brings it to the list: nobody loses sight of it.
	if _, err := sv.StartBot("ideas", t.TempDir(), "hi", "local"); err != nil {
		t.Fatal(err)
	}
	if l, _ = botCall(t, url, "GET", "/v1/bots", nil); namesOf(l) != "atlas ideas" {
		t.Fatalf("in use: %s", namesOf(l))
	}
	// Without its file smithy takes its place, so a channel with no bot of its own is still answered.
	if l, code = botCall(t, url, "DELETE", "/v1/bots/atlas", nil); code != 200 || l.Main != "smithy" || namesOf(l) != "smithy ideas" {
		t.Fatalf("%d %s, main %s", code, namesOf(l), l.Main)
	}
}

func TestPassingTheWelcomeLeavesSmithy(t *testing.T) {
	sv, url, _ := setupTest(t)
	sv.SettleBots()
	person.Ask(person.Owner)
	l, _ := botCall(t, url, "GET", "/v1/bots", nil)
	if namesOf(l) != "smithy" || !l.Bots[0].Ours || len(getSetup(t, url).Steps) != 0 {
		t.Fatalf("%+v", l)
	}
}

// Nothing changes for an install from before bots.main.
func TestAnOlderInstallKeepsItsBots(t *testing.T) {
	for name, use := range map[string]func(*testing.T, *Server, string){
		"a project": func(t *testing.T, _ *Server, home string) {
			if _, err := AddProject(home, false); err != nil {
				t.Fatal(err)
			}
		},
		"a session": func(t *testing.T, sv *Server, home string) {
			if _, err := sv.StartBot("", home, "hi", "local"); err != nil {
				t.Fatal(err)
			}
		},
		"a bot file": func(t *testing.T, _ *Server, _ string) {
			if err := bots.Save("ops", "Watch."); err != nil {
				t.Fatal(err)
			}
		},
		"a name": func(t *testing.T, _ *Server, _ string) {
			if err := person.Save(person.Owner, map[string]string{"name": "Sam"}); err != nil {
				t.Fatal(err)
			}
		},
		"an app": func(t *testing.T, _ *Server, _ string) { open(t, "gmail", api.AppUse{Bots: []string{"ideas"}}) },
	} {
		t.Run(name, func(t *testing.T) {
			sv, url, home := setupTest(t)
			use(t, sv, home)
			sv.SettleBots()
			if v := config.Get(bots.MainKey, ""); v != "" {
				t.Fatalf("marked as new: %q", v)
			}
			l, _ := botCall(t, url, "GET", "/v1/bots", nil)
			if l.Main != "smithy" || !strings.HasPrefix(namesOf(l), "smithy ideas") {
				t.Fatalf("%s, main %s", namesOf(l), l.Main)
			}
			if slices.Contains(getSetup(t, url).Steps, "bot") {
				t.Fatal("asked to make a bot")
			}
		})
	}
}

// Only this machine writes a bot's file, so another device is not asked to.
func TestAnotherDeviceIsNotAskedForABot(t *testing.T) {
	sv, _, _ := setupTest(t)
	sv.SettleBots()
	r := httptest.NewRequest("GET", "/v1/setup", nil)
	r.Header.Set("X-Smithy-Who", "device:1")
	w := httptest.NewRecorder()
	sv.setup(w, r)
	var s Setup
	if err := json.NewDecoder(w.Body).Decode(&s); err != nil || w.Code != http.StatusOK || slices.Contains(s.Steps, "bot") || !slices.Contains(s.Steps, "you") {
		t.Fatalf("%v %d %v", err, w.Code, s.Steps)
	}
}

func TestASettingThatCannotBeWrittenStopsNothing(t *testing.T) {
	sv, _, home := setupTest(t)
	t.Setenv("SMITHY_CONFIG", home+"/file/config.json")
	if err := os.WriteFile(home+"/file", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	sv.SettleBots()
	if bots.Main() != "smithy" {
		t.Fatal(bots.Main())
	}
}
