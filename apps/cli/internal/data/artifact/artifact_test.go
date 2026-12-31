package artifact

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func home(t *testing.T) {
	t.Helper()
	d := t.TempDir()
	t.Setenv("SMITHY_HOME", d)
	t.Setenv("SMITHY_CONFIG", filepath.Join(d, "config.json"))
}

func put(t *testing.T, dir, name, body string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "http://127.0.0.1:4100"+path, nil)
	Serve(w, r)
	return w
}

func TestPublishKeepsTheLink(t *testing.T) {
	home(t)
	a, _, err := Publish(Page{HTML: "<title>Q3 &amp; Q4</title>one", Agent: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	if a.Title != "Q3 & Q4" || a.Agent != "codex" || a.Path != "/a/"+a.ID+"/" {
		t.Fatalf("%+v", a)
	}
	b, _, err := Publish(Page{ID: a.ID, HTML: "two", Title: "New\nname"})
	if err != nil {
		t.Fatal(err)
	}
	if b.ID != a.ID || b.Title != "New name" || b.Agent != "codex" || !b.Created.Equal(a.Created) {
		t.Fatalf("%+v", b)
	}
	if w := get(t, a.Path); w.Code != 200 || w.Body.String() != "two" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if l := List(); len(l) != 1 {
		t.Fatalf("list %+v", l)
	}
	if es, _ := os.ReadDir(Dir()); len(es) != 1 {
		t.Fatalf("leftovers: %v", es)
	}
}

func TestPublishFolderTakesOnlyWhatAPageNeeds(t *testing.T) {
	home(t)
	src, out := t.TempDir(), t.TempDir()
	put(t, src, "index.html", "<script type=module src=js/app.js></script>")
	put(t, src, "js/app.js", "let a = 1")
	put(t, src, ".env", "KEY=1")
	put(t, src, ".git/config", "x")
	put(t, src, "node_modules/x/i.js", "x")
	put(t, src, "run.sh", "x")
	put(t, out, "secret.json", "{}")
	if err := os.Symlink(filepath.Join(out, "secret.json"), filepath.Join(src, "data.json")); err != nil {
		t.Skip(err)
	}
	a, skipped, err := Publish(Page{Source: src})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(skipped)
	if want := []string{".env", ".git/", "data.json", "node_modules/", "run.sh"}; !slices.Equal(skipped, want) {
		t.Fatalf("skipped %v", skipped)
	}
	w := get(t, a.Path+"js/app.js")
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/javascript") || w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	if w := get(t, a.Path+"data.json"); w.Code != 404 {
		t.Fatalf("a link was served: %d", w.Code)
	}
}

func TestPublishRefuses(t *testing.T) {
	home(t)
	d := t.TempDir()
	put(t, d, "a.txt", "x")
	for name, p := range map[string]Page{
		"nothing":     {},
		"both":        {HTML: "x", Source: d},
		"no index":    {Source: d},
		"not a page":  {Source: filepath.Join(d, "a.txt")},
		"missing":     {Source: filepath.Join(d, "no.html")},
		"unknown id":  {HTML: "x", ID: strings.Repeat("a", 26)},
		"id is a way": {HTML: "x", ID: "../../x"},
	} {
		if _, _, err := Publish(p); err == nil {
			t.Errorf("%s: published", name)
		}
	}
	if l := List(); len(l) != 0 {
		t.Fatalf("something was saved: %+v", l)
	}
}

func TestOffServesAndSavesNothing(t *testing.T) {
	home(t)
	a, _, err := Publish(Page{HTML: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if err := config.Set(config.UserFile(), EnabledKey, "false"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Publish(Page{HTML: "y"}); !errors.Is(err, ErrOff) {
		t.Fatalf("published while off: %v", err)
	}
	if w := get(t, a.Path); w.Code != 404 {
		t.Fatalf("served while off: %d", w.Code)
	}
	if len(List()) != 1 {
		t.Fatal("turning it off lost what was saved")
	}
}

func TestServeStaysInsideTheArtifact(t *testing.T) {
	home(t)
	a, _, err := Publish(Page{HTML: "x"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{a.Path + "../artifact.json", a.Path + "..%2fartifact.json", a.Path + "nope.js", "/a/", "/a/../x/", "/a/" + strings.Repeat("b", 26) + "/"} {
		r := httptest.NewRequest("GET", "http://127.0.0.1:4100/", nil)
		r.URL.Path = strings.ReplaceAll(p, "%2f", "/")
		w := httptest.NewRecorder()
		Serve(w, r)
		if w.Code != http.StatusNotFound {
			t.Errorf("%s: %d %s", p, w.Code, w.Body)
		}
	}
	if w := get(t, strings.TrimSuffix(a.Path, "/")); w.Code != 302 || w.Header().Get("Location") != a.Path {
		t.Errorf("no slash: %d %v", w.Code, w.Header())
	}
	if err := Remove(Page{ID: a.ID}); err != nil {
		t.Fatal(err)
	}
	if err := Remove(Page{ID: "../" + a.ID}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("remove outside: %v", err)
	}
}

func TestPolicyIsolatesThePage(t *testing.T) {
	home(t)
	a, _, _ := Publish(Page{HTML: "x"})
	csp := get(t, a.Path).Header().Get("Content-Security-Policy")
	if !strings.HasPrefix(csp, "sandbox ") || strings.Contains(csp, "allow-same-origin") || strings.Contains(csp, "'self'") ||
		!strings.Contains(csp, "connect-src 127.0.0.1:4100"+a.Path+";") {
		t.Fatalf("csp: %s", csp)
	}
	if bad := CSP("x;script-src *", a.ID); strings.Contains(bad, "*") || !strings.Contains(bad, "connect-src 'none'") {
		t.Fatalf("a Host header wrote the policy: %s", bad)
	}
}

func TestTellsWhatHappenedAndToWhichConversation(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	var got []string
	p := Page{HTML: "<title>One</title>", Session: "s-1", Tell: func(session string, e api.ArtifactEvent) {
		got = append(got, session+" "+e.State+" "+e.Title)
	}}
	a, _, err := Publish(p)
	if err != nil {
		t.Fatal(err)
	}
	p.ID, p.Title = a.ID, "Two"
	if _, _, err := Publish(p); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Publish(Page{Tell: p.Tell}); err == nil {
		t.Fatal("nothing to publish, and it did")
	}
	if err := Remove(p); err != nil {
		t.Fatal(err)
	}
	if s := strings.Join(got, "|"); s != "s-1 new One|s-1 changed Two| removed Two" {
		t.Fatalf("told %q", s)
	}
}

func TestIDOf(t *testing.T) {
	id := strings.Repeat("a", 26)
	for _, s := range []string{id, "http://127.0.0.1:7717/a/" + id + "/", "https://box.example.ts.net/#/artifacts/" + id} {
		if IDOf(s) != id {
			t.Errorf("%s names none", s)
		}
	}
	for _, s := range []string{"", "x" + id, "https://example.com/" + id, id + "/../x"} {
		if got := IDOf(s); got != "" {
			t.Errorf("%s names %s", s, got)
		}
	}
}
