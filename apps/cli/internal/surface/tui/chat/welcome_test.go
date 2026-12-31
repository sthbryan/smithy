package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/charmbracelet/colorprofile"
)

// loginSetup is a daemon that also signs in: browser is how claude does it.
type loginSetup struct {
	*fakeSetup
	in     map[string]string
	signed []string
}

func (f *loginSetup) AgentLogin(_ context.Context, a string) (api.AgentLogin, error) {
	return api.AgentLogin{State: f.in[a], Command: a + " login", Browser: a == "claude"}, nil
}

func (f *loginSetup) SignIn(_ context.Context, a string) error {
	f.signed, f.in[a] = append(f.signed, a), "in"
	return nil
}

func walkSetup(steps ...string) *loginSetup {
	f := firstRunSetup()
	f.s.Welcome, f.s.Steps = true, steps
	if len(steps) == 0 {
		f.s.Steps = api.WelcomeSteps
	}
	return &loginSetup{fakeSetup: f, in: map[string]string{"claude": "out"}}
}

func walkScene(f setupAPI) chatView {
	m := newChatScene()
	m.pending = nil
	m.width, m.height = 80, 24
	m.setup, m.cfg, m.sess, m.flows = f, &fakeSettings{}, &fakeProjects{}, newInstall()
	return run(m, m.loadSetup(true))
}

// newInstall is a daemon with no bot yet, and with what one can start from.
func newInstall() *fakeFlows {
	return &fakeFlows{bots: api.BotList{Main: "smithy", Starts: []api.BotStart{{Name: "smithy", Text: "---\nlike: smithy\n---\n"}}}}
}

func (f *fakeFlows) SaveBotFile(_ context.Context, name string, e api.BotEdit) (api.BotList, error) {
	if name == "bad" {
		return api.BotList{}, errors.New("no room")
	}
	f.files = append(f.files, "+"+name)
	f.bots.Main, f.bots.Bots = name, []api.BotInfo{{Name: name, Text: e.Text}}
	return f.bots, nil
}

func (f *fakeFlows) RemoveBotFile(_ context.Context, name string) (api.BotList, error) {
	f.files = append(f.files, "-"+name)
	f.bots.Main, f.bots.Bots = "smithy", nil
	return f.bots, nil
}

func shows(t *testing.T, m chatView, want ...string) {
	t.Helper()
	out := screen(m)
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Fatalf("lacks %q:\n%s", w, out)
		}
	}
}

func TestWelcomeWalksEveryStepAt80x24(t *testing.T) {
	t.Parallel()
	f := walkSetup()
	m := walkScene(f)
	if m.overlay != overlayWelcome || !m.animating() {
		t.Fatalf("a new install opens the welcome: overlay %v, animating %v", m.overlay, m.animating())
	}
	shows(t, m, "1 of 6", "Welcome to Smithy", "A bot of your own", "You ask", "You decide", "enter start", "esc skip all")
	if strings.Contains(screen(m), "Add usage-limit detection") {
		t.Fatalf("the welcome covers the whole screen, not the chat:\n%s", screen(m))
	}

	m = sendKey(m, ckey("enter"))
	shows(t, m, "2 of 6", "Make your first bot", "Its name", m.walk.idea, "tab skip")
	m = sendKey(typeIn(m, "Big Átlas!"), ckey("enter"))
	if f := m.flows.(*fakeFlows); strings.Join(f.files, " ") != "+big-atlas" || !strings.Contains(f.bots.Bots[0].Text, "like: smithy") {
		t.Fatalf("made %v", f.files)
	}
	shows(t, m, "I am big-atlas. What should I")
	m = typeIn(m, "Ana Q")
	m = sendKey(m, ckey("down"))
	m = sendKey(m, ckey("down"))
	shows(t, m, "3 of 6", "I am big-atlas", "Ana Q", "merge it for you?", "tab skip")
	m = sendKey(m, ckey("enter"))
	set := m.cfg.(*fakeSettings).set
	if len(set) != 2 || set[0] != [2]string{"you.name", "Ana Q"} || set[1] != [2]string{"you.talk", "warm"} {
		t.Fatalf("saved %v", set)
	}

	shows(t, m, "4 of 6", "These are the agents I found", "On this computer", "You can add others", "not signed in", "enter sign in", "ctrl+r recheck", "esc skip all")
	m = sendKey(m, ckey("enter"))
	if len(f.signed) != 1 || f.signed[0] != "claude" {
		t.Fatalf("enter signs in: %v", f.signed)
	}
	shows(t, m, "signed in", "enter use it")
	m = sendKey(m, ckey("enter"))
	if len(f.set) != 1 || f.set[0] != "claude|" {
		t.Fatalf("enter on a ready agent makes it the default: %v", f.set)
	}

	shows(t, m, "5 of 6", "Where is your project?", "this computer", "Choose a folder")
	m = sendKey(m, ckey("tab"))
	shows(t, m, "6 of 6", "Talk to me from your phone?", "tab finish")
	m.current = ""
	m = sendKey(m, ckey("tab"))
	set = m.cfg.(*fakeSettings).set
	if m.overlay != overlayNone || m.welcome != welcomeOff || set[len(set)-1] != [2]string{"you.asked", "true"} {
		t.Fatalf("the end closes it for good: %v %v", m.overlay, set)
	}
	if m.toBot != "big-atlas" {
		t.Fatalf("the first message is for %q", m.toBot)
	}
	if n := strings.Count(screen(m), "Nice to meet you, Ana Q"); n != 1 {
		t.Fatalf("greeted %d times:\n%s", n, screen(m))
	}
}

