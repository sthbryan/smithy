package daemon

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/artifact"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func codeOf(t *testing.T, method, url string, hdr map[string]string) int {
	t.Helper()
	res := do(t, method, url, "", hdr)
	res.Body.Close()
	return res.StatusCode
}

func TestArtifactsAreServedAloneAndListedToTheOwner(t *testing.T) {
	_, u, _ := sessionTest(t, nil)
	a, _, err := artifact.Publish(artifact.Page{HTML: "<title>Report</title>hello"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.Get(u + a.Path)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	csp := res.Header.Get("Content-Security-Policy")
	if res.StatusCode != 200 || !strings.Contains(string(b), "hello") || !strings.HasPrefix(csp, "sandbox ") || strings.Contains(csp, "allow-same-origin") {
		t.Fatalf("%d %q %s", res.StatusCode, b, csp)
	}

	if code := codeOf(t, "GET", u+"/v1/artifacts", nil); code != 401 {
		t.Fatalf("the list without a token: %d", code)
	}
	res = do(t, "GET", u+"/v1/artifacts", "", auth)
	b, _ = io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(b), `"on":true`) || !strings.Contains(string(b), a.ID) {
		t.Fatalf("list: %s", b)
	}

	page := map[string]string{"Authorization": auth["Authorization"], "Origin": "null"}
	if code := codeOf(t, "DELETE", u+"/v1/artifacts/"+a.ID, page); code != 403 {
		t.Fatalf("a sandboxed page deleted one: %d", code)
	}
	if code := codeOf(t, "DELETE", u+"/v1/artifacts/"+a.ID, auth); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if code := codeOf(t, "GET", u+a.Path, nil); code != 404 {
		t.Fatalf("still served: %d", code)
	}
}

// The list says who made each page and where to go on with it: also for one published before it did, for one from
// the command line, and once the conversation is gone.
func TestArtifactsSayWhereTheyComeFrom(t *testing.T) {
	sv, u, _ := storageHome(t)
	const old, next = "s-0000000000a1", "s-0000000000b1"
	made, _, err := artifact.Publish(artifact.Page{HTML: "a", Agent: "codex", Session: old})
	if err != nil {
		t.Fatal(err)
	}
	loose, _, err := artifact.Publish(artifact.Page{HTML: "b"})
	if err != nil {
		t.Fatal(err)
	}
	sv.mu.Lock()
	sv.sessions[old].s.Bot, sv.sessions[old].s.Title = "luis", "The settings screen"
	sv.mu.Unlock()
	list := func() map[string]api.Artifact {
		by := map[string]api.Artifact{}
		for _, a := range decodeBody[api.ArtifactList](t, do(t, "GET", u+"/v1/artifacts", "", auth)).Artifacts {
			by[a.ID] = a
		}
		return by
	}

	l := list()
	if a := l[made.ID]; a.Bot != "luis" || a.From == nil || *a.From != (api.ArtifactFrom{ID: old, Title: "The settings screen", Archived: true}) {
		t.Fatalf("%+v %+v", a, a.From)
	}
	if a := l[loose.ID]; a.Bot != "" || a.From != nil {
		t.Fatalf("from the command line: %+v", a)
	}

	sv.mu.Lock()
	sv.sessions[old].s.CutTo = next
	sv.mu.Unlock()
	if a := list()[made.ID]; a.Bot != "luis" || a.From == nil || a.From.ID != next || a.From.Archived {
		t.Fatalf("a conversation that goes on in another: %+v %+v", a, a.From)
	}

	if _, err := sv.PruneSessions(30); err != nil {
		t.Fatal(err)
	}
	if a := list()[made.ID]; a.Bot != "luis" || a.From != nil || a.Title != made.Title {
		t.Fatalf("after its conversation was deleted: %+v %+v", a, a.From)
	}
	if a, _, err := artifact.Publish(artifact.Page{ID: made.ID, HTML: "c", Session: next}); err != nil || a.Bot != "" {
		t.Fatalf("published again by another conversation: %+v %v", a, err)
	}
}
