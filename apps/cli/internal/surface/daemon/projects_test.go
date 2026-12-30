package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/x/fsx"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

func okRun(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) { return "ok", nil }

func projects(t *testing.T, u string) ProjectList {
	t.Helper()
	res := do(t, "GET", u+"/v1/projects", "", auth)
	var l ProjectList
	if err := json.NewDecoder(res.Body).Decode(&l); err != nil || res.StatusCode != 200 {
		t.Fatalf("list: %d %v", res.StatusCode, err)
	}
	return l
}

func TestProjectsAddDefaultRemove(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	ra, _ := filepath.EvalSymlinks(a)
	rb, _ := filepath.EvalSymlinks(b)
	_, u, _ := sessionTest(t, okRun)
	if l := projects(t, u); len(l.Projects) != 0 || l.Default != "" {
		t.Fatalf("fresh: %+v", l)
	}
	if code, m := post(t, u+"/v1/projects", `{"dir":"`+a+`"}`); code != 200 {
		t.Fatalf("add a: %d %v", code, m)
	}
	if code, m := post(t, u+"/v1/projects", `{"dir":"`+b+`","default":true}`); code != 200 {
		t.Fatalf("add b: %d %v", code, m)
	}
	post(t, u+"/v1/projects", `{"dir":"`+a+`"}`)
	l := projects(t, u)
	if len(l.Projects) != 2 || l.Projects[0].Dir != ra || l.Projects[1].Dir != rb || l.Default != rb {
		t.Fatalf("after adds: %+v", l)
	}
	if l.Projects[0].Name != filepath.Base(ra) {
		t.Errorf("name: %q", l.Projects[0].Name)
	}
	if code, _ := post(t, u+"/v1/projects", `{"dir":"relative/x"}`); code != 400 {
		t.Errorf("relative dir: %d, want 400", code)
	}
	hdr := map[string]string{"Authorization": auth["Authorization"], "Content-Type": "application/json"}
	res := do(t, "DELETE", u+"/v1/projects", `{"dir":"`+b+`"}`, hdr)
	if res.StatusCode != 200 {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	if l := projects(t, u); len(l.Projects) != 1 || l.Default != "" {
		t.Errorf("after delete: %+v", l)
	}
}

func TestProjectsSurviveRestart(t *testing.T) {
	a := t.TempDir()
	ra, _ := filepath.EvalSymlinks(a)
	_, u, _ := sessionTest(t, okRun)
	h := os.Getenv("SMITHY_HOME")
	post(t, u+"/v1/projects", `{"dir":"`+a+`","default":true}`)
	_, u2, _ := sessionTest(t, okRun)
	t.Setenv("SMITHY_HOME", h)
	if l := projects(t, u2); len(l.Projects) != 1 || l.Default != ra {
		t.Errorf("reloaded: %+v", l)
	}
}

func TestSessionWithoutDirStartsInDefaultProject(t *testing.T) {
	a := t.TempDir()
	ra, _ := filepath.EvalSymlinks(a)
	_, u, _ := sessionTest(t, okRun)
	if code, _ := post(t, u+"/v1/sessions", `{"agent":"claude"}`); code != 400 {
		t.Errorf("no dir, no default: %d, want 400", code)
	}
	post(t, u+"/v1/projects", `{"dir":"`+a+`","default":true}`)
	code, m := post(t, u+"/v1/sessions", `{"agent":"claude"}`)
	if code != 201 && code != 200 {
		t.Fatalf("start: %d %v", code, m)
	}
	if m["dir"] != ra {
		t.Errorf("dir: %v, want %s", m["dir"], ra)
	}
}

func TestBrowseFolders(t *testing.T) {
	root := t.TempDir()
	rr, _ := filepath.EvalSymlinks(root)
	for _, d := range []string{"b", "a", ".hidden"} {
		os.Mkdir(filepath.Join(root, d), 0o755)
	}
	os.WriteFile(filepath.Join(root, "file.txt"), []byte("x"), 0o644)
	_, u, _ := sessionTest(t, okRun)
	res := do(t, "GET", u+"/v1/fs?dir="+url.QueryEscape(root), "", auth)
	var l DirList
	json.NewDecoder(res.Body).Decode(&l)
	if res.StatusCode != 200 || l.Dir != rr || l.Parent != filepath.Dir(rr) || len(l.Dirs) != 2 || l.Dirs[0] != "a" || l.Dirs[1] != "b" {
		t.Errorf("browse: %d %+v", res.StatusCode, l)
	}
	if res := do(t, "GET", u+"/v1/fs?dir="+url.QueryEscape(filepath.Join(root, "file.txt")), "", auth); res.StatusCode != 400 {
		t.Errorf("file: %d, want 400", res.StatusCode)
	}
	res = do(t, "GET", u+"/v1/fs", "", auth)
	json.NewDecoder(res.Body).Decode(&l)
	if res.StatusCode != 200 || l.Dir == "" {
		t.Errorf("home: %d %+v", res.StatusCode, l)
	}
}

func TestClientProjects(t *testing.T) {
	a := t.TempDir()
	ra, _ := filepath.EvalSymlinks(a)
	_, u, _ := sessionTest(t, okRun)
	c := &Client{Base: u, Token: testToken}
	ctx := context.Background()
	if l, err := c.AddProject(ctx, a, true); err != nil || l.Default != ra {
		t.Fatalf("add: %+v %v", l, err)
	}
	if l, err := c.Projects(ctx); err != nil || len(l.Projects) != 1 {
		t.Fatalf("list: %+v %v", l, err)
	}
	if l, err := c.ListDirs(ctx, filepath.Dir(ra)); err != nil || !slices.Contains(l.Dirs, filepath.Base(ra)) {
		t.Errorf("dirs: %+v %v", l, err)
	}
	if l, err := c.RemoveProject(ctx, a); err != nil || len(l.Projects) != 0 {
		t.Errorf("remove: %+v %v", l, err)
	}
}

// A new project is one folder with one name, made inside one that is there and ready to work in.
func TestNewProjectMakesOneFolder(t *testing.T) {
	root := t.TempDir()
	rr, _ := filepath.EvalSymlinks(root)
	t.Setenv("HOME", root)
	_, u, _ := sessionTest(t, okRun)
	c := &Client{Base: u, Token: testToken}
	ctx := context.Background()
	l, err := c.NewProject(ctx, root, " holiday photos ", true)
	want := filepath.Join(rr, "holiday photos")
	if err != nil || l.Added != want || l.Default != want || len(l.Projects) != 1 || l.Projects[0].Name != "holiday photos" {
		t.Fatalf("new: %+v %v", l, err)
	}
	if _, _, _, files, ok := gitChanges(want); !ok || files != 0 {
		t.Errorf("a new folder starts at a commit with nothing changed: ok %v, %d files", ok, files)
	}
	os.WriteFile(filepath.Join(want, "a.txt"), []byte("mine"), 0o644)
	var fe *api.FieldError
	if _, err = c.NewProject(ctx, root, "holiday photos", false); !errors.As(err, &fe) || fe.Dir != want || fe.Msg != "There is already a folder named holiday photos here." {
		t.Errorf("the same name again: %+v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(want, "a.txt")); string(b) != "mine" {
		t.Errorf("what was there changed: %q", b)
	}
	if code, m := post(t, u+"/v1/projects", `{"in":"`+root+`","new":"holiday photos"}`); code != 409 || m["dir"] != want {
		t.Errorf("taken: %d %v, want 409 and the folder", code, m)
	}
	os.WriteFile(filepath.Join(root, "notes"), nil, 0o644)
	if code, m := post(t, u+"/v1/projects", `{"in":"`+root+`","new":"notes"}`); code != 400 || m["dir"] != nil {
		t.Errorf("a file has the name: %d %v", code, m)
	}
	os.Symlink(filepath.Join(root, "nowhere"), filepath.Join(root, "link"))
	if code, _ := post(t, u+"/v1/projects", `{"in":"`+root+`","new":"link"}`); code != 400 || fsx.Exists(filepath.Join(root, "nowhere")) {
		t.Errorf("a link that leads nowhere: %d", code)
	}
	if code, _ := post(t, u+"/v1/projects", `{"in":"`+filepath.Join(root, "no", "such")+`","new":"x"}`); code != 400 || fsx.Exists(filepath.Join(root, "no")) {
		t.Errorf("folders above it are never made: %d", code)
	}
}

func TestNewProjectRefusesTheName(t *testing.T) {
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "in"), 0o755)
	_, u, _ := sessionTest(t, okRun)
	for _, name := range []string{
		"", "  ", ".", "..", ".ssh", "a/b", "../b", "in/b", `a\b`, "a:b", "a*", "what?", `"a"`, "<a>", "a|b", "a.",
		"a\x00b", "a\nb", "a\x7f", "a\u202eb", "a\u2028b", "CON", "con.txt", "nul", "Com1", "LPT9.a", "aux .b",
		strings.Repeat("a", 61),
	} {
		b, _ := json.Marshal(map[string]string{"in": filepath.Join(root, "in"), "new": name})
		code, m := post(t, u+"/v1/projects", string(b))
		if code != 400 || m["field"] != "name" || m["error"] == "" {
			t.Errorf("%q: %d %v, want 400 about the name", name, code, m)
		}
	}
	for _, d := range []string{root, filepath.Join(root, "in")} {
		if es, _ := os.ReadDir(d); len(es) > 1 || d != root && len(es) > 0 {
			t.Errorf("a refused name left something in %s: %v", d, es)
		}
	}
	for _, name := range []string{"Año 2026", "写真", "console", "com", "a.b", strings.Repeat("é", 60), "👩‍💻"} {
		if why := badName(name); why != "" {
			t.Errorf("%q: %s", name, why)
		}
	}
}

