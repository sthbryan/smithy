package chat

import (
	"cmp"
	"context"
	"fmt"
	"image/color"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// welcomeState is whether the welcome is asked for (smithy welcome, until the setup is read) or open.
type welcomeState int

const (
	welcomeOff welcomeState = iota
	welcomeAsked
	welcomeOpen
)

// welcomeWalk is the open welcome: the web's steps and words (apps/web/src/features/you), each one with a
// way past it. Only what the daemon says is left is walked; smithy welcome walks it all.
type welcomeWalk struct {
	steps    []string // of api.WelcomeSteps
	at, sel  int
	bot      string // the name typed for the first bot; idea is the one proposed, made the one there is
	idea     string
	made     string
	name     string
	talk     string
	was      [2]string // name and talk as saved
	hi       bool      // the name is new: greeted at the end
	logins   map[string]api.AgentLogin
	more     bool   // the missing agents past the first ones are shown
	ask      string // the agent whose install waits for a second enter
	way      int    // which of its ways
	busy     string // the agent being installed, or "bot" while the first one is saved
	waits    string // the agent whose sign-in is open in the browser
	note     string // under the selected row
	projects *api.ProjectList
}

func (v welcomeWalk) step() string {
	if v.at < len(v.steps) {
		return v.steps[v.at]
	}
	return ""
}

// loginAPI is how the daemon signs in to an agent's own account; *api.Client is one.
type loginAPI interface {
	AgentLogin(ctx context.Context, agent string) (api.AgentLogin, error)
	SignIn(ctx context.Context, agent string) error
}

type (
	welcomeYouMsg struct {
		name, talk string
		saved      bool
		err        error
	}
	welcomeLoginMsg struct {
		agent string
		l     api.AgentLogin
		err   error
	}
	welcomeSignInMsg struct {
		agent string
		err   error
	}
	welcomePollMsg     struct{ agent string }
	welcomeProjectsMsg struct {
		l   api.ProjectList
		dir string // the one just chosen, "" when they are only read
		err error
	}
	welcomeEndedMsg struct{ err error }
)

const welcomePoll = 2 * time.Second

// welcomeTalks are the ways of talking of config.Talks, with the same answer as each would say it.
var welcomeTalks = map[string][2]string{
	"short":     {"Short and direct", "Fixed. It was the date. Merge it?"},
	"warm":      {"Warm", "Good news, it works now. It was only the date. Shall I merge it for you?"},
	"why":       {"Explains the why", "Fixed. The test mixed two time zones, so it broke every evening. Now both use UTC. Merge it?"},
	"challenge": {"Challenges me", "It passes, but we still save local time and it will come back. I would fix that first. Agree?"},
}

// openWelcome opens the walk on steps and reads what they show.
func (m *chatView) openWelcome(steps []string) tea.Cmd {
	m.welcome, m.overlay, m.setupNote = welcomeOpen, overlayWelcome, ""
	m.walk = welcomeWalk{steps: steps, idea: proposedBot(), logins: map[string]api.AgentLogin{}}
	m.splash, m.splashOn = nil, false
	cmds := []tea.Cmd{m.welcomeLogins(), m.welcomeProjects("", false)}
	if m.flows != nil {
		cmds = append(cmds, m.loadBots())
	}
	if m.cfg != nil {
		cmds = append(cmds, m.welcomeYou(), m.loadChannels())
	}
	return tea.Batch(cmds...)
}

// endWelcome closes the walk for good: it does not open by itself again.
func (m *chatView) endWelcome() tea.Cmd {
	hello := "Ready"
	if m.walk.hi {
		hello = "Nice to meet you, " + m.walk.name
	}
	if m.walk.made != "" && m.current == "" {
		m.toBot = m.walk.made // who your first message is for
	}
	m.welcome, m.overlay = welcomeOff, overlayNone
	m.system(hello + ". smithy welcome opens the welcome again")
	cfg := m.cfg
	if cfg == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		return welcomeEndedMsg{cfg.SetSetting(ctx, "you.asked", "true")}
	}
}

// welcomeGo moves by d steps; past the last one it ends.
func (m chatView) welcomeGo(d int) (chatView, tea.Cmd) {
	v := &m.walk
	if v.at+d >= len(v.steps) {
		cmd := m.endWelcome()
		return m, cmd
	}
	v.at, v.sel, v.note, v.ask, v.waits = max(v.at+d, 0), 0, "", "", ""
	for i, r := range m.welcomeRows() {
		if r.on {
			v.sel = i
			break
		}
	}
	return m, nil
}

