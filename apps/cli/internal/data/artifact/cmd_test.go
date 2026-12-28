package artifact

import (
	"bytes"
	"strings"
	"testing"
)

func TestCommand(t *testing.T) {
	home(t)
	link := func(p string) string { return "http://127.0.0.1:1" + p }
	run := func(in string, args ...string) (string, string, int) {
		var o, e bytes.Buffer
		rc := Main(args, Page{Agent: "codex"}, link, strings.NewReader(in), &o, &e)
		return o.String(), e.String(), rc
	}
	out, _, rc := run("<p>hi", "add", "-", "--title", "One")
	l := List()
	if rc != 0 || len(l) != 1 || out != link(l[0].Path)+"\n" || l[0].Title != "One" || l[0].Agent != "codex" {
		t.Fatalf("add: %d %q %+v", rc, out, l)
	}
	if out, _, rc = run("<p>v2", "add", "-", "--id="+l[0].ID); rc != 0 || out != link(l[0].Path)+"\n" || len(List()) != 1 {
		t.Fatalf("again: %d %q", rc, out)
	}
	if out, _, rc = run("", "list"); rc != 0 || !strings.Contains(out, link(l[0].Path)) || !strings.Contains(out, "One") {
		t.Fatalf("list: %d %q", rc, out)
	}
	if _, _, rc = run("", "rm", l[0].ID); rc != 0 || len(List()) != 0 {
		t.Fatalf("rm: %d", rc)
	}
	for _, bad := range [][]string{{}, {"add"}, {"add", "-", "--id"}, {"rm"}, {"what"}} {
		if _, _, rc := run("", bad...); rc != 2 {
			t.Errorf("%v: %d", bad, rc)
		}
	}
	link = func(string) string { return "" }
	if out, e, rc := run("x", "add", "-"); rc != 0 || out != "" || !strings.Contains(e, "smithy daemon --bg") {
		t.Errorf("no daemon: %d %q %q", rc, out, e)
	}
}