func TestWelcomeOnlyAsksWhatIsLeft(t *testing.T) {
	t.Parallel()
	m := walkScene(walkSetup("you"))
	shows(t, m, "What should I call you?", "tab finish")
	if strings.Contains(screen(m), "1 of 1") {
		t.Fatal("one step has no count")
	}
	f := firstRunSetup() // nothing left
	if m = walkScene(f); m.overlay != overlayNone {
		t.Fatalf("nothing left opens nothing: %v", m.overlay)
	}
}

func TestWelcomeEscIsSkipAll(t *testing.T) {
	t.Parallel()
	m := sendKey(walkScene(walkSetup()), ckey("esc"))
	set := m.cfg.(*fakeSettings).set
	if m.overlay != overlayNone || m.welcome != welcomeOff || len(set) != 1 || set[0] != [2]string{"you.asked", "true"} {
		t.Fatalf("esc skips all of it, for good: %v %v", m.overlay, set)
	}
	shows(t, m, "smithy welcome")
}

func TestWelcomeInstallsOnTheSecondEnter(t *testing.T) {
	t.Parallel()
	f := walkSetup("agents")
	f.s.Agents = []agents.Ready{{Name: "codex", Display: "Codex", Kind: "cli", Installable: true, Fix: "curl -fsSL https://x/install.sh | sh"}, {Name: "pi", Display: "Pi", Kind: "cli", Fix: "see pi.dev"}}
	f.agentFound = true
	m := walkScene(f)
	shows(t, m, "I need at least one agent", "I found none", "not installed")
	m = sendKey(m, ckey("enter"))
	if len(f.agentInstalls) != 0 {
		t.Fatal("the first enter only says what it runs")
	}
	shows(t, m, "curl -fsSL https://x/install.sh | sh", "Enter again to install it")
	m = sendKey(m, ckey("enter"))
	if len(f.agentInstalls) != 1 || m.walk.busy != "" {
		t.Fatalf("installs %v, busy %q", f.agentInstalls, m.walk.busy)
	}
	m = sendKey(sendKey(m, ckey("down")), ckey("enter"))
	shows(t, m, "in another terminal", "see pi.dev")
}

