package chat

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

// TestInputsKeepTheirScreens walks every input of the chat (composer, split, side thread, queue
// editor, commands, theme, resize) in both themes and compares a few of its frames, colours
// included, with testdata/inputs.golden. SMITHY_FRAMES=file writes all of them, to compare two
// versions of the code.
func TestInputsKeepTheirScreens(t *testing.T) {
	defer func(was string) { keysOf = was }(keysOf)
	keysOf = "linux" // the same frames wherever the test runs
	type shot struct{ name, frame string }
	var all []shot
	// The loader of a running turn picks its word and motion by the time it began.
	loader := regexp.MustCompile(`[a-z]ing\b.* -?\d+\.\ds`)
	keep := func(name string, m chatView) {
		m.clock = newChatScene().clock
		rows := strings.Split(m.View().Content, "\n")
		for i, r := range rows {
			if loader.MatchString(ansi.Strip(r)) {
				rows[i] = "(running)"
			}
		}
		all = append(all, shot{name, strings.Join(rows, "\n")})
	}
	ctrl := func(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl} }
	alt := func(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Mod: tea.ModAlt} }
	typed := func(name string, m chatView, s string) chatView {
		for i, r := range s {
			m = chatStep(m, ckey(string(r)))
			keep(name+" "+s[:i+1], m)
		}
		return m
	}
	press := func(name string, m chatView, keys ...tea.KeyPressMsg) chatView {
		for _, k := range keys {
			m = cpress(m, k)
			keep(name+" "+k.String(), m)
		}
		return m
	}
	for _, dark := range []bool{true, false} {
		mode := map[bool]string{true: "dark ", false: "light "}[dark]
		look := func(m chatView) chatView {
			return m.retheme(kit.NewTheme(dark, colorprofile.TrueColor, true))
		}
		m := look(newChatScene())
		m.pending = nil
		keep(mode+"scene", m)
		m = typed(mode+"composer", m, "hello wide 世界 words that go on until the row has to wrap onto a second one, and then a third one")
		m = press(mode+"composer", m, tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift})
		m = typed(mode+"second line", m, "ab")
		m = press(mode+"edit", m, ckey("up"), ckey("left"), ckey("backspace"), ctrl('a'), ctrl('e'), ctrl('w'), ctrl('u'))
		m = chatStep(m, tea.PasteMsg{Content: strings.Repeat("pasted line\n", 14)})
		keep(mode+"paste", m)
		m = chatStep(m, tea.WindowSizeMsg{Width: 60, Height: 24})
		keep(mode+"narrow", m)
		m = chatStep(m, tea.WindowSizeMsg{Width: 120, Height: 40})
		keep(mode+"wide", m)
		m.input.SetValue("")
		m = typed(mode+"slash", m, "/effort ")
		m = press(mode+"slash", m, ckey("esc"), ckey("esc"))
		m = m.retheme(kit.NewTheme(!dark, colorprofile.TrueColor, true))
		keep(mode+"other theme", m)

		s := look(splitChat(t, 180))
		s = typed(mode+"split left", s, "for a")
		s = press(mode+"split", s, alt('2'))
		s = typed(mode+"split right", s, "for b")
		press(mode+"split", s, alt('1'), ctrl('x'))

		_, b := btwScene()
		b = look(b)
		b.width = 180
		b = btwAsk(b, "what is it doing?")
		b = press(mode+"side thread", b, alt('2'))
		b = typed(mode+"side thread", b, "more on that")
		b = press(mode+"side thread", b, ckey("enter"), ckey("esc"))

		_, _, q := sessionScene()
		q = look(q)
		q.meta("s-1", api.Session{ID: "s-1", Agent: "claude", Status: "working"})
		q = press(mode+"queue", typeIn(q, "first"), ckey("enter"))
		q = press(mode+"queue", typeIn(q, "/queue"), ckey("enter"), ckey("enter"))
		q = typed(mode+"queue editor", q, " edited")
		press(mode+"queue editor", q, ckey("enter"), ckey("esc"))
	}
	if f := os.Getenv("SMITHY_FRAMES"); f != "" {
		var out strings.Builder
		for _, s := range all {
			out.WriteString("== " + s.name + "\n" + s.frame + "\n")
		}
		write(t, f, out.String())
	}
	shown := []string{"edit up", "split right for b", "side thread more on that", "queue editor  edited"}
	var out strings.Builder
	for _, s := range all {
		if _, name, _ := strings.Cut(s.name, " "); slices.Contains(shown, name) {
			out.WriteString("== " + s.name + "\n" + s.frame + "\n")
		}
	}
	file := filepath.Join("testdata", "inputs.golden")
	if *update {
		write(t, file, out.String())
		return
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != string(want) {
		t.Errorf("%s differs (-update rewrites it); now:\n%s", file, ansi.Strip(out.String()))
	}
}
