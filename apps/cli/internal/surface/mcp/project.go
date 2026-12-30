package mcp

import (
	"context"
	"errors"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// ProjectTool lets a bot see the projects of this machine and take its conversation to another one.
func ProjectTool(connect func() (Chat, error)) Tool {
	return Tool{Name: "project", Description: "List the projects on this machine, or take this conversation to another one when the person asks for work there. The move counts from their next message, so make it the last thing of your turn and tell the person what it returned.",
		Schema: Object(map[string]any{"name": Str("the project's name or folder, as listed; leave out to list them")}),
		Call: func(ctx context.Context, a Args) (string, error) {
			name, err := a.Line("name", 400, false)
			if err != nil {
				return "", err
			}
			c, err := connect()
			if err != nil {
				return "", errors.New("project needs smithy daemon running (" + err.Error() + ")")
			}
			return c.Project(ctx, api.ProjectReq{Name: name})
		}}
}
