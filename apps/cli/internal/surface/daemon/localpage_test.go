package daemon

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func TestLocalPage(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1") // it must not go through one
	_, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	const app = "http://127.0.0.1:7477"
	asked := 0
	away := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked++ }))
	defer away.Close()
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/deny":
			w.Header().Set("X-Frame-Options", "deny")
		case "/login":
			http.Redirect(w, r, "/deny", http.StatusFound)
		case "/none":
			w.Header().Set("Content-Security-Policy", "default-src *; frame-ancestors 'none'")
		case "/both":
			w.Header().Set("Content-Security-Policy", "frame-ancestors http://127.0.0.1:*")
			w.Header().Set("X-Frame-Options", "DENY")
		case "/out":
			http.Redirect(w, r, strings.Replace(away.URL, "127.0.0.1", "127.0.0.2", 1), http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		}
	}))
	defer page.Close()
	tls := httptest.NewTLSServer(http.NotFoundHandler())
	defer tls.Close()
	shut := httptest.NewServer(http.NotFoundHandler())
	shut.Close()

	look := func(u string, hdr map[string]string) (int, string) {
		t.Helper()
		res := do(t, "GET", hs.URL+"/v1/localpage?"+url.Values{"url": {u}, "from": {app}}.Encode(), "", hdr)
		defer res.Body.Close()
		var p api.LocalPage
		_ = json.NewDecoder(res.Body).Decode(&p)
		return res.StatusCode, p.State
	}
	for u, want := range map[string]string{
		page.URL:            "ok",
		page.URL + "/deny":  "refuses",
		page.URL + "/login": "refuses",
		page.URL + "/none":  "refuses",
		page.URL + "/both":  "ok",
		page.URL + "/out":   "leaves",
		page.URL + "/loop":  "ok",
		tls.URL:             "cert",
		shut.URL:            "down",
	} {
		if code, got := look(u, auth); code != 200 || got != want {
			t.Errorf("%s: %d %q, want %q", u, code, got, want)
		}
	}
	for _, u := range []string{"", "http://example.com/", "http://127.0.0.2:80/", "http://localhost.evil.dev/", "http://me@localhost/", "file:///etc/passwd"} {
		if code, _ := look(u, auth); code != 400 {
			t.Errorf("%q was asked: %d", u, code)
		}
	}
	if code, _ := look(page.URL, nil); code != 401 {
		t.Errorf("nobody signed in: %d", code)
	}
	if asked != 0 {
		t.Error("a redirect took it to another address")
	}
}

func TestRefusesFrame(t *testing.T) {
	page, _ := url.Parse("http://localhost:5173/")
	for _, c := range []struct {
		csp, from string
		want      bool
	}{
		{"frame-ancestors *", "http://127.0.0.1:7477", false},
		{"frame-ancestors *", "tauri://localhost", true},
		{"frame-ancestors 'self'", "http://localhost:7477", true},
		{"frame-ancestors http:", "http://localhost:7477", false},
		{"frame-ancestors localhost:7477", "http://localhost:7477", false},
		{"frame-ancestors https://app.dev http://localhost:7477", "http://localhost:7477", false},
		{"frame-ancestors https://app.dev", "http://localhost:7477", true},
		{"frame-ancestors *, frame-ancestors 'none'", "http://localhost:7477", true},
		{"frame-ancestors 'none'", "", false},
		{"default-src 'none'", "http://localhost:7477", false},
	} {
		if got := refusesFrame(http.Header{"Content-Security-Policy": {c.csp}}, page, c.from); got != c.want {
			t.Errorf("%s from %q: %v", c.csp, c.from, got)
		}
	}
}