// place is how to call the machine smithy runs on.
func (m chatView) place() string {
	switch {
	case m.onJoined:
		return m.server
	case m.setupSt != nil && m.setupSt.Container:
		return "smithy's container"
	}
	return "this computer"
}

func (m chatView) welcomeYou() tea.Cmd {
	cfg := m.cfg
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		s, err := cfg.Settings(ctx)
		out := welcomeYouMsg{err: err}
		for _, r := range s.Settings {
			switch r.Key {
			case "you.name":
				out.name = r.Value
			case "you.talk":
				out.talk = r.Value
			}
		}
		return out
	}
}

// saveYou stores what changed of the name and the way of talking.
func (m chatView) saveYou() (chatView, tea.Cmd) {
	v, cfg := m.walk, m.cfg
	now := [2]string{strings.TrimSpace(v.name), v.talk}
	if now == v.was || cfg == nil {
		return m.welcomeGo(1)
	}
	return m, func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		for i, k := range []string{"you.name", "you.talk"} {
			var err error
			switch {
			case now[i] == v.was[i]:
			case now[i] == "":
				err = cfg.UnsetSetting(ctx, k)
			default:
				err = cfg.SetSetting(ctx, k, now[i])
			}
			if err != nil {
				return welcomeYouMsg{err: err}
			}
		}
		return welcomeYouMsg{name: now[0], talk: now[1], saved: true}
	}
}

// welcomeLogins asks every installed CLI if it is signed in.
func (m chatView) welcomeLogins() tea.Cmd {
	if m.setupSt == nil {
		return nil
	}
	var cmds []tea.Cmd
	for _, a := range m.setupSt.Agents {
		if a.Ready && a.Kind == "cli" {
			cmds = append(cmds, m.welcomeLogin(a.Name))
		}
	}
	return tea.Batch(cmds...)
}

func (m chatView) welcomeLogin(agent string) tea.Cmd {
	la, ok := m.setup.(loginAPI)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		l, err := la.AgentLogin(ctx, agent)
		return welcomeLoginMsg{agent, l, err}
	}
}

// welcomeProjects reads the projects, after adding dir when there is one.
func (m chatView) welcomeProjects(dir string, first bool) tea.Cmd {
	pa, ok := m.sess.(projectAPI)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		var l api.ProjectList
		var err error
		if dir != "" {
			l, err = pa.AddProject(ctx, dir, first)
		} else {
			l, err = pa.Projects(ctx)
		}
		return welcomeProjectsMsg{l: l, dir: dir, err: err}
	}
}

// welcomeUpdate handles the walk's own messages; ok is false for any other.
func (m chatView) welcomeUpdate(msg tea.Msg) (chatView, tea.Cmd, bool) {
	v := &m.walk
	switch msg := msg.(type) {
	case welcomeYouMsg:
		switch {
		case msg.err != nil:
			v.note = msg.err.Error()
		case msg.saved:
			v.hi = v.hi || msg.name != "" && msg.name != v.was[0]
			v.was, v.name = [2]string{msg.name, msg.talk}, msg.name
			if v.step() == "you" {
				n, cmd := m.welcomeGo(1)
				return n, cmd, true
			}
		default:
			v.was = [2]string{msg.name, msg.talk}
			v.name, v.talk = cmp.Or(v.name, msg.name), cmp.Or(v.talk, msg.talk)
		}
	case welcomeLoginMsg:
		if msg.err == nil && v.logins != nil {
			v.logins[msg.agent] = msg.l
		}
		if v.waits == msg.agent && m.welcome == welcomeOpen {
			if msg.l.State != "in" {
				return m, tick(welcomePoll, func(time.Time) tea.Msg { return welcomePollMsg{msg.agent} }), true
			}
			v.waits, v.note = "", ""
		}
	case welcomePollMsg:
		if v.waits == msg.agent && m.welcome == welcomeOpen {
			return m, m.welcomeLogin(msg.agent), true
		}
	case welcomeSignInMsg:
		if msg.err != nil {
			v.waits, v.note = "", msg.err.Error()
			return m, nil, true
		}
		return m, m.welcomeLogin(msg.agent), true
	case welcomeProjectsMsg:
		if msg.err != nil {
			if v.step() == "project" {
				v.note = msg.err.Error()
			}
			return m, nil, true
		}
		v.projects = &msg.l
		if msg.dir != "" && m.welcome == welcomeOpen {
			m.switchProject(msg.dir)
			n, cmd := m.welcomeGo(1)
			return n, cmd, true
		}
	case welcomeBotMsg:
		n, cmd := m.firstBotSaved(msg)
		return n, cmd, true
	case welcomeEndedMsg:
		if msg.err != nil {
			m.system("the welcome will open again next time: " + msg.err.Error())
		} else if m.flows != nil {
			return m, m.loadBots(), true // who passed the first bot has smithy from now on
		}
	default:
		return m, nil, false
	}
	return m, nil, true
}