func TestWelcomeInstallsTheWayChosen(t *testing.T) {
	t.Parallel()
	f := walkSetup("agents")
	f.s.Agents = []agents.Ready{
		{Name: "codex", Display: "Codex", Kind: "cli", Installable: true, Fix: "mise use -g codex", Ways: []agents.Way{{With: "mise", Command: "mise use -g codex"}, {With: "brew", Command: "brew install --cask codex"}}},
		{Name: "qwen", Display: "Qwen", Kind: "cli", Fix: "npm install -g qwen", Needs: "npm"},
	}
	m := sendKey(walkScene(f), ckey("enter"))
	shows(t, m, "Choose one to install", "With mise, this runs on this computer", "mise use -g codex", "(1 of 2)")
	m = sendKey(m, ckey("right"))
	shows(t, m, "With Homebrew", "brew install --cask codex", "(2 of 2)")
	m = sendKey(sendKey(sendKey(m, ckey("right")), ckey("left")), ckey("enter"))
	if len(f.agentInstalls) != 1 || f.agentInstalls[0] != "codex brew" || m.walk.step() != "agents" {
		t.Fatalf("installs %v on %q", f.agentInstalls, m.walk.step())
	}
	shows(t, sendKey(sendKey(m, ckey("down")), ckey("enter")), "It needs npm", "npm install -g qwen")
}

func TestWelcomeFirstBot(t *testing.T) {
	t.Parallel()
	m := walkScene(walkSetup("bot", "you"))
	idea := m.walk.idea
	m = sendKey(m, ckey("enter"))
	shows(t, m, "I am "+idea)
	// Back with another name it is still one bot.
	m = sendKey(typeIn(sendKey(m, ckey("shift+tab")), "x"), ckey("backspace"))
	for range idea {
		m = sendKey(m, ckey("backspace"))
	}
	m = sendKey(typeIn(m, "bad"), ckey("enter"))
	shows(t, m, "no room")
	m = sendKey(typeIn(m, "ger"), ckey("enter"))
	shows(t, m, "I am badger")
	if got := strings.Join(m.flows.(*fakeFlows).files, " "); got != "+"+idea+" -"+idea+" +badger" {
		t.Fatalf("files %s", got)
	}
	m = walkScene(walkSetup("bot", "you"))
	m = sendKey(sendKey(m, ckey("down")), ckey("tab"))
	shows(t, m, "I am smithy")
	if m = sendKey(m, ckey("tab")); len(m.flows.(*fakeFlows).files) != 0 || m.toBot != "" {
		t.Fatalf("skipping writes nothing: %v %q", m.flows.(*fakeFlows).files, m.toBot)
	}
	m = walkScene(walkSetup("bot"))
	m.bots.l = nil
	shows(t, sendKey(m, ckey("enter")), "Still reading the bots")
}

func TestBotNames(t *testing.T) {
	t.Parallel()
	for typed, want := range map[string]string{"José Luis": "jose-luis", " _Atlas!": "atlas", "猫": "", strings.Repeat("a", 40): strings.Repeat("a", 32)} {
		if got := botNameOf(typed); got != want {
			t.Errorf("%q: %q, want %q", typed, got, want)
		}
	}
	for _, n := range botNames {
		if botNameOf(n) != n {
			t.Errorf("%q is not a bot's name", n)
		}
	}
}

func TestWelcomeAddsAProject(t *testing.T) {
	t.Parallel()
	f := walkSetup("project", "apps")
	m := walkScene(f)
	dir := t.TempDir()
	m.dir, m.root = dir, dir
	shows(t, m, "this folder")
	m = sendKey(m, ckey("enter"))
	if p := m.sess.(*fakeProjects); len(p.added) != 1 || p.added[0] != dir || m.projDir == "" {
		t.Fatalf("added %v", p.added)
	}
	shows(t, m, "Talk to me from your phone?")
}

func TestWelcomeMakesAFolder(t *testing.T) {
	t.Parallel()
	m := walkScene(walkSetup("project", "apps"))
	m.dir, m.root = "/", "/"
	m = sendKey(sendKey(m, ckey("enter")), ckey("n"))
	for _, r := range "garden" {
		m = sendKey(m, ckey(string(r)))
	}
	m = sendKey(m, ckey("enter"))
	if p := m.sess.(*fakeProjects); len(p.made) != 1 || p.made[0] != "/home/garden" || m.projDir == "" {
		t.Fatalf("made %v, works in %q", p.made, m.projDir)
	}
	shows(t, m, "Talk to me from your phone?")
}

