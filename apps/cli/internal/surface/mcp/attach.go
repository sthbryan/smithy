package mcp

import (
	"context"
	"errors"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// Attacher is what the daemon does for the tool attach, in one daemon session (the key it holds).
type Attacher interface {
	Attach(ctx context.Context, q api.AttachReq) (string, error)
}

// AttachTool keeps something at hand beside the conversation it is called in, and in no other.
func AttachTool(connect func() (Attacher, error)) Tool {
	return Tool{Name: "attach", Description: "Attach something to this conversation, so the person finds it in its Links: a pull request, a repository, a page they will want again, or a file of the project. " +
		"Only what matters to them later, not every link you mention. An artifact you publish here is attached by itself.",
		Schema: Object(map[string]any{
			"what":   Str("an https link, the path of a file in the working folder, or an artifact's id or link"),
			"title":  Str("a short name for it"),
			"remove": map[string]any{"type": "boolean", "description": "true to take it off this conversation; it deletes nothing"},
		}, "what"),
		Call: func(ctx context.Context, a Args) (string, error) {
			var q api.AttachReq
			var err error
			if q.What, err = a.Line("what", 2048, true); err != nil {
				return "", err
			}
			if q.Title, err = a.Line("title", 200, false); err != nil {
				return "", err
			}
			if q.Remove, err = a.Bool("remove"); err != nil {
				return "", err
			}
			c, err := connect()
			if err != nil {
				return "", errors.New("attach needs smithy daemon running (" + err.Error() + ")")
			}
			return c.Attach(ctx, q)
		}}
}
