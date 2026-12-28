package chat

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/charmbracelet/x/ansi"
)

// artifactsAPI is the daemon's artifacts: GET /v1/artifacts and DELETE of one.
type artifactsAPI interface {
	Artifacts(ctx context.Context) (api.ArtifactList, error)
	RemoveArtifact(ctx context.Context, id string) error
}

// artifactsPanel is /artifacts: the pages agents made. A terminal cannot draw one, so enter opens it in
// the browser. sure is the id a first x marked; a second x deletes it.
type artifactsPanel struct {
	list *api.ArtifactList
	err  string
	sel  int
	sure string
	seq  int
}

type artifactsMsg struct {
	seq int
	l   api.ArtifactList
	err error
}

func (m chatView) openArtifacts() (chatView, tea.Cmd) {
	if _, ok := m.cfg.(artifactsAPI); !ok {
		m.system("/artifacts needs a daemon this chat can reach")
		return m, nil
	}
	m.arts = artifactsPanel{seq: m.arts.seq + 1, sel: m.arts.sel}
	m.overlay = overlayArtifacts
	return m, m.loadArtifacts("")
}

// loadArtifacts reads the list, after deleting remove when it is not "".
func (m chatView) loadArtifacts(remove string) tea.Cmd {
	a, _ := m.cfg.(artifactsAPI)
	seq := m.arts.seq
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		if remove != "" {
			if err := a.RemoveArtifact(ctx, remove); err != nil {
				return artifactsMsg{seq: seq, err: err}
			}
		}
		l, err := a.Artifacts(ctx)
		return artifactsMsg{seq: seq, l: l, err: err}
	}
}

func (m chatView) artifactsLoaded(msg artifactsMsg) (chatView, tea.Cmd) {
	if m.overlay != overlayArtifacts || msg.seq != m.arts.seq {
		return m, nil
	}
	m.arts.err = errText(msg.err)
	if msg.err == nil {
		m.arts.list = &msg.l
		m.arts.sel = min(m.arts.sel, max(len(msg.l.Artifacts)-1, 0))
	}
	return m, nil
}

func (m chatView) shownArtifacts() []api.Artifact {
	if m.arts.list == nil || !m.arts.list.On || m.arts.err != "" {
		return nil
	}
	return m.arts.list.Artifacts
}

func (m chatView) artifactsKey(msg tea.KeyPressMsg) (chatView, tea.Cmd) {
	p := &m.arts
	l := m.shownArtifacts()
	sure := p.sure
	p.sure = ""
	switch msg.String() {
	case "esc", "q":
		m.overlay = overlayNone
		p.seq++
	case "up", "k":
		p.sel = wrapStep(p.sel, -1, max(len(l), 1))
	case "down", "j":
		p.sel = wrapStep(p.sel, 1, max(len(l), 1))
	case "enter", "right", "o":
		if p.sel < len(l) {
			return m, m.openLink(strings.TrimRight(m.url, "/") + l[p.sel].Path)
		}
	case "x", "delete":
		if p.sel < len(l) {
			if id := l[p.sel].ID; sure != id {
				p.sure = id
				return m, nil
			}
			p.seq++
			return m, m.loadArtifacts(sure)
		}
	case "r":
		p.seq++
		return m, m.loadArtifacts("")
	}
	return m, nil
}

func (m chatView) artifactsBox(screen []string, w int) []string {
	return m.overBox(screen, m.artifactsRows(), w)
}

func (m chatView) artifactsRows() []string {
	t, p, bw := m.th, m.arts, m.plansWidth()
	row := func(s string) string { return fill(on(t.Raised), bw, s) }
	top := t.Fg(t.Accent).Inherit(on(t.Raised)).Render(strings.Repeat("▄", bw))
	if t.Plain || !t.G.Unicode {
		top = row("")
	}
	title := "  " + t.Fg(t.Strong).Bold(true).Render("Artifacts") + t.Fg(t.Muted).Render("   the pages agents made for you")
	out := []string{top, fill(on(t.Focus), bw, ansi.Truncate(spread(title, t.Fg(t.Dim).Render("esc")+"  ", bw), bw, "…")), row("")}
	say := func(s string) { out = append(out, row("  "+t.Fg(t.Muted).Render(kit.Short(s, bw-4)))) }
	foot := keyHints(t, "r", "reload", "esc", "close")
	l := m.shownArtifacts()
	switch {
	case p.err != "":
		out = append(out, row("  "+t.Fg(t.Err).Render(kit.Short(kit.Clean(p.err), bw-4))))
	case p.list == nil:
		say("reading the artifacts…")
	case !p.list.On:
		say("Artifacts are off. Turn them on: /set artifacts.enabled true")
	case len(l) == 0:
		say("No artifacts yet. Ask any agent for a report, a chart or a mockup as an artifact.")
	default:
		var rows, tones [][]string
		for _, a := range l {
			who, where, tone := "-", "-", ""
			if a.Agent != "" {
				who = a.Agent
			}
			if a.Folder != "" {
				where = filepath.Base(a.Folder)
			}
			if a.ID == p.sure {
				tone = "err"
			}
			rows = append(rows, []string{kit.Clean(a.Title), kit.Clean(who), kit.Clean(where), ago(time.Since(a.Updated))})
			tones = append(tones, []string{tone, "muted", "muted", "muted"})
		}
		out = append(out, m.planTable(bw, m.plansBody(), p.sel, []string{"title", "agent", "folder", "changed"}, rows, tones)...)
		foot = keyHints(t, "↑↓", "artifact", "enter", "open in the browser", "x", "delete", "r", "reload", "esc", "close")
		if p.sure != "" {
			foot = t.Fg(t.Err).Render("Delete it? Its link stops working.") + "  " + keyHints(t, "x", "delete", "any other key", "keep it")
		}
	}
	return append(out, row(""), fill(on(t.Overlay), bw, "  "+foot))
}

// artifactsClick opens the row under a left click, as enter does.
func (m chatView) artifactsClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	_, y := boxOrigin(m.height, len(m.artifactsRows()), m.plansWidth(), m.width)
	body := m.plansBody() - 1
	at := msg.Y - y - 4
	j := max(m.arts.sel-body+1, 0) + at
	if at < 0 || at >= body || j >= len(m.shownArtifacts()) {
		return m, nil
	}
	m.arts.sel = j
	return m.artifactsKey(enterKey)
}
