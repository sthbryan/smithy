package chat

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

type artifactsFake struct {
	fakeSettings
	l api.ArtifactList
}

func (f *artifactsFake) Artifacts(context.Context) (api.ArtifactList, error) { return f.l, nil }
func (f *artifactsFake) RemoveArtifact(_ context.Context, id string) error {
	f.l.Artifacts = slices.DeleteFunc(slices.Clone(f.l.Artifacts), func(a api.Artifact) bool { return a.ID == id })
	return nil
}

func TestArtifactsListOpensOneInTheBrowserAndDeletesOnTheSecondX(t *testing.T) {
	now := time.Now()
	f := &artifactsFake{l: api.ArtifactList{On: true, Artifacts: []api.Artifact{
		{ID: "one", Title: "Sales report", Agent: "codex", Folder: "/x/shop", Updated: now, Path: "/a/one/"},
		{ID: "two", Title: "Landing mockup", Agent: "opencode", Updated: now.Add(-2 * time.Hour), Path: "/a/two/"},
	}}}
	m := newChatTest(0)
	m.width, m.height, m.cfg, m.url = 120, 36, f, "http://127.0.0.1:7477/"
	var opened string
	m.opener = func(u string) error { opened = u; return nil }
	m = cpress(typeIn(m, "/artifacts"), ckey("enter"))
	for _, s := range []string{"Sales report", "codex", "shop", "Landing mockup", "2h ago", "open in the browser"} {
		if !strings.Contains(screen(m), s) {
			t.Fatalf("no %q:\n%s", s, screen(m))
		}
	}
	m = cpress(cpress(m, ckey("down")), ckey("enter"))
	if opened != "http://127.0.0.1:7477/a/two/" {
		t.Fatalf("opened %q", opened)
	}
	m = cpress(m, ckey("x"))
	if len(f.l.Artifacts) != 2 || !strings.Contains(screen(m), "Delete it?") {
		t.Fatalf("one x must only ask:\n%s", screen(m))
	}
	m = cpress(cpress(m, ckey("up")), ckey("x"))
	if len(f.l.Artifacts) != 2 {
		t.Fatal("another key must cancel the first x")
	}
	m = cpress(m, ckey("x"))
	if len(f.l.Artifacts) != 1 || f.l.Artifacts[0].ID != "two" || strings.Contains(screen(m), "Sales report") {
		t.Fatalf("the second x deletes: %+v\n%s", f.l.Artifacts, screen(m))
	}
	f.l.On = false
	if m = cpress(m, ckey("r")); !strings.Contains(screen(m), "Artifacts are off") || strings.Contains(screen(m), "Landing") {
		t.Fatalf("off:\n%s", screen(m))
	}
}
