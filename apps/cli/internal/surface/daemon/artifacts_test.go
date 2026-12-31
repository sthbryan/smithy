package daemon

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/artifact"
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
