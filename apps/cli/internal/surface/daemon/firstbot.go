package daemon

import (
	"fmt"
	"os"
	"slices"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/person"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
)

// This file is which bots there are. A new install starts with none: the first one a person makes is the main
// one, and the bots that come with smithy are what a bot can start from. An install from before that has no
// bots.main, and nothing changes for it (ADR 0026).

// SettleBots runs once as the daemon starts: a new install gets its bots.main, which tells it from an older
// one from then on.
func (sv *Server) SettleBots() {
	if v, err := config.UserGet(bots.MainKey, ""); err != nil || v != "" || !sv.newHere() {
		return
	}
	if err := config.Set(config.UserFile(), bots.MainKey, bots.Default); err != nil {
		fmt.Fprintln(os.Stderr, "smithy daemon: "+bots.MainKey+": "+err.Error())
	}
}

// newHere reports whether nobody used this install yet, for bots or for anything else.
func (sv *Server) newHere() bool {
	you := person.Load(person.Owner)
	return !you.Asked && you.Name == "" && !sv.worked() && len(bots.Files()) == 0 && len(connect.Read().Channels) == 0 &&
		len(sv.usedBots()) == 0 && !readApps().any()
}

// worked reports whether there is any session or project.
func (sv *Server) worked() bool {
	sv.mu.Lock()
	n := len(sv.sessions)
	sv.mu.Unlock()
	return n > 0 || len(Projects().Projects) > 0
}

// noBotYet reports whether this is a new install whose first bot is still to be made: nobody made one (or it was
// deleted, to make it again), passed the welcome or talked with the one that would answer.
func (sv *Server) noBotYet() bool {
	v, err := config.UserGet(bots.MainKey, "")
	return err == nil && v != "" && bots.Main() == bots.Default && !person.Load(person.Owner).Asked && len(bots.Files()) == 0 &&
		len(connect.Read().Channels) == 0 && len(sv.usedBots()) == 0
}

// usedBots are the bots that a conversation, a channel or a routine names.
func (sv *Server) usedBots() map[string]bool {
	used := map[string]bool{}
	sv.mu.Lock()
	for _, l := range sv.sessions {
		used[l.s.Bot] = true
	}
	sv.mu.Unlock()
	for _, c := range connect.Read().Channels {
		used[c.As] = true
	}
	if sv.Workflows != nil {
		l, _ := sv.Workflows.Store.Tasks()
		for _, t := range l {
			if t.Task != nil {
				used[t.Task.Bot] = true
			}
		}
	}
	delete(used, "")
	return used
}

// botNames are the bots there are: bots.Names, and the ones that come with smithy that something here uses.
func (sv *Server) botNames() []string {
	if sv.noBotYet() {
		return nil
	}
	out := bots.Names()
	used := sv.usedBots()
	for _, n := range bots.Shipped() {
		if used[n] && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out[1:])
	return out
}

// keepBot writes the file of a bot. The first one of a new install is its main bot.
func (sv *Server) keepBot(name, text string) error {
	first := sv.noBotYet()
	if err := bots.Save(name, text); err != nil {
		return err
	}
	defer sv.botMoved(name)
	if !first {
		return nil
	}
	return config.Set(config.UserFile(), bots.MainKey, name)
}