// welcomeRow is a row of a step: what enter does on it, and the word for that.
type welcomeRow struct {
	boxItem
	verb  string
	do    func(chatView) (chatView, tea.Cmd)
	on    bool     // where the step opens
	under []string // said under it while it is selected
	turns bool     // ←→ go through the ways to do it
}

// wayNames is how the ways to install are called, where their own name does not do.
var wayNames = map[string]string{"brew": "Homebrew", "maker": "its maker's script"}

func (m chatView) welcomeRows() []welcomeRow {
	switch m.walk.step() {
	case "you":
		return m.welcomeTalkRows()
	case "agents":
		return m.welcomeAgentRows()
	case "project":
		return m.welcomeProjectRows()
	case "apps":
		return m.welcomeAppRows()
	}
	return nil
}

func (m chatView) welcomeTalkRows() (rows []welcomeRow) {
	t := m.th
	for _, k := range config.Talks {
		r := welcomeRow{boxItem: boxItem{glyph: t.G.Off, color: t.Muted, label: welcomeTalks[k][0]}, verb: "next", under: []string{"“" + welcomeTalks[k][1] + "”"}}
		if k == m.walk.talk {
			r.glyph, r.color, r.on = t.G.On, t.Accent, true
		}
		rows = append(rows, r)
	}
	return rows
}

// welcomeMissing is how many missing agents show before "more".
const welcomeMissing = 3

func (m chatView) welcomeAgentRows() (rows []welcomeRow) {
	if m.setupSt == nil {
		return nil
	}
	t, v := m.th, m.walk
	var lacks []welcomeRow
	for _, a := range m.setupSt.Agents {
		if r := m.welcomeAgent(a); a.Ready {
			rows = append(rows, r)
		} else if a.Kind == "cli" {
			lacks = append(lacks, r)
		}
	}
	// It opens on the one new sessions start with, else on one that is signed in.
	for _, best := range []func(string) bool{
		func(n string) bool { return m.setupSt.Chosen && n == m.setupSt.Default.Agent },
		func(n string) bool { return v.logins[n].State == "in" },
	} {
		if i := slices.IndexFunc(rows, func(r welcomeRow) bool { return best(r.group) }); i >= 0 {
			rows[i].on = true
			break
		}
	}
	for i := range rows {
		rows[i].group = ""
	}
	for i := range lacks {
		lacks[i].group = ""
	}
	// The ones to add stay out of the way of the ones there are.
	few, label, head := welcomeMissing, "%d more", "Choose one to install"
	if len(rows) > 0 {
		few, label, head = 0, "See %d more to install", "You can add others"
		rows[0].group = "On " + m.place()
	}
	if len(lacks) > few && !v.more {
		n := len(lacks) - few
		more := welcomeRow{boxItem: boxItem{glyph: "+", color: t.Accent, label: fmt.Sprintf(label, n)}, verb: "show", do: func(m chatView) (chatView, tea.Cmd) {
			m.walk.more = true
			return m, nil
		}}
		lacks = append(lacks[:few], more)
	}
	if len(lacks) > 0 {
		lacks[0].group = head
	}
	return append(rows, lacks...)
}

