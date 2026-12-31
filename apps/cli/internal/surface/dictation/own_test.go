package dictation

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"

	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

// mine is a desk without Hex and with nothing downloaded: what an engine of one's own answers is its own.
func mine(t *testing.T, a Ask) (string, error) {
	t.Helper()
	a.Lang = strings.TrimSpace(a.Lang + map[bool]string{true: Auto}[a.Lang == ""])
	got, err := desk(noHex, none, none).Hear(t.Context(), Sound{1, -2}, a)
	return got.Text, err
}

const key = "sk-very-secret"

func TestAServerOfOnesOwn(t *testing.T) {
	var form map[string][]string
	var sound []byte
	var auth, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, path = r.Header.Get("Authorization"), r.URL.Path
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
		}
		form = r.MultipartForm.Value
		f, h, err := r.FormFile("file")
		if err != nil || h.Filename != "sound.wav" {
			t.Errorf("%v %v", h, err)
			return
		}
		sound, _ = io.ReadAll(f)
		_, _ = io.WriteString(w, `{"text":" Corre los tests.\n Y el deploy.\n"}`)
	}))
	defer srv.Close()
	got, err := mine(t, Ask{Engine: Server, Lang: "de", Remote: Remote{srv.URL + "/v1", "small", key}})
	if err != nil || got != "Corre los tests.\n Y el deploy." {
		t.Fatalf("%q %v", got, err)
	}
	if path != "/v1/audio/transcriptions" || auth != "Bearer "+key || form["model"][0] != "small" || form["language"][0] != "de" || form["response_format"][0] != "json" {
		t.Errorf("%s, %s, %v", path, auth, form)
	}
	if string(sound) != string(Sound{1, -2}.wav()) {
		t.Errorf("the sound is %q", sound)
	}
	if _, err := mine(t, Ask{Engine: Server, Remote: Remote{URL: srv.URL + "/v1"}}); err != nil || auth != "" || form["model"] != nil || form["language"] != nil {
		t.Errorf("nothing was chosen, and it was told %s %v (%v)", auth, form, err)
	}
}

