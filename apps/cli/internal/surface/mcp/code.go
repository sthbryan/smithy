package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"slices"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/codemode"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

// inPrograms are the tools a run_code program may call, when the run has them: those that read, and those that
// change one thing at a time and answer at once. Left out are the ones that wait for somebody or for other work
// (ask, await), start work whose result comes later as a message (task_run, spawn, send, bot, wake) or change what
// the conversation or smithy does (merge, model, mode, config_set): each of those is a step to take on its own.
// apps_run and secret_call may ask a person too, and stay: chains of them are what programs are best at.
var inPrograms = []string{
	"search", "sessions", "inbox", "task_output", "get", "time", "config_get",
	"memory_search", "memory_add", "memory_update", "memory_forget",
	"board_list", "board_show", "board_claim", "board_set", "issue", "artifact",
	"secret_call", "apps_search", "apps_run",
}

// CodeTool is run_code over those of tools that make sense in a program. A call goes through the same checks as
// one made directly: the tool's own, and the user's switches, read each time. ran hears of every call that was
// made. False when no tool is left to call.
func CodeTool(tools []Tool, ran func(apiloop.ToolCall, apiloop.ToolResult)) (Tool, bool) {
	in := APITools(slices.DeleteFunc(slices.Clone(tools), func(t Tool) bool { return !slices.Contains(inPrograms, t.Name) }))
	if len(in.Specs()) == 0 {
		return Tool{}, false
	}
	w := codemode.Wrap(in, codemode.Limits{})
	specs := w.Specs()
	about := specs[len(specs)-1].Description
	if _, ok := in.find("apps_run"); ok {
		about += "An app's action: find it and its arguments with apps_search first, on its own, then run it here as often as you need."
	}
	return Tool{Name: codemode.ToolName, Description: about, Schema: Object(map[string]any{"code": Str("the program")}, "code"),
		Call: func(ctx context.Context, a Args) (string, error) {
			code, err := a.String("code", 256<<10, true)
			if err != nil {
				return "", err
			}
			b := make([]byte, 4)
			_, _ = rand.Read(b)
			args, _ := json.Marshal(map[string]string{"code": code})
			return w.Call(apiloop.WithSink(ctx, calls(ran)), apiloop.ToolCall{ID: "run-" + hex.EncodeToString(b), Name: codemode.ToolName, Args: args})
		}}, true
}

// calls is a sink that only hears of the calls.
type calls func(apiloop.ToolCall, apiloop.ToolResult)

func (f calls) Tool(c apiloop.ToolCall, r apiloop.ToolResult) { f(c, r) }
func (calls) Text(string)                                     {}
func (calls) Permission(apiloop.ToolCall, bool, string)       {}
func (calls) Usage(usage.Usage)                               {}