// welcomeAgent is one agent's row: ready, not signed in, or missing. group carries its id.
func (m chatView) welcomeAgent(a agents.Ready) welcomeRow {
	t, v := m.th, m.walk
	name := cmp.Or(a.Display, a.Name)
	r := welcomeRow{boxItem: boxItem{group: a.Name, glyph: t.G.Pass, color: t.Ok, label: name, key: "installed"}}
	terminal := "in another terminal"
	if m.onJoined {
		terminal = "in a terminal on " + m.place()
	}
	say := func(s string) func(chatView) (chatView, tea.Cmd) {
		return func(m chatView) (chatView, tea.Cmd) {
			m.walk.note = s
			return m, nil
		}
	}
	l := v.logins[a.Name]
	switch {
	case v.busy == a.Name:
		r.glyph, r.color, r.key = t.G.Dot, t.Info, "installing"
		r.verb, r.do = "wait", say("")
		r.under = []string{"Installing it. This can take a few minutes."}
	case !a.Ready && a.Installable:
		r.glyph, r.color, r.key, r.verb = t.G.Dot, t.Muted, "not installed", "install"
		r.do = func(m chatView) (chatView, tea.Cmd) {
			if m.walk.busy != "" {
				m.walk.note = "One at a time: another agent is being installed."
				return m, nil
			}
			if m.walk.ask != a.Name {
				m.walk.ask, m.walk.way = a.Name, 0
				return m, nil
			}
			with := ""
			if w := a.Ways; len(w) > 0 {
				with = w[m.walk.way%len(w)].With
			}
			m.walk.ask, m.walk.busy = "", a.Name
			return m, m.installAgent(a.Name, with)
		}
		if v.ask == a.Name {
			r.verb = "install"
			r.under = []string{"This runs on " + m.place() + ":", a.Fix, "Enter again to install it."}
			if n := len(a.Ways); n > 0 {
				w := a.Ways[v.way%n]
				r.under[0], r.under[1] = "With "+cmp.Or(wayNames[w.With], w.With)+", this runs on "+m.place()+":", w.Command
				if n > 1 {
					r.under[2] = fmt.Sprintf("Enter again to install it, ←→ for another way (%d of %d).", v.way%n+1, n)
					r.turns = true
				}
			}
		}
	case !a.Ready:
		r.glyph, r.color, r.key, r.verb = t.G.Dot, t.Muted, "not installed", "how"
		how := "Run this "
		if a.Needs != "" {
			how = "It needs " + a.Needs + ", which is not on " + m.place() + ". Once you have it, run this "
		}
		r.do = say(how + terminal + ", then press ctrl+r:\n" + a.Fix)
	case a.Kind == "api":
		r.key, r.verb = "key stored", "model"
		r.do = func(m chatView) (chatView, tea.Cmd) {
			cmd := m.askModel(a.Name)
			return m, cmd
		}
	case l.State == "out" && l.Browser && !m.onJoined: // the browser opens on the daemon's machine
		r.glyph, r.color, r.key, r.verb = t.G.Dot, t.Warn, "not signed in", "sign in"
		r.do = func(m chatView) (chatView, tea.Cmd) {
			m.walk.waits, m.walk.note = a.Name, ""
			la := m.setup.(loginAPI)
			return m, func() tea.Msg {
				ctx, cancel := daemonCtx()
				defer cancel()
				return welcomeSignInMsg{a.Name, la.SignIn(ctx, a.Name)}
			}
		}
		if v.waits == a.Name {
			r.verb = "try again"
			r.under = []string{"Your browser opened to sign in. Finish there and come back. If it did not open, run this " + terminal + ":", l.Command}
		}
	case l.State == "out":
		r.glyph, r.color, r.key, r.verb = t.G.Dot, t.Warn, "not signed in", "how"
		r.do = say("Run this " + terminal + ", then press ctrl+r:\n" + l.Command)
	default:
		if l.State == "in" {
			r.key = "signed in"
		}
		r.verb = "use it"
		r.do = func(m chatView) (chatView, tea.Cmd) {
			if d := m.setupSt.Default.Agent; m.setupSt.Chosen && d == a.Name {
				return m.welcomeGo(1)
			}
			return m, m.saveDefault(a.Name, "")
		}
	}
	return r
}

