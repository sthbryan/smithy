//go:build !windows

package daemon

import (
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func TestUninstallFromTheWeb(t *testing.T) {
	sv, local, far := newRemoteTest(t)
	plan := api.Uninstall{Items: []api.UninstallItem{{What: "x", Path: "/x"}}, Home: "/h"}
	was := UninstallPlan
	t.Cleanup(func() { UninstallPlan = was })
	var ran []string
	sv.StartUninstall = func(args []string) (string, error) { ran = args; return "/tmp/x.log", nil }
	ask := func(method, body string, hdr map[string]string) (int, string) {
		t.Helper()
		res := do(t, method, local.URL+"/v1/uninstall", body, hdr)
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}

	UninstallPlan = nil
	if code, _ := ask("GET", "", auth); code != 501 {
		t.Fatalf("without a plan: %d", code)
	}
	UninstallPlan = func() api.Uninstall { return plan }
	if code, body := ask("GET", "", auth); code != 200 || !strings.Contains(body, `"path":"/x"`) {
		t.Fatalf("%d %s", code, body)
	}
	cross := map[string]string{"Sec-Fetch-Site": "cross-site"}
	for k, v := range auth {
		cross[k] = v
	}
	if code, _ := ask("POST", "{}", cross); code != 403 {
		t.Fatalf("a page of another site: %d", code)
	}
	for _, m := range []string{"GET", "POST"} {
		if res := do(t, m, far.URL+"/v1/uninstall", "{}", nil); res.StatusCode < 400 {
			t.Fatalf("%s through the remote listener: %d", m, res.StatusCode)
		}
	}
	if code, _ := ask("POST", "nope", auth); code != 400 || ran != nil {
		t.Fatalf("a broken body: %d", code)
	}
	plan.Busy, plan.Working = true, 2
	if code, body := ask("POST", `{"everything":true}`, auth); code != 409 || !strings.Contains(body, `"working":2`) || ran != nil {
		t.Fatalf("while sessions work: %d %s", code, body)
	}
	if code, body := ask("POST", `{"everything":true,"stop_serve":true,"force":true}`, auth); code != 202 || !strings.Contains(body, "x.log") ||
		!slices.Equal(ran, []string{"uninstall", "--yes", "--purge", "--confirm-purge", "--stop-serve"}) {
		t.Fatalf("%d %s %q", code, body, ran)
	}
	plan.Busy = false
	if code, _ := ask("POST", `{}`, auth); code != 202 || !slices.Equal(ran, []string{"uninstall", "--yes"}) {
		t.Fatalf("keeping one's things: %d %q", code, ran)
	}
	sv.StartUninstall = func([]string) (string, error) { return "", errors.New("no room") }
	if code, _ := ask("POST", `{}`, auth); code != 500 {
		t.Fatalf("it could not start: %d", code)
	}
	plan.Refused = "an administrator has to"
	if code, _ := ask("POST", `{}`, auth); code != 409 {
		t.Fatalf("refused: %d", code)
	}
	t.Setenv(ListenAllEnv, "1")
	if code, body := ask("POST", `{}`, auth); code != 409 || !strings.Contains(body, "container") {
		t.Fatalf("in a container: %d %s", code, body)
	}
}

func TestAPairedDeviceCannotUninstall(t *testing.T) {
	r := httptest.NewRequest("GET", "/v1/uninstall", nil)
	r.Header.Set("X-Smithy-Who", "device:phone")
	w := httptest.NewRecorder()
	if _, ok := uninstallHere(w, r); ok || w.Code != 403 {
		t.Fatalf("%v %d", ok, w.Code)
	}
}

func TestTheUninstallerOutlivesTheDaemon(t *testing.T) {
	exe := standIn(t, `echo "$@ $SMITHY_UNINSTALL_LOG"; pwd`)
	log, err := runUninstall(exe, []string{"uninstall", "--yes"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(log) })
	var got string
	for end := time.Now().Add(5 * time.Second); strings.Count(got, "\n") < 2 && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		b, _ := os.ReadFile(log)
		got = string(b)
	}
	tmp, _ := filepath.EvalSymlinks(os.TempDir())
	if !strings.HasPrefix(got, "uninstall --yes "+log+"\n") || !strings.Contains(got, filepath.Base(tmp)) {
		t.Fatalf("%q", got)
	}
}

func TestTestsNeverReachTheMachine(t *testing.T) {
	if StopTailscaleServe() == nil || runService("launchctl", "print") == nil {
		t.Fatal("a test ran a command of the machine's")
	}
}

func TestRemovingTheService(t *testing.T) {
	was := runService
	t.Cleanup(func() { runService = was })
	var ran []string
	runService = func(name string, args ...string) error {
		ran = append(ran, name+" "+strings.Join(args, " "))
		return nil
	}
	for goos, want := range map[string]string{"darwin": "launchctl bootout gui/501/dev.smithy.daemon", "linux": "systemctl --user disable --now smithy.service"} {
		s := service{goos: goos, home: t.TempDir(), uid: 501}
		put := func() ServiceSetUp {
			_ = os.MkdirAll(filepath.Dir(s.file()), 0o755)
			if err := os.WriteFile(s.file(), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			return ServiceSetUp{File: s.file(), s: s}
		}
		ran = nil
		if err := put().Remove(true); err != nil || s.installed() || len(ran) == 0 || ran[0] != want {
			t.Fatalf("%s: %v %q", goos, err, ran)
		}
		ran = nil
		if err := put().Remove(false); err != nil || s.installed() || len(ran) != 0 {
			t.Fatalf("another home's service manager was asked: %q", ran)
		}
	}
}