// The same people who may add a project may make one: nobody without a token, no read-only device, no
// other site.
func TestNewProjectAsksWhoYouAre(t *testing.T) {
	root := t.TempDir()
	sv, u, _ := sessionTest(t, okRun)
	body := `{"in":"` + root + `","new":"x"}`
	dev := func(scope string) map[string]string {
		tok, _ := pairDevice(t, sv, "phone-"+scope, scope)
		return bearer(tok)
	}
	with := func(k, v string) map[string]string {
		return map[string]string{"Authorization": auth["Authorization"], k: v}
	}
	for name, c := range map[string]struct {
		h    map[string]string
		want int
	}{
		"no token":     {nil, 401},
		"read-only":    {dev(ScopeRO), 403},
		"another site": {with("Origin", "https://evil.example"), 403},
		"a form":       {with("Content-Type", "text/plain"), 415},
	} {
		if res := do(t, "POST", u+"/v1/projects", body, c.h); res.StatusCode != c.want {
			t.Errorf("%s: %d, want %d", name, res.StatusCode, c.want)
		}
	}
	if fsx.Exists(filepath.Join(root, "x")) {
		t.Fatal("a refused request made the folder")
	}
	if res := do(t, "POST", u+"/v1/projects", body, dev(ScopeRW)); res.StatusCode != 200 || !fsx.IsDir(filepath.Join(root, "x")) {
		t.Errorf("a paired device: %d", res.StatusCode)
	}
}