func (m chatView) welcomeProjectRows() (rows []welcomeRow) {
	t, l := m.th, m.walk.projects
	if l == nil {
		return nil
	}
	saved := false
	for _, p := range l.Projects {
		here := p.Dir == m.root || p.Dir == m.dir
		saved = saved || here
		r := welcomeRow{boxItem: boxItem{glyph: t.G.Dot, color: t.Muted, label: p.Name, hint: layout.Tilde(p.Dir)}, verb: "work here", on: here, do: func(m chatView) (chatView, tea.Cmd) {
			m.switchProject(p.Dir)
			return m.welcomeGo(1)
		}}
		if here {
			r.glyph, r.color = t.G.On, t.Accent
		}
		rows = append(rows, r)
	}
	// The home folder holds everything somebody has: it is not offered as a project.
	if !saved && !m.onJoined && m.dir != "" && !daemon.Wide(m.root) {
		dir, first := m.dir, len(l.Projects) == 0
		rows = append(rows, welcomeRow{boxItem: boxItem{glyph: t.G.Dot, color: t.Accent, label: filepath.Base(dir), hint: "this folder, " + layout.Tilde(dir)}, verb: "work here", do: func(m chatView) (chatView, tea.Cmd) {
			return m, m.welcomeProjects(dir, first)
		}})
	}
	label := "Choose a folder…"
	if len(rows) > 0 {
		label = "Another folder…"
	}
	return append(rows, welcomeRow{boxItem: boxItem{glyph: "+", color: t.Accent, label: label}, verb: "choose", do: func(m chatView) (chatView, tea.Cmd) {
		m.overlay, m.proj = overlayProject, projectPick{mode: projWelcome}
		return m, m.listDirs("")
	}})
}

func (m chatView) welcomeAppRows() (rows []welcomeRow) {
	t, l := m.th, m.chans.l
	if l == nil {
		return nil
	}
	for _, a := range l.Apps {
		r := welcomeRow{boxItem: boxItem{glyph: t.G.Dot, color: t.Muted, label: a.Label, key: "not connected"}, verb: "connect"}
		var on []string
		for _, c := range l.Channels {
			if c.App == a.Name {
				on = append(on, c.Name)
			}
		}
		if len(on) > 0 {
			r.glyph, r.color, r.key, r.hint, r.verb = t.G.Pass, t.Ok, "connected", strings.Join(on, ", "), "add another"
		}
		r.do = func(m chatView) (chatView, tea.Cmd) {
			if !m.chans.l.Editable {
				m.walk.note = "Only " + m.place() + " itself can connect a chat app: open smithy there, then /channels."
				return m, nil
			}
			f := newChannelForm(m.chans, nil)
			f.v["app"], f.v["name"] = a.Name, a.Label
			f.v["bot"] = f.bots(m.chans)[0]
			m.overlay, m.chans.form, m.chans.note = overlayChannels, f, ""
			return m, nil
		}
		rows = append(rows, r)
	}
	return rows
}

// welcomeWords are a step's title and what it says under it.
func (m chatView) welcomeWords() (title, says string) {
	here, who := m.place(), m.speaker()
	switch m.walk.step() {
	case "hello":
		says := "Say what you want in your own words and an AI agent works on it in your project. "
		if who == "" {
			return "Welcome to smithy", says + "A bot of your own keeps it all in one place and brings you the result."
		}
		return "Hello, I am " + who, says + "I keep it all in one place and bring you the result."
	case "bot":
		return "Make your first bot", "It is who you write to: it answers you, gives the work to your agents and tells you how it went. Give it a name. If you skip this, it is called smithy."
	case "you":
		if slices.Contains(m.walk.steps, "bot") {
			return "I am " + who + ". What should I call you?", "And how should I talk to you? It is the same answer, said four ways."
		}
		return "What should I call you?", "And how should I talk to you? It is the same answer, said four ways."
	case "agents":
		n := 0
		if m.setupSt != nil {
			for _, a := range m.setupSt.Agents {
				if a.Ready {
					n++
				}
			}
			if n == 0 {
				return "I need at least one agent", "Agents are the programs that do the work, and I found none on " + here + ". Install one and sign in with the account you have with its maker."
			}
		}
		if n == 1 {
			return "This is the agent I found", "Agents are the programs that do the work."
		}
		return "These are the agents I found", "Agents are the programs that do the work. Choose the one that starts your new sessions."
	case "project":
		return "Where is your project?", "A project is a folder on " + here + ". Agents work inside it."
	case "apps":
		return "Talk to me from your phone?", "I can answer in a chat you already use. It needs a bot of your own there, and each app says where to get it."
	}
	return "", ""
}

// welcomeHow is how smithy works, in four lines.
var welcomeHow = [][2]string{
	{"You ask", "in your own words, like to a person"},
	{"An agent works", "it reads and changes your project"},
	{"You see the result", "what changed, and what was checked"},
	{"You decide", "keep it, or ask for something else"},
}

