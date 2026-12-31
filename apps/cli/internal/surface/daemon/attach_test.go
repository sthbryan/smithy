package daemon

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/artifact"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
)

// talkIn is a finished session in dir on a daemon whose store is where another process looks for it.
func talkIn(t *testing.T, dir string) (*Server, string, string) {
	t.Helper()
	t.Setenv("SMITHY_HOME", t.TempDir())
	sv, hs := newTest(t, store.DefaultPath())
	sv.Runners = func(string, string, string, string) (Runner, error) {
		return &fakeRunner{fn: func(context.Context, string, []Exchange, Emit) (string, error) { return "ok", nil }}, nil
	}
	_, m := post(t, hs.URL+"/v1/sessions", `{"agent":"claude","dir":"`+dir+`","message":"go"}`)
	id, _ := m["id"].(string)
	waitStatus(t, sv, id, StatusDone)
	return sv, hs.URL, id
}

func artifactTitles(l SessionLinks) string {
	var out []string
	for _, a := range l.Artifacts {
		out = append(out, a.Title)
	}
	return strings.Join(out, ", ")
}

func TestAnArtifactOfAnotherProcessShowsInItsConversation(t *testing.T) {
	sv, u, id := talkIn(t, t.TempDir())
	inbox := &connect.Hub{Conns: []connect.Connector{sv.Inbox()}, Kinds: inboxKinds, File: filepath.Join(t.TempDir(), "hub.json")}
	hear := func() []store.Notice {
		t.Helper()
		if err := sv.PickUp(); err != nil {
			t.Fatal(err)
		}
		if err := sv.NotesOnce(context.Background(), inbox); err != nil {
			t.Fatal(err)
		}
		return notices(t, u, bearer(testToken)).Notices
	}
	hear() // the first look starts at the newest event

	page := artifact.Page{HTML: "<title>Q3 report</title>", Agent: "claude", Session: id, Tell: TellArtifact}
	a, _, err := artifact.Publish(page)
	if err != nil {
		t.Fatal(err)
	}
	ns := hear()
	if len(ns) != 1 || ns[0].Kind != KindArtifact || ns[0].Session != id || ns[0].URL != a.Path || !strings.HasSuffix(ns[0].Title, " made “Q3 report”") {
		t.Fatalf("notice of a new artifact: %+v", ns)
	}
	if l, _ := sv.SessionLinksOf(id); artifactTitles(l) != "Q3 report" {
		t.Fatalf("links: %+v", l)
	}

	page.ID, page.HTML = a.ID, "<title>Q3 report, final</title>"
	if _, _, err := artifact.Publish(page); err != nil {
		t.Fatal(err)
	}
	if ns = hear(); len(ns) != 1 {
		t.Fatalf("a change right after is no news: %+v", ns)
	}
	if l, _ := sv.SessionLinksOf(id); artifactTitles(l) != "Q3 report, final" {
		t.Fatalf("its new title: %+v", l)
	}

	again, err := New(sv.st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if l, _ := again.SessionLinksOf(id); artifactTitles(l) != "Q3 report, final" {
		t.Fatalf("after a restart: %+v", l)
	}

	if err := artifact.Remove(artifact.Page{ID: a.ID, Tell: TellArtifact}); err != nil {
		t.Fatal(err)
	}
	if ns = hear(); len(ns) != 1 {
		t.Fatalf("a deletion is no news: %+v", ns)
	}
	if l, _ := sv.SessionLinksOf(id); len(l.Artifacts) != 0 {
		t.Fatalf("a deleted one stays: %+v", l)
	}
}

func TestAChangedArtifactIsQuietNews(t *testing.T) {
	made := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	note := func(state string, after time.Duration, who string) (connect.Note, bool) {
		b, _ := json.Marshal(api.ArtifactEvent{State: state, Artifact: api.Artifact{ID: "x", Title: "Plan", Agent: "codex", Created: made, Updated: made.Add(after)}})
		return artifactNote(store.Event{Kind: KindArtifact, Session: "s-1", Data: b}, who)
	}
	if n, ok := note(artifact.New, 0, "scout"); !ok || n.Title != "scout made “Plan”" || n.Artifact != "x" {
		t.Fatalf("%+v %v", n, ok)
	}
	if n, _ := note(artifact.New, 0, ""); n.Title != "Codex made “Plan”" {
		t.Fatalf("%+v", n)
	}
	if _, ok := note(artifact.Changed, time.Hour, ""); ok {
		t.Fatal("a change within the hour is news")
	}
	a, ok := note(artifact.Changed, 7*time.Hour, "")
	b, _ := note(artifact.Changed, 8*time.Hour, "")
	c, _ := note(artifact.Changed, 13*time.Hour, "")
	if !ok || a.Key != b.Key || a.Key == c.Key || a.Kind != KindArtifactChanged {
		t.Fatalf("at most once in a while: %q %q %q", a.Key, b.Key, c.Key)
	}
	if connect.Kinds("push")[KindArtifactChanged] || !connect.Kinds("push")[KindArtifact] || !inboxKinds("inbox")[KindArtifactChanged] {
		t.Fatal("a new one is pushed, a changed one only waits in the inbox")
	}
}

func TestAttachToAConversation(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(dir, "docs"), 0o755)
	os.WriteFile(filepath.Join(dir, "docs", "plan.md"), []byte("x"), 0o600)
	os.WriteFile(filepath.Join(out, "secret"), []byte("x"), 0o600)
	os.Symlink(filepath.Join(out, "secret"), filepath.Join(dir, "way-out"))
	sv, u, id := talkIn(t, dir)
	made, _, err := artifact.Publish(artifact.Page{HTML: "<title>Old page</title>"})
	if err != nil {
		t.Fatal(err)
	}
	add := func(what, title string) int {
		b, _ := json.Marshal(map[string]string{"ref": what, "title": title})
		code, _ := post(t, u+"/v1/sessions/"+id+"/links", string(b))
		return code
	}
	for _, bad := range []string{"", ".", "docs", "nope.md", "../x", "way-out", filepath.Join(out, "secret"), "/etc/hosts",
		"http://example.com/x", "https://", "https://a:b@example.com", "javascript:alert(1)", "file:///etc/hosts", "artifact:" + strings.Repeat("a", 26)} {
		if code := add(bad, ""); code != 400 {
			t.Errorf("%q: %d, want 400", bad, code)
		}
	}
	for what, title := range map[string]string{
		"https://github.com/acme/app":        "",
		"https://github.com/acme/app/pull/8": "The \x1b[31mfix\n",
		"https://example.com/a":              "Notes",
		filepath.Join(dir, "docs/plan.md"):   "",
		"http://127.0.0.1:7717" + made.Path:  "",
	} {
		if code := add(what, title); code != 200 {
			t.Errorf("%q: %d", what, code)
		}
	}
	check := func(sv *Server, when string) {
		t.Helper()
		l, _ := sv.SessionLinksOf(id)
		urls := map[string]LinkURL{}
		for _, x := range l.URLs {
			urls[x.URL] = x
		}
		if x := urls["https://github.com/acme/app"]; x.Kind != "repo" || x.Title != "acme/app" {
			t.Errorf("%s, a repository: %+v", when, x)
		}
		if x := urls["https://github.com/acme/app/pull/8"]; x.Title != "The fix" {
			t.Errorf("%s, a pull request nobody could read: %+v", when, x)
		}
		if x := urls["https://example.com/a"]; x.Title != "Notes" || x.Kind != "" {
			t.Errorf("%s, a page: %+v", when, x)
		}
		if len(l.Files) != 1 || l.Files[0].Path != "docs/plan.md" || l.Files[0].Title != "plan.md" {
			t.Errorf("%s, a file: %+v", when, l.Files)
		}
		if artifactTitles(l) != "Old page" {
			t.Errorf("%s, an artifact from before: %+v", when, l.Artifacts)
		}
	}
	check(sv, "now")
	again, err := New(sv.st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	sv.mu.Lock()
	again.sessions[id].links = nil // what is kept, not the last list that was read
	again.setLinksLocked(id, again.sessions[id], again.sessions[id].lastLinks(id))
	sv.mu.Unlock()
	check(again, "after a restart")

	sv.Links = (&fakeLinks{prs: map[string]ghx.PRLink{"https://github.com/acme/app/pull/8": {URL: "https://github.com/acme/app/pull/8", Number: 8, Title: "fix: x", State: "OPEN"}}}).linker()
	l, _ := sv.refreshLinks(id)
	if len(l.PRs) != 1 || l.PRs[0].Title != "The fix" || len(l.URLs) != 2 || len(l.Files) != 1 || len(l.Artifacts) != 1 {
		t.Errorf("once it is read it is a pull request: %+v", l)
	}

	os.Remove(filepath.Join(dir, "docs", "plan.md"))
	for _, ref := range []string{l.Files[0].Ref, l.Artifacts[0].Ref, "https://github.com/acme/app"} {
		if code := codeOf(t, "DELETE", u+"/v1/sessions/"+id+"/links?ref="+url.QueryEscape(ref), auth); code != 200 {
			t.Errorf("remove %s: %d", ref, code)
		}
	}
	if l, _ = sv.SessionLinksOf(id); len(l.Files)+len(l.Artifacts) != 0 || len(l.URLs) != 1 {
		t.Errorf("removed: %+v", l)
	}
	if _, err := artifact.Get(made.ID); err != nil {
		t.Error("taking it off the conversation deleted the artifact")
	}
}

func TestAnAgentAttachesOnlyToItsOwnConversation(t *testing.T) {
	sv, u, id := talkIn(t, t.TempDir())
	_, m := post(t, u+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`","message":"other"}`)
	other := m["id"].(string)
	waitStatus(t, sv, other, StatusDone)
	sv.mu.Lock()
	sv.busKeys = map[string]string{"k1": id}
	sv.mu.Unlock()
	c := func(key string) *api.BusClient {
		return &api.BusClient{C: &Client{Base: u, Token: testToken}, Key: key}
	}
	ctx := context.Background()
	if _, err := c("wrong").Attach(ctx, api.AttachReq{What: "https://example.com/a"}); err == nil {
		t.Fatal("no key, and it attached")
	}
	if _, err := c("k1").Attach(ctx, api.AttachReq{What: "/etc/hosts"}); err == nil || !strings.Contains(err.Error(), "file in this conversation's folder") {
		t.Fatalf("a file outside: %v", err)
	}
	if _, err := c("k1").Attach(ctx, api.AttachReq{What: "https://example.com/a", Title: "Notes"}); err != nil {
		t.Fatal(err)
	}
	l, _ := sv.SessionLinksOf(id)
	if o, _ := sv.SessionLinksOf(other); len(l.URLs) != 1 || len(o.URLs) != 0 {
		t.Fatalf("mine %+v, the other's %+v", l.URLs, o.URLs)
	}
	if _, err := c("k1").Attach(ctx, api.AttachReq{What: "https://example.com/a", Remove: true}); err != nil {
		t.Fatal(err)
	}
	if l, _ = sv.SessionLinksOf(id); len(l.URLs) != 0 {
		t.Fatalf("%+v", l.URLs)
	}
}

// fakePush keeps the notices that reach a browser.
type fakePush struct{ notes []connect.Note }

func (*fakePush) Name() string                                           { return "push" }
func (*fakePush) Thread(context.Context, string, string) (string, error) { return "", nil }
func (*fakePush) Update(context.Context, string, connect.Note) error     { return nil }
func (*fakePush) Receive(ctx context.Context) ([]connect.Inbound, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}
func (p *fakePush) Send(_ context.Context, _ string, n connect.Note, _ []connect.Button) (string, error) {
	p.notes = append(p.notes, n)
	return "", nil
}

// A new artifact is told with its bot's name, unless the kind or the bot is muted; a changed one never leaves the inbox.
func TestAMutedArtifactOnlyWaits(t *testing.T) {
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	sv, _, id := talkIn(t, t.TempDir())
	sv.mu.Lock()
	sv.sessions[id].s.Bot = "scout"
	sv.mu.Unlock()
	push := &fakePush{}
	h := &connect.Hub{Conns: []connect.Connector{push}, Kinds: inboxKinds, File: filepath.Join(t.TempDir(), "hub.json")}
	now := time.Now()
	n := 0
	tell := func(state, mute string) string {
		t.Helper()
		if mute != "" {
			if err := config.Set(config.UserFile(), "notify.mute", mute); err != nil {
				t.Fatal(err)
			}
		}
		n++
		push.notes = nil
		if err := sv.NotesOnce(context.Background(), h); err != nil {
			t.Fatal(err)
		}
		sv.toldArtifact(id, api.ArtifactEvent{State: state, Artifact: api.Artifact{ID: strings.Repeat("a", 25) + string(rune('a'+n)), Title: "Plan", Created: now.Add(-9 * time.Hour), Updated: now}})
		push.notes = nil
		if err := sv.NotesOnce(context.Background(), h); err != nil {
			t.Fatal(err)
		}
		if len(push.notes) == 0 {
			return ""
		}
		return push.notes[0].Title
	}
	if got := tell(artifact.New, ""); got != "scout made “Plan”" {
		t.Errorf("told %q", got)
	}
	if got := tell(artifact.Changed, ""); got != "" {
		t.Errorf("a changed one went to a browser: %q", got)
	}
	for _, mute := range []string{"artifact", "bot:scout"} {
		if got := tell(artifact.New, mute); got != "" {
			t.Errorf("%s is muted, and it told %q", mute, got)
		}
	}
}

// What a saved server's agent made is told here too, and opens there.
func TestAnArtifactOfASavedServerIsTold(t *testing.T) {
	sv, u := pushServer(t)
	h := &connect.Hub{Conns: []connect.Connector{sv.Inbox()}, File: filepath.Join(t.TempDir(), "hub.json")}
	id := strings.Repeat("a", 26)
	b, _ := json.Marshal(api.ArtifactEvent{State: artifact.New, Artifact: api.Artifact{ID: id, Title: "Plan", Agent: "codex"}})
	noteEvent(context.Background(), h, "box", map[string]string{}, store.Event{Kind: KindArtifact, Session: "s-1", Data: b}, nil)
	l := notices(t, u, bearer(testToken)).Notices
	if len(l) != 1 || l[0].Server != "box" || l[0].Session != "s-1" || l[0].URL != artifact.Path(id) || l[0].Title != "Codex made “Plan”" {
		t.Fatalf("%+v", l)
	}
}
