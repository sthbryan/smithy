package daemon

import (
	"context"
	"fmt"
	"slices"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/mcp"
)

// showRan puts a call that a run_code program made in the chat of the session that holds key. The agent's own
// output shows only the program, so `smithy mcp`, which runs it, tells the rest.
func (sv *Server) showRan(_ context.Context, key string, q api.Ran) (string, error) {
	sv.mu.Lock()
	l, err := sv.senderLocked(key)
	id := ""
	if err == nil {
		id = l.s.ID
	}
	sv.mu.Unlock()
	if err != nil {
		return "", err
	}
	server := "smithy"
	if slices.ContainsFunc(mcp.AppsTools(nil), func(t mcp.Tool) bool { return t.Name == q.Name }) {
		server = agents.AppsServer
	} else if !slices.Contains(mcp.BuiltinNames(), q.Name) {
		return "", fmt.Errorf("%w: %q is not a tool of smithy", errBusDenied, q.Name)
	}
	(&emitter{sv: sv, id: id}).Tool(ToolEvent{ID: q.ID, Name: "mcp__" + server + "__" + q.Name, Args: q.Args, Output: q.Output, IsError: q.IsError})
	return "", nil
}