// welcomeBack returns to the walk once the channel form it opened is done or left.
func (m chatView) welcomeBack() chatView {
	if m.welcome == welcomeOpen && m.overlay == overlayChannels && m.chans.form == nil {
		m.overlay, m.walk.note = overlayWelcome, m.chans.note
	}
	return m
}

// toChat hands a typed / to the composer: commands are never the welcome's input.
func (m chatView) toChat(text string) (chatView, tea.Cmd) {
	cmd := m.endWelcome()
	m.input.InsertString(text)
	return m, cmd
}

// welcomeKey handles the walk's keys, and the way back from the model list it borrows.
func (m chatView) welcomeKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd, bool) {
	v, k := &m.walk, msg.String()
	if m.overlay != overlayWelcome {
		if k == "esc" {
			m.overlay = overlayWelcome
			return m, nil, true
		}
		return m, nil, false
	}
	rows := m.welcomeRows()
	typing := v.step() == "you" || v.step() == "bot"
	turns := v.sel < len(rows) && rows[v.sel].turns
	var cmd tea.Cmd
	switch {
	case k == "esc":
		cmd = m.endWelcome()
	case turns && (k == "left" || k == "right"):
		if a, ok := m.readyRow(v.ask); ok {
			v.way = wrapStep(v.way, map[string]int{"left": -1, "right": 1}[k], len(a.Ways))
		}
	case k == "tab", k == "right" && !typing:
		m, cmd = m.welcomeGo(1)
	case k == "shift+tab", k == "left" && !typing:
		m, cmd = m.welcomeGo(-1)
	case (k == "up" || k == "down") && v.step() == "bot":
	case k == "up" || k == "down":
		d := map[string]int{"up": -1, "down": 1}[k]
		if typing && v.talk == "" && d > 0 {
			d = 0 // the first press chooses the first one
		}
		v.sel, v.note, v.ask = wrapStep(v.sel, d, len(rows)), "", ""
		if typing {
			v.talk = config.Talks[v.sel]
		}
	case k == "ctrl+r" && v.step() == "agents":
		v.note = ""
		cmd = tea.Batch(m.loadSetup(false), m.welcomeLogins())
	case k == "enter" && v.step() == "bot":
		m, cmd = m.saveFirstBot()
	case k == "enter" && typing:
		m, cmd = m.saveYou()
	case k == "enter" && v.step() == "hello":
		m, cmd = m.welcomeGo(1)
	case k == "enter":
		if v.sel < len(rows) {
			v.note = ""
			m, cmd = rows[v.sel].do(m)
		}
	case k == "backspace" && v.step() == "bot":
		v.bot, v.note = v.bot[:max(len(v.bot)-1, 0)], ""
	case typing && k == "backspace":
		if r := []rune(v.name); len(r) > 0 {
			v.name = string(r[:len(r)-1])
		}
	case typing && msg.Text != "":
		m.welcomeType(msg.Text)
	case msg.Text == "/":
		m, cmd = m.toChat("/")
	}
	return m, cmd, true
}

// welcomeType adds what was typed or pasted to the name.
func (m *chatView) welcomeType(s string) {
	switch m.walk.step() {
	case "bot":
		if strings.TrimSpace(s) != "" {
			s = text.Clean(s)
		}
		m.walk.bot, m.walk.note = botNameOf(m.walk.bot+s), ""
		return
	case "you":
	default:
		return
	}
	r := []rune(m.walk.name + strings.Join(strings.Fields(" "+text.Clean(s)+" "), " "))
	if strings.TrimSpace(s) == "" {
		r = []rune(m.walk.name + " ")
	}
	m.walk.name = string(r[:min(len(r), 60)])
}

