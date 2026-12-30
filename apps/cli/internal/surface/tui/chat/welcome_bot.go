package chat

import (
	"cmp"
	"context"
	"math/rand/v2"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// This file is the welcome's bot step: the name of the first bot of a new install, who speaks from then on.

// botNames are names to propose for a first bot, as the web does (apps/web/src/lib/bots.ts).
var botNames = strings.Fields("atlas nova milo juno iris otto luna pixel hugo cleo argo vera")

func proposedBot() string { return botNames[rand.IntN(len(botNames))] } // #nosec G404 -- a suggestion, not a secret

// botFileAPI writes and deletes a bot's file; *api.Client is one.
type botFileAPI interface {
	SaveBotFile(ctx context.Context, name string, e api.BotEdit) (api.BotList, error)
	RemoveBotFile(ctx context.Context, name string) (api.BotList, error)
}

type welcomeBotMsg struct {
	name string
	l    api.BotList
	gone bool // the one before it is deleted
	err  error
}

// mainBot is the bot that answers where none is named.
func (m chatView) mainBot() string {
	if m.bots.l != nil && m.bots.l.Main != "" {
		return m.bots.l.Main
	}
	return bots.Default
}

// speaker is the bot that says the walk's words, "" while the first one is still to be made.
func (m chatView) speaker() string {
	v := m.walk
	if v.made == "" && v.at <= slices.Index(v.steps, "bot") {
		return ""
	}
	return cmp.Or(v.made, m.mainBot())
}

// saveFirstBot makes the bot with the name that was typed, or the one proposed.
func (m chatView) saveFirstBot() (chatView, tea.Cmd) {
	v := &m.walk
	c, ok := m.flows.(botFileAPI)
	name := strings.Trim(cmp.Or(v.bot, v.idea), "-_")
	switch {
	case v.busy == "bot":
		return m, nil
	case !ok || m.bots.l == nil || len(m.bots.l.Starts) == 0:
		v.note = "Still reading the bots. Try again in a moment."
		return m, nil
	case name == "":
		v.note = "Give it a name."
		return m, nil
	case name == v.made:
		return m.welcomeGo(1)
	}
	v.busy, v.note = "bot", ""
	text, made := m.bots.l.Starts[0].Text, v.made
	return m, func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		if made != "" { // back here with another name: it is the same bot
			if _, err := c.RemoveBotFile(ctx, made); err != nil {
				return welcomeBotMsg{err: err}
			}
		}
		l, err := c.SaveBotFile(ctx, name, api.BotEdit{Text: text})
		return welcomeBotMsg{name: name, l: l, gone: made != "", err: err}
	}
}

func (m chatView) firstBotSaved(msg welcomeBotMsg) (chatView, tea.Cmd) {
	v := &m.walk
	v.busy = ""
	if msg.err != nil {
		v.note = msg.err.Error()
		if msg.gone {
			v.made = ""
		}
		return m, m.loadBots()
	}
	m.bots.l, v.made, v.bot = &msg.l, msg.name, msg.name
	return m.welcomeGo(1)
}

var noAccents = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ä", "a", "ã", "a", "å", "a", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ó", "o", "ò", "o", "ô", "o", "ö", "o", "õ", "o", "ú", "u", "ù", "u", "û", "u", "ü", "u", "ñ", "n", "ç", "c")

// botNameOf is the name of a bot from what was typed: small letters, digits, hyphens and underscores.
func botNameOf(typed string) string {
	s := strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		}
		return -1
	}, noAccents.Replace(strings.ToLower(typed)))
	s = strings.TrimLeft(s, "-_")
	return s[:min(len(s), 32)]
}
