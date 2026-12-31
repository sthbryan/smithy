package daemon

import (
	"cmp"
	"fmt"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
)

// webChannel is the channel of a conversation with a bot held in smithy itself instead of a chat app. A
// routine asked for there answers in a conversation of its own, listed with the bot's others.
const webChannel = "web"

// StartBot starts a conversation with the bot name in dir ("" for the default project).
func (sv *Server) StartBot(name, dir, msg, by string) (Session, error) {
	return sv.startBotOn("", name, "", "", "", dir, msg, by)
}

// startBotOn is StartBot on another agent, model and effort than the bot's own, for this conversation only
// ("" for agent keeps all three as the bot has them).
func (sv *Server) startBotOn(round, name, on, onModel, onEffort, dir, msg, by string) (Session, error) {
	b, err := bots.Load(name)
	if err != nil {
		return Session{}, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	agent, model, effort, err := botModel(b)
	if err != nil {
		return Session{}, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	if on != "" {
		agent, model, effort = on, onModel, onEffort
	}
	return sv.newSessionIn(seat{bot: b.Name, channel: webChannel, round: round}, "", agent, model, effort, dir, msg, by, chatInstructions(b, ""))
}

// runsOn is what a new conversation with the bot starts on, with the default of the settings filled in; all
// "" when the bot cannot say.
func (sv *Server) runsOn(name string) (agent, model, effort string) {
	b, err := bots.Load(name)
	if err != nil {
		return "", "", ""
	}
	if agent, model, effort, err = botModel(b); err != nil {
		return "", "", ""
	}
	if agent == "" {
		var usual string
		agent, usual, _, _ = sv.botDefaults()
		model = cmp.Or(model, usual)
	}
	return agent, model, effort
}