// Inside a repository a new folder is part of it; one that is only the home folder's does not count.
func TestNewProjectInsideARepository(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	testkit.Git(t, home, "init", "-q")
	code := filepath.Join(home, "code")
	os.Mkdir(code, 0o755)
	testkit.Git(t, code, "init", "-q")
	for dir, own := range map[string]bool{home: true, code: false} {
		l, err := NewProject(dir, "new", false)
		if err != nil {
			t.Fatal(err)
		}
		if got := fsx.Exists(filepath.Join(l.Added, ".git")); got != own {
			t.Errorf("in %s: its own repository %v, want %v", dir, got, own)
		}
	}
}

func TestBrowseSaysWhatIsTooWide(t *testing.T) {
	home := filepath.Join(t.TempDir(), "me")
	os.MkdirAll(filepath.Join(home, "code"), 0o755)
	t.Setenv("HOME", home)
	for dir, want := range map[string]bool{"": true, filepath.Dir(home): true, "/": true, filepath.Join(home, "code"): false} {
		if l, err := ListDirs(dir); err != nil || l.Wide != want {
			t.Errorf("%q: wide %v, want %v (%v)", dir, l.Wide, want, err)
		}
	}
}

// In a new project every file is new: what a session made shows in its changes.
func TestTheDiffHasTheNewFiles(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	sv, _, _ := sessionTest(t, okRun)
	l, err := NewProject(root, "garden", false)
	if err != nil {
		t.Fatal(err)
	}
	x, err := sv.StartSession("claude", l.Added, "", "me")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(l.Added, ".gitignore"), []byte("*.log\n"), 0o644)
	os.WriteFile(filepath.Join(l.Added, "a:b *.txt"), []byte("roses\n"), 0o644)
	os.WriteFile(filepath.Join(l.Added, "x.log"), []byte("noise\n"), 0o644)
	other := filepath.Join(l.Added, "other") // a repository of its own is not this one's change
	os.Mkdir(other, 0o755)
	testkit.Git(t, other, "init", "-q")
	testkit.Git(t, other, "commit", "-q", "--allow-empty", "-m", "x")
	before := testkit.Git(t, l.Added, "status", "--porcelain")
	sv.emitDiff(x.ID, l.Added)
	var patch string
	es, _ := sv.st.Since(0)
	for _, e := range es {
		if e.Kind == KindSessionDiff {
			patch += string(e.Data)
		}
	}
	for s, want := range map[string]bool{"+roses": true, ".gitignore": true, "noise": false, "Subproject": false} {
		if strings.Contains(patch, s) != want {
			t.Errorf("%q in the diff: %v, want %v\n%s", s, !want, want, patch)
		}
	}
	if after := testkit.Git(t, l.Added, "status", "--porcelain"); after != before {
		t.Errorf("reading the diff changed the index:\n%s\n%s", before, after)
	}
}
