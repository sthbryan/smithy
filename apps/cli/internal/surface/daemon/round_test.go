package daemon

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// One message goes to several bots, each in its own conversation of the same round, with its own copy of an image.
// One that cannot start is named and does not stop the others.
func TestAskingSeveralBotsAtOnce(t *testing.T) {
	sv, c := routineServer(t)
	got := answering(sv, "Fine by me.")
	srv := httptest.NewServer(sv.Handler())
	t.Cleanup(srv.Close)
	ask := func(body string, want int) (r api.Round) {
		t.Helper()
		res := do(t, "POST", srv.URL+"/v1/bots/ask", body, auth)
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != want {
			t.Fatalf("%d, want %d: %s", res.StatusCode, want, b)
		}
		_ = json.Unmarshal(b, &r)
		return r
	}
	dir := c.TempDir()
	ask(`{"bots":["ideas","ideas"],"dir":"`+dir+`","message":"hi"}`, 400)
	ask(`{"bots":["ideas","smithy"],"dir":"`+dir+`","message":" "}`, 400)
	ask(`{"bots":["nobody","none"],"dir":"`+dir+`","message":"hi"}`, 400)
	ask(`{"round":"r-0","message":"hi"}`, 404)

	sv.pastes.dir = c.TempDir()
	img := filepath.Join(sv.pastes.dir, "paste-1.png")
	if err := os.WriteFile(img, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	msg, _ := json.Marshal("Is it ready?\n" + img)
	r := ask(`{"bots":["ideas","nobody","smithy"],"dir":"`+dir+`","message":`+string(msg)+`}`, 201)
	if len(r.Sessions) != 2 || r.Failed["nobody"] == "" || len(r.Failed) != 1 {
		t.Fatalf("%+v", r)
	}
	for i, bot := range []string{"ideas", "smithy"} {
		s := r.Sessions[i]
		if s.Bot != bot || s.Round != r.ID || s.Parent != "" {
			t.Errorf("%+v", s)
		}
		if l, _ := os.ReadDir(filepath.Join(SessionsDir(), s.ID, "images")); len(l) != 1 {
			t.Errorf("%s has %d images", bot, len(l))
		}
	}
	waitFor(t, func() bool { return len(got()) == 2 })
	if again := ask(`{"round":"`+r.ID+`","message":"And now?"}`, 201); len(again.Sessions) != 2 {
		t.Fatalf("%+v", again)
	}
	waitFor(t, func() bool { return strings.Count(strings.Join(got(), "\n"), "And now?") == 2 })
}
