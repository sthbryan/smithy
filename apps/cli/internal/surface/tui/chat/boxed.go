package chat

import (
	tea "charm.land/bubbletea/v2"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
)

// boxed keeps a big widget behind a pointer and still behaves as a value: a change is made on a copy,
// so the model's other copies keep what they had. bubbles' widgets carry their whole style sheet
// (a textarea is 15 KB), and chatView, passed by value to hundreds of methods, was 42 KB with
// them: every call copied it, and the stack maps for those frames were 7 MB of the binary.
type boxed[T any] struct{ p *T }

func box[T any](v T) boxed[T] { return boxed[T]{&v} }

// get is the widget to read, never to change.
func (b boxed[T]) get() *T {
	if b.p == nil {
		return new(T)
	}
	return b.p
}

// edit is a fresh copy of the widget to change; b holds it from now on.
func (b *boxed[T]) edit() *T {
	c := *b.get()
	b.p = &c
	return b.p
}

// inputArea is the composer: a boxed textarea.
type inputArea struct{ boxed[textarea.Model] }

func (a inputArea) Value() string          { return a.get().Value() }
func (a inputArea) View() string           { return a.get().View() }
func (a inputArea) Focused() bool          { return a.get().Focused() }
func (a inputArea) Height() int            { return a.get().Height() }
func (a inputArea) Column() int            { return a.get().Column() }
func (a *inputArea) SetValue(s string)     { a.edit().SetValue(s) }
func (a *inputArea) InsertString(s string) { a.edit().InsertString(s) }
func (a *inputArea) CursorEnd()            { a.edit().CursorEnd() }
func (a *inputArea) SetWidth(w int)        { a.edit().SetWidth(w) }
func (a *inputArea) Focus() tea.Cmd        { return a.edit().Focus() }
func (a *inputArea) Blur()                 { a.edit().Blur() }

func (a inputArea) Update(msg tea.Msg) (inputArea, tea.Cmd) {
	in, cmd := a.get().Update(msg)
	return inputArea{box(in)}, cmd
}

// inputLine is a one-line field: a boxed textinput.
type inputLine struct{ boxed[textinput.Model] }

func (l inputLine) Value() string      { return l.get().Value() }
func (l inputLine) View() string       { return l.get().View() }
func (l *inputLine) SetValue(s string) { l.edit().SetValue(s) }
func (l *inputLine) SetWidth(w int)    { l.edit().SetWidth(w) }
func (l *inputLine) Focus() tea.Cmd    { return l.edit().Focus() }
func (l *inputLine) Blur()             { l.edit().Blur() }

func (l inputLine) Update(msg tea.Msg) (inputLine, tea.Cmd) {
	in, cmd := l.get().Update(msg)
	return inputLine{box(in)}, cmd
}
