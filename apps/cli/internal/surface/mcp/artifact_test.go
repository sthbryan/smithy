package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/artifact"
)

func TestArtifactTool(t *testing.T) {
	d := t.TempDir()
	t.Setenv("SMITHY_HOME", filepath.Join(d, "home"))
	t.Setenv("SMITHY_CONFIG", filepath.Join(d, "home", "config.json"))
	work, out, tmp := filepath.Join(d, "work"), filepath.Join(d, "out"), filepath.Join(d, "tmp")
	was := tempRoots
	tempRoots = func() []string { return []string{tmp} }
	defer func() { tempRoots = was }()
	for _, x := range []string{work, out, tmp} {
		if err := os.MkdirAll(x, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(x, "page.html"), []byte("<title>Hi</title>"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := func(p string) string { return "http://127.0.0.1:1" + p }
	tool := ArtifactTool(func() Publisher { return Publisher{Folder: work, Agent: "codex", Session: "s1", Link: link} })
	run := func(a map[string]any) (string, bool) { return call(context.Background(), tool, a) }

	got, bad := run(map[string]any{"path": "page.html"})
	l := artifact.List()
	if bad || len(l) != 1 || l[0].Agent != "codex" || l[0].Session != "s1" || !strings.Contains(got, link(l[0].Path)) {
		t.Fatalf("%v %q %+v", bad, got, l)
	}
	if got, bad = run(map[string]any{"html": "<p>v2", "id": l[0].ID}); bad || !strings.Contains(got, l[0].ID) {
		t.Fatalf("update: %q", got)
	}
	if got, bad = run(map[string]any{"path": filepath.Join(tmp, "page.html")}); bad {
		t.Fatalf("from the temp folder: %q", got)
	}
	if got, bad = run(map[string]any{"path": filepath.Join(out, "page.html")}); !bad {
		t.Fatalf("read outside the folder: %q", got)
	}
	if err := os.Symlink(filepath.Join(out, "page.html"), filepath.Join(work, "link.html")); err == nil {
		if got, bad = run(map[string]any{"path": "link.html"}); !bad {
			t.Fatalf("followed a link outside: %q", got)
		}
	}
	link = func(string) string { return "" }
	if got, _ = run(map[string]any{"html": "x"}); !strings.Contains(got, "smithy artifact open ") {
		t.Fatalf("no daemon: %q", got)
	}
}