func TestWelcomeNamesTheServer(t *testing.T) {
	t.Parallel()
	f := walkSetup()
	m := newChatScene()
	m.pending, m.setup, m.cfg, m.onJoined, m.server = nil, f, &fakeSettings{}, true, "studio"
	if n := run(m, m.loadSetup(true)); n.welcome != welcomeOff {
		t.Fatal("another machine's first run is its owner's")
	}
	m.welcome = welcomeAsked
	m = run(m, m.loadSetup(true))
	for range 3 {
		m = sendKey(m, ckey("tab"))
	}
	shows(t, m, "On studio")
	if strings.Contains(screen(m), "this computer") {
		t.Fatalf("it is not this computer:\n%s", screen(m))
	}
}

func TestTypedCommandOnFirstRunGoesToTheChat(t *testing.T) {
	t.Parallel()
	f := walkSetup()
	m := sendKey(typeIn(walkScene(f), "/set linear.team ENG"), ckey("enter"))
	if len(f.set) != 0 {
		t.Fatalf("typed text never picks an agent or a model: %v", f.set)
	}
	if s := m.cfg.(*fakeSettings).set; len(s) == 0 || s[len(s)-1] != [2]string{"linear.team", "ENG"} {
		t.Fatalf("the / command runs in the chat: %v", s)
	}
}

func TestFirstRunWaitsWhileTheUserTypes(t *testing.T) {
	t.Parallel()
	m := newChatScene()
	m.pending = nil
	m.setup, m.cfg = walkSetup(), &fakeSettings{}
	m = typeIn(m, "/set")
	m = run(m, m.loadSetup(true))
	if m.overlay != overlayNone || m.input.Value() != "/set" {
		t.Fatalf("setup loading mid-typing does not take the keys: %v %q", m.overlay, m.input.Value())
	}
}

func TestWelcomeFlagOpensAllOfIt(t *testing.T) {
	t.Parallel()
	a, err := parseChatArgs([]string{"--welcome"})
	if err != nil || !a.welcome {
		t.Fatalf("--welcome: %+v %v", a, err)
	}
	f := firstRunSetup()
	f.s.Chosen = true
	m := newChatScene()
	m.pending, m.setup, m.welcome = nil, f, welcomeAsked
	m = run(m, m.loadSetup(true))
	if got := strings.Join(m.walk.steps, " "); m.overlay != overlayWelcome || got != "hello you agents project apps" {
		t.Fatalf("a chat opened with --welcome shows all of it even when set up, but no second first bot: %v %s", m.overlay, got)
	}
	shows(t, m, "Hello, I am smithy")
}

func litWelcome(name string) chatView {
	m := newChatView(nil, "http://127.0.0.1:7477", kit.NamedTheme(name, true, colorprofile.TrueColor, true))
	m.width, m.height = 120, 40
	m.openWelcome(api.WelcomeSteps)
	return m
}

func rgb(c interface{ RGBA() (r, g, b, a uint32) }) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("%d;%d;%d", r>>8, g>>8, b>>8)
}

func TestWelcomeShowsTheWordmarkInEveryTheme(t *testing.T) {
	t.Parallel()
	for _, name := range kit.Themes {
		m := litWelcome(name)
		v := strings.Join(m.welcomeView(m.width, m.height), "\n")
		if !strings.Contains(v, rgb(markSteel(m.th))) || !strings.Contains(v, rgb(kit.MarkEmber(m.th))) {
			t.Fatalf("%s: no steel wordmark with its ember on the welcome", name)
		}
	}
}

func TestWelcomeWordmarkHoldsStillUnderReducedMotion(t *testing.T) {
	t.Parallel()
	m := litWelcome("steel")
	m.still = true
	a := strings.Join(m.welcomeView(m.width, m.height), "\n")
	m.frame = 37
	if b := strings.Join(m.welcomeView(m.width, m.height), "\n"); a != b {
		t.Fatal("reduced motion: the welcome still moves")
	}
	m.still = false
	if b := strings.Join(m.welcomeView(m.width, m.height), "\n"); a == b {
		t.Fatal("with motion the welcome field should drift")
	}
}