func TestWhatAServerMayAnswer(t *testing.T) {
	answer := func(code int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code); _, _ = io.WriteString(w, body) }
	}
	for _, c := range []struct {
		name string
		key  string
		h    http.HandlerFunc
		want string // in the error, "" for no error and no words
	}{
		{"no words", "", answer(200, `{"text":""}`), ""},
		{"only a remark", "", answer(200, `{"text":" [BLANK_AUDIO]\n"}`), ""},
		{"a wrong key", key, answer(401, `{"error":{"message":"Incorrect API key provided: `+key+`"}}`), "it does not take the key."},
		{"no key", "", answer(401, `{}`), "it wants a key."},
		{"an unknown model, as OpenAI says it", "", answer(404, `{"error":{"message":"The model does not exist","code":"model_not_found"}}`), "it does not know the model small."},
		{"an unknown model, as others do", "", answer(404, `{"detail":"Model 'small' is not installed"}`), "it does not know the model small."},
		{"another path", "", answer(404, `{"detail":"Not Found"}`), "there is no speech server"},
		{"a page", "", answer(200, `<!doctype html><h1>Welcome</h1>`), "there is no speech server"},
		{"other JSON", "", answer(200, `{"hello":1}`), "there is no speech server"},
		{"its own words", key, answer(400, `{"error":{"message":"too short, `+key+`"}}`), "too short, [key]."},
		{"its own words with 200", "", answer(200, `{"error":"failed to read audio"}`), "failed to read audio."},
		{"a list of words", "", answer(422, `{"detail":[{"msg":"Field required"}]}`), "Field required."},
		{"broken", "", answer(502, `<html>bad gateway`), "it answered 502 Bad Gateway."},
		{"a huge answer", "", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"text":"`+strings.Repeat("a", 2*maxAnswer)+`"}`)
		}, "its answer was far too long."},
	} {
		srv := httptest.NewServer(c.h)
		got, err := mine(t, Ask{Engine: Server, Remote: Remote{srv.URL, "small", c.key}})
		srv.Close()
		if got != "" || (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), "could not write it down: "+c.want) {
			t.Errorf("%s: %q %v, want %q", c.name, got, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), key) {
			t.Errorf("%s: the key is in the error", c.name)
		}
	}
	srv := httptest.NewServer(answer(200, ""))
	srv.Close()
	if _, err := mine(t, Ask{Engine: Server, Remote: Remote{URL: srv.URL}}); err == nil || !strings.HasPrefix(err.Error(), strings.TrimPrefix(srv.URL, "http://")+" could not write it down: it does not answer") {
		t.Errorf("a server that is off: %v", err)
	}
	if _, err := mine(t, Ask{Engine: Server}); err == nil || !strings.Contains(err.Error(), "no address yet") {
		t.Errorf("no server: %v", err)
	}
}

// Neither the sound nor the key goes on to another host, also when the server says where.
func TestAServerThatSendsOn(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the other host was asked") }))
	defer other.Close()
	for _, code := range []int{301, 302, 307, 308} {
		srv := httptest.NewServer(http.RedirectHandler(other.URL+"/v1/audio/transcriptions?x=1", code))
		r := Remote{srv.URL, "", key}
		if _, err := mine(t, Ask{Engine: Server, Remote: r}); err == nil || !strings.Contains(err.Error(), "it sends on to "+other.URL+". ") {
			t.Errorf("%d: %v", code, err)
		}
		if _, err := r.Models(t.Context()); err == nil {
			t.Errorf("%d: its models are the other's", code)
		}
		srv.Close()
	}
}

func TestAServerThatHangs(t *testing.T) {
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/half/audio/transcriptions" {
			_, _ = io.WriteString(w, `{"text":`)
			w.(http.Flusher).Flush()
		}
		<-stop
	}))
	defer srv.Close()
	defer close(stop)
	for _, path := range []string{"", "/half"} {
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		begun := time.Now()
		_, err := desk(noHex, none, none).Hear(ctx, Sound{1}, Ask{Engine: Server, Lang: Auto, Remote: Remote{URL: srv.URL + path}})
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(begun) > 5*time.Second {
			t.Errorf("%q: %v after %v", path, err, time.Since(begun))
		}
	}
}

func TestWhereTheSoundGoes(t *testing.T) {
	for url, want := range map[string]string{
		"":                                "",
		"http://localhost:8080/v1":        Here,
		"https://127.0.0.1/v1":            Here,
		"http://[::1]:80":                 Here,
		"http://nas:8000/v1":              Network,
		"https://192.168.1.4/v1":          Network,
		"http://100.64.0.9/v1":            Network,
		"https://api.openai.com/v1":       "api.openai.com",
		"https://speech.example:8443/v1":  "speech.example:8443",
		"https://box.tail1.ts.net/v1":     "box.tail1.ts.net", // it may be somebody else's, open to all
		"https://192.168.1.4.example/v1":  "192.168.1.4.example",
		"https://localhost.example.com/a": "localhost.example.com",
	} {
		if got := (Remote{URL: url}).Goes(); got != want {
			t.Errorf("%s: %q, want %q", url, got, want)
		}
	}
	// What is called near is: a name of the network that leads elsewhere gets nothing.
	if _, err := mine(t, Ask{Engine: Server, Remote: Remote{URL: "http://192.0.2.1/v1"}}); err == nil || !strings.Contains(err.Error(), "leads elsewhere") {
		t.Errorf("plain http to a far address: %v", err)
	}
}

func TestTheModelsOfAServer(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth = r.Header.Get("Authorization"); r.URL.Path != "/v1/models" {
			w.WriteHeader(404)
		}
		_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"whisper-1"},{"id":"small\u001b[31m"},{"id":""}]}`)
	}))
	defer srv.Close()
	got, err := Remote{srv.URL + "/v1", "", key}.Models(t.Context())
	if err != nil || !slices.Equal(got, []string{"whisper-1", "small"}) || auth != "Bearer "+key {
		t.Errorf("%q %v, asked with %q", got, err, auth)
	}
	if got, err := (Remote{URL: srv.URL}).Models(t.Context()); err != nil || got == nil || len(got) != 0 {
		t.Errorf("a server that does not list them: %q %v", got, err)
	}
}

// program is a script that writes its arguments down, one a line, and goes on with then. Its folder has a space.
func program(t *testing.T, then string) (bin string, args func() []string) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script")
	}
	dir := filepath.Join(t.TempDir(), "my tools")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	bin = filepath.Join(dir, "say-it")
	testkit.Exe(bin, "#!/bin/sh\nD='"+dir+"'\nprintf '%s\\n' \"$@\" >\"$D/args\"\npwd >\"$D/pwd\"\n"+then)
	return bin, func() []string {
		b, _ := os.ReadFile(filepath.Join(dir, "args"))
		return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	}
}

