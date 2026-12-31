package artifact

import (
	"bytes"
	"strings"
	"testing"
)

func TestCommand(t *testing.T) {
	home(t)
	link := func(p string) string { return "http://127.0.0.1:1" + p }
	var opened string
	open := func(p string) (string, error) { opened = p; return "http://127.0.0.1:1" + p, nil }
	run := func(in string, args ...string) (string, string, int) {
		var o, e bytes.Buffer
		rc := Main(args, Page{Agent: "codex"}, link, open, strings.NewReader(in), &o, &e)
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
	b, _, err := Publish(Page{HTML: "last"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, rc = run("", "open"); rc != 0 || opened != b.Path {
		t.Fatalf("open shows the last one: %d %q", rc, opened)
	}
	if _, _, rc = run("", "open", l[0].ID); rc != 0 || opened != l[0].Path {
		t.Fatalf("open by id: %d %q", rc, opened)
	}
	if _, _, rc = run("", "open", "nope"); rc != 1 {
		t.Fatalf("open what is not there: %d", rc)
	}
	if err := Remove(Page{ID: b.ID}); err != nil {
		t.Fatal(err)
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
	if out, e, rc := run("x", "add", "-"); rc != 0 || out != "" || !strings.Contains(e, "smithy artifact open ") {
		t.Errorf("no daemon: %d %q %q", rc, out, e)
	}
}
