package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

type fakeBus struct{ calls []string }

func (f *fakeBus) Send(_ context.Context, to, _, text string) (any, error) {
	f.calls = append(f.calls, "send "+to+" "+text)
	return map[string]string{"to": to}, nil
}
func (f *fakeBus) Inbox(_ context.Context, since int64) (any, error) {
	if since < 0 {
		return nil, errors.New("bad")
	}
	f.calls = append(f.calls, "inbox")
	return []string{"m"}, nil
}
func (f *fakeBus) Start(_ context.Context, q api.BusStartReq) (any, error) {
	f.calls = append(f.calls, "start "+q.Agent+" "+q.Dir+" "+q.Message)
	return map[string]string{"id": "s-2"}, nil
}

func (f *fakeBus) Talks(_ context.Context, q api.TalksReq) (string, error) {
	return q.Action + " " + q.Session, nil
}

func TestBusTools(t *testing.T) {
	t.Parallel()
	fb := &fakeBus{}
	tools := map[string]Tool{}
	for _, tl := range BusTools("s-1", func() (Bus, error) { return fb, nil }) {
		tools[tl.Name] = tl
	}
	for _, n := range []string{"sessions", "send", "inbox", "start_session"} {
		if _, ok := tools[n]; !ok {
			t.Fatalf("missing %s: %v", n, tools)
		}
	}
	ctx := context.Background()
	if out, err := tools["send"].Call(ctx, Args{"to": "parent", "text": "done"}); err != nil || !strings.Contains(out, "parent") {
		t.Fatal(out, err)
	}
	if _, err := tools["send"].Call(ctx, Args{"to": "../x", "text": "done"}); err == nil {
		t.Error("to must be parent, a session id or a bot")
	}
	if out, err := tools["send"].Call(ctx, Args{"to": "reviewer", "text": "look"}); err != nil || !strings.Contains(out, "reviewer") {
		t.Error("a bot is written to by name", out, err)
	}
	if out, err := tools["sessions"].Call(ctx, Args{"action": "read", "session": "s-2"}); err != nil || out != "read s-2" {
		t.Error(out, err)
	}
	if _, err := tools["send"].Call(ctx, Args{"to": "parent"}); err == nil {
		t.Error("text is required")
	}
	if out, err := tools["inbox"].Call(ctx, Args{}); err != nil || !strings.Contains(out, "m") {
		t.Fatal(out, err)
	}
	if out, err := tools["start_session"].Call(ctx, Args{"message": "build"}); err != nil || !strings.Contains(out, "s-2") {
		t.Fatal(out, err)
	}
	if fb.calls[0] != "send parent done" || fb.calls[3] != "start   build" {
		t.Fatalf("%q", fb.calls)
	}
	down := BusTools("s-1", func() (Bus, error) { return nil, errors.New("no smithy daemon is running") })
	if _, err := down[1].Call(ctx, Args{"to": "parent", "text": "x"}); err == nil || !strings.Contains(err.Error(), "daemon") {
		t.Fatalf("no daemon: %v", err)
	}
}