func TestAProgramOfOnesOwn(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "a $(touch hurt); b")
	if err := os.Mkdir(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	bin, args := program(t, `echo junk > beside.txt; test -s "$5" && echo " Ya hice el merge. "; echo "loading $LINEAR_API_KEY" >&2`)
	t.Setenv("TMPDIR", tmp)
	t.Setenv("HOME", "/home/me")
	t.Setenv("LINEAR_API_KEY", key)
	got, err := mine(t, Ask{Engine: Command, Line: `'` + bin + `' -m "~/a b.bin" ~/models/x.bin -l {language} {file} --in={file} '$HOME;ls' ""`})
	if err != nil || got != "" { // the fifth is the language, not the file
		t.Fatalf("%q %v", got, err)
	}
	got, err = mine(t, Ask{Engine: Command, Lang: "pl", Line: `'` + bin + `' -m "~/a b.bin" -l{language} --in={file} {file} '$HOME;ls' "" a\ b`})
	if err != nil || got != "Ya hice el merge." {
		t.Fatalf("%q %v", got, err)
	}
	a := args()
	if len(a) != 8 || a[0] != "-m" || a[1] != "/home/me/a b.bin" || a[2] != "-lpl" || a[3] != "--in="+a[4] || !strings.HasPrefix(a[4], tmp+"/") || a[5] != "$HOME;ls" || a[6] != "" || a[7] != "a b" {
		t.Errorf("it got %q", a)
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("the sound, or what the program left beside it, was kept: %v", left)
	}
	if _, err := os.Stat("hurt"); err == nil {
		t.Error("a shell read the name of the file")
	}
}

func TestWhatAProgramMayAnswer(t *testing.T) {
	for then, want := range map[string]string{
		`echo '{"text":" hola ","language":"es"}'`: "hola",
		`printf '{"text":"uno\\ndos"}'`:            "uno\ndos",
		`echo '{no json'`:                          "{no json",
		`echo '[BLANK_AUDIO]'`:                     "",
		`exit 0`:                                   "",
		`echo '{"words":[]}'`:                      `! could not write it down: its JSON has no "text".`,
		`echo hola; echo first >&2; echo 'error: no model' >&2; echo '  -h  help' >&2; exit 3`: "! could not write it down: no model.",
		`exit 3`:   "! could not write it down: it gave no answer (exit status 3).",
		`exec yes`: "! could not write it down: its answer was far too long.",
	} {
		bin, _ := program(t, then)
		got, err := mine(t, Ask{Engine: Command, Line: `"` + bin + `" {file}`})
		if err != nil {
			got = "!" + strings.TrimPrefix(err.Error(), "say-it")
		}
		if got != want {
			t.Errorf("%s: %q, want %q", then, got, want)
		}
	}
	if _, err := mine(t, Ask{Engine: Command, Line: "no-such-program-here {file}"}); err == nil || !strings.Contains(err.Error(), "there is no program no-such-program-here on the computer") {
		t.Errorf("a program that is not there: %v", err)
	}
	if _, err := mine(t, Ask{Engine: Command}); err == nil || !strings.Contains(err.Error(), "no command yet") {
		t.Errorf("no program: %v", err)
	}
}

// Nothing of one's own is asked unless it was chosen, and nothing steps in for it.
func TestOnesOwnIsAskedOnlyWhenChosen(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { t.Error("the server was asked") }))
	defer srv.Close()
	bin, args := program(t, "echo hola")
	ask := Ask{Lang: "es", Remote: Remote{URL: srv.URL}, Line: `"` + bin + `" {file}`}
	d := desk(withHex(&fake{err: errors.New("no")}), none, none)
	for _, e := range []string{Auto, Hex, TinyASR, Mac, Whistle} {
		ask.Engine = e
		if got, err := d.Hear(t.Context(), Sound{1}, ask); err == nil {
			t.Errorf("%s: %+v", e, got)
		}
	}
	if a := args(); a[0] != "" {
		t.Errorf("the program was asked: %q", a)
	}
	works := &fake{text: "hola"}
	d = desk(withHex(works), broken(t), none)
	for _, a := range []Ask{{Engine: Server, Lang: Auto}, {Engine: Command, Lang: Auto}, {Engine: Whistle, Lang: Auto}, {Engine: TinyASR, Lang: "de"}, {Engine: Auto, Lang: "de"}, {Engine: Whistle, Lang: "pt"}} {
		got, err := d.Hear(t.Context(), Sound{1}, a)
		var f *Failed
		if !errors.As(err, &f) || works.lang != "" {
			t.Errorf("%+v: %+v %v", a, got, err)
		}
	}
}

