package daemon

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/dictation"
)

type fakeScribe struct {
	st     dictation.Status
	text   string
	err    error
	asked  dictation.Ask
	heard  dictation.Sound
	warmed int
}

func (f *fakeScribe) Status() dictation.Status { return f.st }
func (f *fakeScribe) Fetch()                   { f.st.Busy = true }
func (f *fakeScribe) Warm(string)              { f.warmed++ }
func (f *fakeScribe) Remove() error            { f.st.Ready = false; return f.err }
func (f *fakeScribe) Hear(_ context.Context, s dictation.Sound, a dictation.Ask) (dictation.Heard, error) {
	f.heard, f.asked = s, a
	return dictation.Heard{Text: f.text, Engine: "TinyASR", Note: "Hex could not."}, f.err
}

func TestDictation(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	f := &fakeScribe{text: "ya hice\nel \x1b[31mmerge"}
	sv.Scribe = f
	url := hs.URL + "/v1/dictation"
	ask := func(method, path, body string, hdr map[string]string, v any) int {
		t.Helper()
		res := do(t, method, url+path, body, hdr)
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if v != nil {
			_ = json.Unmarshal(b, v)
		}
		return res.StatusCode
	}
	said := func(n int) string {
		return `{"sound":"` + base64.StdEncoding.EncodeToString(make([]byte, n)) + `"}`
	}

	var d api.Dictation
	if code := ask("GET", "", "", auth, &d); code != 200 || !d.On || d.Language != "auto" || d.Seconds != 180 || len(d.Languages) != 4 {
		t.Fatalf("%d %+v", code, d)
	}
	if code := ask("POST", "/warm", "{}", auth, &d); code != 200 || f.warmed != 1 || d.Seconds != 180 {
		t.Fatalf("somebody begins to talk: %d, %d times", code, f.warmed)
	}
	var w api.Written
	if code := ask("POST", "", said(4), auth, &w); code != 200 || w.Text != "ya hice el merge" || len(f.heard) != 2 || w.Engine != "TinyASR" || w.Note != "Hex could not." || f.asked != (dictation.Ask{Engine: "auto", Lang: "auto"}) {
		t.Fatalf("%d %+v, heard %d samples, asked for %+v", code, w, len(f.heard), f.asked)
	}
	if code := ask("PUT", "", `{"language":"es"}`, auth, &d); code != 200 || !d.On || d.Language != "es" {
		t.Fatalf("%d %+v", code, d)
	}
	if ask("POST", "", said(dictation.MaxBytes), auth, nil); f.asked.Lang != "es" || len(f.heard) != dictation.MaxBytes/2 {
		t.Errorf("three minutes in Spanish: %d samples in %q", len(f.heard), f.asked.Lang)
	}
	for _, c := range []string{`{"language":"--model"}`, `{"engine":"/bin/sh"}`} {
		if code := ask("PUT", "", c, auth, nil); code != 400 {
			t.Errorf("%s: %d", c, code)
		}
	}
	f.st = dictation.Status{Ready: true, Hex: true, HexVersion: "3.9.1"}
	if ask("GET", "", "", auth, &d); d.Engine != "auto" || d.Next != "hex" || d.HexVersion != "3.9.1" || d.Speaks != "" {
		t.Errorf("automatic: %+v", d)
	}
	if code := ask("PUT", "", `{"engine":"tinyasr"}`, auth, &d); code != 200 || d.Engine != "tinyasr" || d.Next != "tinyasr" {
		t.Errorf("TinyASR chosen: %d %+v", code, d)
	}
	if ask("POST", "", said(4), auth, nil); f.asked.Engine != "tinyasr" {
		t.Errorf("asked for %+v", f.asked)
	}
	once := `{"engine":"hex",` + said(4)[1:]
	if ask("POST", "", once, auth, nil); f.asked.Engine != "hex" {
		t.Errorf("this one sound: asked for %+v", f.asked)
	}
	if ask("GET", "", "", auth, &d); d.Engine != "tinyasr" {
		t.Errorf("the choice changed with one sound: %+v", d)
	}

	// Who may not, and what is not sound.
	f.heard = nil
	page := map[string]string{"Origin": "https://evil.example"}
	for k, v := range auth {
		page[k] = v
	}
	for name, c := range map[string]struct {
		body string
		hdr  map[string]string
		want int
	}{
		"nobody signed in":       {said(4), nil, 401},
		"another site's page":    {said(4), page, 403},
		"over the limit":         {said(dictation.MaxBytes + 2), auth, 400},
		"far over the limit":     {said(2 * dictation.MaxBytes), auth, 400},
		"nothing":                {said(0), auth, 400},
		"half a sample":          {said(3), auth, 400},
		"not what is expected":   {`{"sound":"/etc/passwd!"}`, auth, 400},
		"an engine nobody knows": {`{"engine":"sh",` + said(4)[1:], auth, 400},
	} {
		if code := ask("POST", "", c.body, c.hdr, nil); code != c.want || f.heard != nil {
			t.Errorf("%s: %d, want %d", name, code, c.want)
		}
	}

	f.err = dictation.ErrNoEngine
	if code := ask("POST", "", said(4), auth, &w); code != 409 || !w.NoEngine {
		t.Errorf("no engine: %d %+v", code, w)
	}
	f.err = errors.New("Hex: busy")
	if code := ask("POST", "", said(4), auth, &w); code != 500 || w.Error != "Hex: busy" {
		t.Errorf("a failure: %d %+v", code, w)
	}
	f.err = nil
	if code := ask("POST", "/engine", "{}", auth, &d); code != 202 || !d.Busy {
		t.Errorf("download: %d %+v", code, d)
	}
	f.st = dictation.Status{Ready: true}
	if code := ask("DELETE", "/engine", "{}", auth, &d); code != 200 || d.Ready {
		t.Errorf("remove: %d %+v", code, d)
	}

	if code := ask("PUT", "", `{"on":false}`, auth, &d); code != 200 || d.On || d.Language != "es" {
		t.Fatalf("%d %+v", code, d)
	}
	f.heard = nil
	if code := ask("POST", "", said(4), auth, nil); code != 403 || f.heard != nil {
		t.Errorf("it listens while off: %d", code)
	}
	if ask("POST", "/warm", "{}", auth, nil); f.warmed != 1 {
		t.Error("the engine loads while dictation is off")
	}
}

// A screen that may only read has no microphone, and no way to send sound without one.
func TestDictationReadOnly(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	sv, _ := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Scribe = &fakeScribe{}
	r, _ := http.NewRequest("GET", "/v1/dictation", strings.NewReader(""))
	r.Header.Set("X-Smithy-Scope", ScopeRO)
	if sv.dictationNow(r).On {
		t.Error("a device that may only read is offered the microphone")
	}
	r.Header.Set("X-Smithy-Scope", ScopeRW)
	if !sv.dictationNow(r).On {
		t.Error("a paired phone has none")
	}
}