// welcomeView draws the walk full screen: the dither field, and the step's box over it.
func (m chatView) welcomeView(w, h int) []string {
	v := m.walk
	if m.welcome != welcomeOpen || m.overlay != overlayWelcome {
		return m.welcomeField(w, h, 0)
	}
	t := m.th
	bw, bh := m.boxSize(w, h)
	title, says := m.welcomeWords()
	items := append([]boxItem{{group: title}}, m.wrapped("", t.Muted, says, bw)...)
	rows := m.welcomeRows()
	if len(rows) == 0 || rows[0].group == "" { // a heading has its own room over it
		items = append(items, blankRow)
	}
	last := v.at+1 == len(v.steps)
	skip := "skip"
	if last {
		skip = "finish"
	}
	enter := "next"
	switch v.step() {
	case "hello":
		enter = "start"
		for i, x := range welcomeHow {
			items = append(items, boxItem{glyph: fmt.Sprint(i + 1), color: t.Accent, label: fmt.Sprintf("%-19s", x[0]), hint: x[1], static: true})
		}
	case "bot":
		hint := v.bot + "▏"
		if v.bot == "" {
			hint = "▏" + v.idea
		}
		items = append(items, boxItem{glyph: t.G.Prompt, color: t.Accent, label: "Its name", hint: hint, static: true})
	case "you":
		items = append(items, boxItem{glyph: t.G.Prompt, color: t.Accent, label: "Your name", hint: v.name + "▏", static: true}, blankRow)
	case "agents":
		if m.setupSt == nil {
			items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: "reading the agents…", static: true})
		}
	}
	sel := v.sel
	if v.step() == "you" && v.talk == "" {
		sel = -1
	}
	for i, r := range rows {
		if r.group != "" {
			items = append(items, boxItem{group: r.group})
		}
		items = append(items, r.boxItem)
		if i != sel {
			continue
		}
		if r.verb != "" {
			enter = r.verb
		}
		for _, s := range append(slices.Clone(r.under), strings.Split(v.note, "\n")...) {
			if s != "" {
				items = append(items, m.wrapped("", t.Muted, s, bw)...)
			}
		}
	}
	if len(rows) == 0 && v.note != "" {
		items = append(items, m.wrapped(t.G.Fail, t.Err, v.note, bw)...)
	}
	hints := []string{"enter", enter}
	if len(rows) > 0 {
		hints = append([]string{"↑↓", "choose"}, hints...)
	}
	if v.step() == "agents" {
		hints = append(hints, "ctrl+r", "recheck")
	}
	if v.step() != "hello" {
		hints = append(hints, "tab", skip)
	}
	if !last {
		hints = append(hints, "esc", "skip all")
	}
	head := fmt.Sprintf("Welcome to smithy %s", kit.Version)
	if len(v.steps) > 1 {
		head += fmt.Sprintf(" %s %d of %d", t.G.Dot, v.at+1, len(v.steps))
	}
	box := m.floatBox(bw, min(bh, len(items)+12), "", head, items, sel, "  "+keyHints(t, hints...))
	return m.overBox(m.welcomeField(w, h, len(box)), box, w)
}

// fieldAt is the drifting steel field's lightness at cell x, y and phase ph; the welcome and
// the entry splash both draw it.
func fieldAt(x, y int, ph float64) float64 {
	return 0.5 + 0.3*math.Sin(float64(x)/11+ph) + 0.2*math.Cos(float64(y)/4-ph*0.7)
}

// welcomeField is the field with the wordmark centered in the room below a box of height bh
// drawn by overBox. Reduced motion holds it still.
func (m chatView) welcomeField(w, h, bh int) []string {
	t := m.th
	if t.Plain || len(t.Ramp) == 0 || !t.G.Unicode {
		return m.ditherField(w, h)
	}
	sc := markScene{style: wordmarkStyle, fade: 1, rise: 1, glow: 1}
	if !m.still {
		sc.ph = float64(m.frame) / 12
	}
	return wordmarkField(t, sc, w, h, max(h*120/800, 1)+bh)
}

// ditherField fills w×h with the theme ramp drifting by frame, Bayer-dithered so the bands move
// without jumping; a plain theme gets blank rows.
func (m chatView) ditherField(w, h int) []string {
	t := m.th
	out := make([]string, h)
	if t.Plain || len(t.Ramp) == 0 {
		return out
	}
	ph := float64(m.frame) / 12
	for y := range h {
		var b strings.Builder
		var run color.Color
		n := 0
		flush := func() {
			if n > 0 {
				b.WriteString(lipgloss.NewStyle().Background(run).Render(strings.Repeat(" ", n)))
			}
		}
		for x := range w {
			c := kit.Dpick(t.Ramp, fieldAt(x, y, ph), x, y)
			if c != run {
				flush()
				run, n = c, 0
			}
			n++
		}
		flush()
		out[y] = b.String()
	}
	return out
}