func TestLongSoundIsCutWhereItIsQuiet(t *testing.T) {
	s := make(Sound, 10*Rate)
	for i := range s {
		s[i] = 1000
	}
	clear(s[3*Rate+Rate/2 : 3*Rate+Rate/2+Rate/5])
	parts := s.parts(4 * Rate)
	n := 0
	for _, p := range parts {
		if n += len(p); len(p) > 4*Rate || len(p) == 0 {
			t.Errorf("a part of %d samples", len(p))
		}
	}
	if n != len(s) || len(parts) != 3 || len(parts[0]) < 3*Rate+Rate/2 || len(parts[0]) > 3*Rate+Rate/2+Rate/5 {
		t.Errorf("%d parts, the first of %d samples, %d in all", len(parts), len(parts[0]), n)
	}
	if p := s.parts(len(s)); len(p) != 1 {
		t.Errorf("a short one in %d parts", len(p))
	}
}

// touchy is a module that imports a.<name> and calls it as it starts, as cactus.wasm does with what it is not to have.
func touchy(name byte) []byte {
	return []byte("\x00asm\x01\x00\x00\x00" + "\x01\x04\x01\x60\x00\x00" + "\x02\x07\x01\x01a\x01" + string(name) + "\x00\x00" +
		"\x03\x02\x01\x00" + "\x05\x03\x01\x00\x01" + "\x07\x05\x01\x01r\x00\x01" + "\x0a\x06\x01\x04\x00\x10\x00\x0b")
}

// Whistle's module is a program from elsewhere: it gets memory and an empty environment, and nothing else.
func TestWhistleMayOnlyCompute(t *testing.T) {
	for _, name := range []byte("abcdefghinop") {
		f := filepath.Join(t.TempDir(), "m.wasm")
		if err := os.WriteFile(f, touchy(name), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := newWhistle([]string{f, f}); err == nil || !strings.HasPrefix(err.Error(), "the speech engine ") || strings.Contains(err.Error(), "\n") {
			t.Errorf("a.%c: %v", name, err)
		}
	}
	r := wazero.NewRuntime(t.Context())
	defer r.Close(t.Context())
	c, err := r.CompileModule(t.Context(), []byte("\x00asm\x01\x00\x00\x00\x01\x04\x01\x60\x00\x00\x02\x07\x01\x01b\x01x\x00\x00"))
	if err != nil {
		t.Fatal(err)
	}
	if err := grant(t.Context(), r, c); err == nil {
		t.Error("it may import from elsewhere")
	}
}

// SMITHY_WHISTLE is a folder with Whistle's two files, and SMITHY_WAVS one with sounds as TestTheRealEngine has them.
func TestTheRealWhistle(t *testing.T) {
	dir := os.Getenv("SMITHY_WHISTLE")
	if dir == "" {
		t.Skip("SMITHY_WHISTLE is not set")
	}
	d := desk(noHex, none, &own{dir: dir, files: whistleFiles, open: newWhistle})
	begun := time.Now()
	d.whistle.warm()
	t.Logf("loaded in %v", time.Since(begun).Round(time.Millisecond))
	wavs, _ := filepath.Glob(filepath.Join(os.Getenv("SMITHY_WAVS"), "*.wav"))
	for _, w := range wavs {
		b, err := os.ReadFile(w)
		if err != nil {
			t.Fatal(err)
		}
		s, err := Parse(b[44:])
		if err != nil {
			t.Fatal(err)
		}
		for _, lang := range []string{Auto, "es"} {
			begun := time.Now()
			got, err := d.Hear(t.Context(), s, Ask{Engine: Whistle, Lang: lang})
			t.Logf("%s in %s, %.1f s of sound in %v: %q %v", filepath.Base(w), lang, float64(len(s))/Rate, time.Since(begun).Round(time.Millisecond), got.Text, err)
			if err != nil {
				t.Error(err)
			}
		}
		mem := d.whistle.vm.(*whistle).mod.Memory().Size()
		t.Logf("%d MB of memory", mem>>20)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.Hear(ctx, make(Sound, 2*Rate), Ask{Engine: Whistle, Lang: Auto}); !errors.Is(err, context.Canceled) {
		t.Errorf("given up: %v", err)
	}
}
