package dictation

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	enc "encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"

	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

type fake struct {
	text string
	err  error
	lang string
	of   []string
}

func (f *fake) hear(_ context.Context, _ Sound, lang string, likely []string) (string, error) {
	f.lang, f.of = lang, likely
	return f.text, f.err
}

func noHex() *found { return nil }

// none is an engine that is not downloaded.
var none = &own{dir: "/nowhere", files: whistleFiles}

func withHex(e engine) func() *found {
	return func() *found { return &found{engine: e, version: "4.0.0"} }
}

func TestParseTakesOnlyShortWholeSamples(t *testing.T) {
	s, err := Parse([]byte{1, 0, 0xff, 0xff, 0, 0x80})
	if err != nil || len(s) != 3 || s[0] != 1 || s[1] != -1 || s[2] != -32768 {
		t.Fatalf("%v %v", s, err)
	}
	for _, n := range []int{0, 3, MaxBytes + 2} {
		if _, err := Parse(make([]byte, n)); err == nil {
			t.Errorf("%d bytes taken", n)
		}
	}
	if _, err := Parse(make([]byte, MaxBytes)); err != nil {
		t.Error(err)
	}
}

func TestHexWritesItDownWhenItIsHere(t *testing.T) {
	h := &fake{text: "haz el deploy"}
	d := desk(withHex(h), &own{dir: t.TempDir(), files: modelFiles}, none)
	got, err := d.Hear(t.Context(), Sound{1}, Ask{Engine: Auto, Lang: Auto, Speaks: "Spanish"})
	if err != nil || got != (Heard{"haz el deploy", "Hex 4.0.0", ""}) || h.lang != Auto || strings.Join(h.of, ",") != "es,en" {
		t.Fatalf("%q %v, asked for %s of %v", got, err, h.lang, h.of)
	}
	if s := d.Status(); !s.Hex || s.Ready || s.HexVersion != "4.0.0" {
		t.Fatalf("%+v", s)
	}
}

// broken is TinyASR as if it were downloaded, with files it cannot read: that it is asked shows in the error.
func broken(t *testing.T) *own {
	o := &own{dir: t.TempDir(), open: newVM}
	for i, f := range modelFiles {
		_ = os.WriteFile(filepath.Join(o.dir, f.name), []byte{byte(i)}, 0o600)
		sum := sha256.Sum256([]byte{byte(i)})
		o.files = append(o.files, file{name: f.name, size: 1, sum: enc.EncodeToString(sum[:])})
	}
	return o
}

func TestWhoIsAsked(t *testing.T) {
	fails := withHex(&fake{err: errors.New("model load failed")})
	works := withHex(&fake{text: "hola"})
	strange := func() *found { return &found{version: "5.0.0", why: "Smithy does not know it."} }
	const hexFailed, tinyAsked, noTiny = "Hex 4.0.0 could not write it down: model load failed.", "TinyASR could not write it down", "the speech engine is not downloaded"
	for _, c := range []struct {
		name   string
		hex    func() *found
		tiny   bool
		engine string
		next   string
		want   string // how the error begins, "" when it is written down
	}{
		{"automatic, Hex works", works, true, Auto, Hex, ""},
		{"automatic, Hex fails", fails, true, Auto, Hex, tinyAsked},
		{"automatic, Hex fails and there is no other", fails, false, Auto, Hex, hexFailed},
		{"automatic, an unknown Hex", strange, true, Auto, TinyASR, tinyAsked},
		{"automatic, an unknown Hex and no other", strange, false, Auto, "", noTiny},
		{"automatic, nothing", noHex, false, Auto, "", noTiny},
		{"Hex, and it fails", fails, true, Hex, Hex, hexFailed},
		{"Hex, an unknown one", strange, true, Hex, "", "Hex 5.0.0 could not write it down: Smithy does not know it."},
		{"Hex, and it is not here", noHex, true, Hex, "", "Hex could not write it down: it is not on the computer"},
		{"TinyASR, with Hex here", works, true, TinyASR, TinyASR, tinyAsked},
		{"TinyASR, not downloaded, with Hex here", works, false, TinyASR, "", noTiny},
		{"the Mac's own", works, true, Mac, Mac, "The Mac's own recognizer could not write it down: it works only in"},
	} {
		o := &own{dir: t.TempDir(), files: modelFiles}
		if c.tiny {
			o = broken(t)
		}
		d := desk(c.hex, o, none)
		if got := d.Status().Next(c.engine); got != c.next {
			t.Errorf("%s: %q is next, want %q", c.name, got, c.next)
		}
		_, err := d.Hear(t.Context(), Sound{1}, Ask{Engine: c.engine, Lang: "es"})
		if (err == nil) != (c.want == "") || err != nil && !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	d := desk(works, broken(t), none)
	if _, err := d.Hear(t.Context(), Sound{1}, Ask{Engine: Auto, Lang: "--model"}); err == nil || errors.Is(err, ErrNoEngine) {
		t.Errorf("a language nobody knows: %v", err)
	}
	d = desk(withHex(&fake{err: errCannot}), &own{dir: t.TempDir(), files: modelFiles}, none)
	if _, err := d.Hear(t.Context(), Sound{1}, Ask{Engine: Auto, Lang: "es"}); err == nil || !strings.Contains(err.Error(), "it has no model for Spanish. You can download Parakeet v3") {
		t.Errorf("Hex without the language: %v", err)
	}
}

// fakeHex is a hex that keeps its arguments and the sound it was given, and answers as reply says.
func fakeHex(t *testing.T, reply string) (hex, func(string) string) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "hex")
	testkit.Exe(bin, "#!/bin/sh\ncd '"+dir+"'\necho \"$@\" >>args\ncp \"$2\" sound.wav\nstat -f %Lp \"$2\" >mode 2>/dev/null || stat -c %a \"$2\" >mode\n"+reply)
	return hex{bin: bin, version: "3.9.1"}, func(name string) string {
		b, _ := os.ReadFile(filepath.Join(dir, name))
		return string(b)
	}
}

func TestHexGetsAPrivateFileThatGoes(t *testing.T) {
	h, kept := fakeHex(t, `echo '{"version":6,"status":"transcript","text":" ya hice el merge "}'`)
	t.Setenv("TMPDIR", t.TempDir())
	got, err := h.hear(t.Context(), Sound{1, -2}, "es", nil)
	if err != nil || got != "ya hice el merge" {
		t.Fatalf("%q %v", got, err)
	}
	args := strings.Fields(kept("args"))
	if len(args) != 5 || args[0] != "transcribe" || strings.Join(args[2:], " ") != "--json --language es" {
		t.Fatalf("hex got %q", args)
	}
	if strings.TrimSpace(kept("mode")) != "600" {
		t.Errorf("the sound could be read by others: %s", kept("mode"))
	}
	want := "RIFF\x28\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00data\x04\x00\x00\x00\x01\x00\xfe\xff"
	if kept("sound.wav") != want {
		t.Errorf("the WAV is %q", kept("sound.wav"))
	}
	if left, _ := os.ReadDir(os.TempDir()); len(left) != 0 {
		t.Errorf("the sound was kept: %v", left)
	}
}

func TestHexWithoutTheLanguage(t *testing.T) {
	refuse := `echo '{"version":6,"status":"error","code":"invalid-value","message":"no"}'; exit 1`
	h, kept := fakeHex(t, `case "$*" in *parakeet_v3*) echo '{"status":"transcript","text":"hola"}';; *) `+refuse+`;; esac`)
	if got, err := h.hear(t.Context(), Sound{1}, Auto, nil); err != nil || got != "hola" {
		t.Fatalf("the model that knows it was not asked: %q %v, %s", got, err, kept("args"))
	}
	h, kept = fakeHex(t, refuse)
	if _, err := h.hear(t.Context(), Sound{1}, Auto, []string{"es", "en"}); !errors.Is(err, errCannot) || !strings.HasSuffix(strings.TrimSpace(kept("args")), "--language es") {
		t.Fatalf("%v after %s", err, kept("args"))
	}
}

func TestHexAnswers(t *testing.T) {
	for reply, want := range map[string]string{
		`echo '{"status":"error","code":"no-speech","message":"nothing"}'; exit 4`: "",
		`echo '{"status":"error","code":"busy","message":"Hex is busy"}'; exit 1`:  "Hex is busy",
		"echo first >&2; printf '\\033[31merror: oops\\033[0m\\n\\n' >&2; exit 3":  "oops",
		`exit 3`:     "it gave no answer (exit status 3)",
		`echo hello`: "it gave no answer",
	} {
		h, _ := fakeHex(t, reply)
		got, err := h.hear(t.Context(), Sound{1}, "en", nil)
		if got != "" || (err == nil) != (want == "") || err != nil && err.Error() != want {
			t.Errorf("%s gives %q %v", reply, got, err)
		}
	}
	h, _ := fakeHex(t, "sleep 20")
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	begun := time.Now()
	if _, err := h.hear(ctx, Sound{1}, "en", nil); !errors.Is(err, context.DeadlineExceeded) || time.Since(begun) > 10*time.Second {
		t.Errorf("a hex that hangs: %v after %v", err, time.Since(begun))
	}
}

func TestWhichHexIsHere(t *testing.T) {
	apps, home := t.TempDir(), t.TempDir()
	put := func(dir, id, version string) {
		c := filepath.Join(dir, "Hex.app", "Contents")
		if err := os.MkdirAll(c, 0o700); err != nil {
			t.Fatal(err)
		}
		plist := "<key>CFBundleIdentifier</key><string>" + id + "</string>\n<key>CFBundleShortVersionString</key>\n\t<string>" + version + "</string>"
		if err := os.WriteFile(filepath.Join(c, "Info.plist"), []byte(plist), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(apps, "com.kitlangton.Hex", "0.7.4")
	if got, _ := hexIn("darwin", home, apps); got != "" {
		t.Errorf("the older app has no command line: %s", got)
	}
	put(filepath.Join(home, "Applications"), "anomaly.hex", "4.0.0-beta.40")
	if got, v := hexIn("darwin", home, apps); got != filepath.Join(home, "Applications", "Hex.app", "Contents", "MacOS", "hex") || v != "4.0.0-beta.40" {
		t.Errorf("found %q %q", got, v)
	}
	if runtime.GOOS == "windows" {
		return
	}
	bin := t.TempDir()
	testkit.Exe(filepath.Join(bin, "hex"), "#!/bin/sh\necho 'hex dump 1.0'\n")
	testkit.Exe(filepath.Join(bin, "blood-hex"), "#!/bin/sh\necho 'blood-hex 4.1.0'\n")
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	if got, _ := hexIn("linux", home, ""); got != "" {
		t.Errorf("any program called hex is taken for it: %s", got)
	}
	_ = os.MkdirAll(filepath.Join(home, ".local", "share", "hex"), 0o700)
	if got, v := hexIn("linux", home, ""); got != filepath.Join(bin, "blood-hex") || v != "4.1.0" {
		t.Errorf("on Linux: %q %q", got, v)
	}
	for version, want := range map[string]string{"3.9.1": "", "4.0.0": "no speech model yet", "5.0.0": "does not know Hex 5.0.0 yet", "": "cannot tell which version"} {
		if why := (hex{version: version, data: home}).why(); (why == "") != (want == "") || !strings.Contains(why, want) {
			t.Errorf("Hex %s: %q, want %q", version, why, want)
		}
	}
}

// fakeHex4 follows the source of Hex 4.0.0-beta.40 (src/cli_cmd.blood); what it prints was checked against the real one.
func fakeHex4(t *testing.T, reply string, models ...string) (hex, func(string) string) {
	h, kept := fakeHex(t, `[ "$1" = --setting ] && { echo "model_path=$(cat picked 2>/dev/null || echo '(unset)')"; exit; }
[ "$1" = transcribe ] && { echo "error: unknown argument 'transcribe' (try --help)" >&2; exit 2; }
`+reply)
	h.version, h.data, h.homes = "4.0.0-beta.40", t.TempDir(), []string{filepath.Dir(h.bin)}
	_ = os.Mkdir(filepath.Join(h.data, "models"), 0o700)
	for _, m := range models {
		_ = os.WriteFile(filepath.Join(h.data, "models", m), nil, 0o600)
	}
	return h, kept
}

const v3, onlyEnglish = "parakeet-tdt-0.6b-v3-Q8_0.gguf", "parakeet-unified-en-0.6b-Q8_0.gguf"

func TestHex4(t *testing.T) {
	const says = `printf 'transcript: ya hice\nel merge\nmeta: backend=metal mode=offline asr_ms=495\n'; echo '[blood-hex] hooks' >&2`
	h, kept := fakeHex4(t, says, onlyEnglish, v3)
	got, err := h.hear(t.Context(), Sound{1, -2}, "es", nil)
	if err != nil || got != "ya hice\nel merge" {
		t.Fatalf("%q %v", got, err)
	}
	args := strings.Fields(kept("args"))
	if len(args) != 6 || args[0] != "--transcribe-wav" || args[2] != "--model" || filepath.Base(args[3]) != v3 || args[5] != "es" {
		t.Fatalf("hex got %q", args)
	}
	for reply, want := range map[string]string{
		`printf 'transcript: \nmeta: backend=metal\n'`:               "",
		`echo 'error: model load failed: out of memory' >&2; exit 1`: "model load failed: out of memory",
		`echo 'usage: hex'`: "its answer was not one Smithy knows",
	} {
		h, _ := fakeHex4(t, reply, v3)
		got, err := h.hear(t.Context(), Sound{1}, Auto, nil)
		if got != "" || (err == nil) != (want == "") || err != nil && err.Error() != want {
			t.Errorf("%s gives %q %v", reply, got, err)
		}
	}
	h, _ = fakeHex4(t, says, onlyEnglish)
	if _, err := h.hear(t.Context(), Sound{1}, Auto, []string{"es", "en"}); !errors.Is(err, errCannot) {
		t.Errorf("Spanish with a model that only knows English: %v", err)
	}
	// The person's own choice is asked for only where Hex has settings: asking would make them.
	if h.picked(); strings.Contains(kept("args"), "--setting") {
		t.Error("Hex was asked for settings it does not have")
	}
	mine := filepath.Join(h.data, "mine.gguf")
	for _, f := range []string{mine, filepath.Join(h.homes[0], "history.sqlite")} {
		_ = os.WriteFile(f, nil, 0o600)
	}
	_ = os.WriteFile(filepath.Join(filepath.Dir(h.bin), "picked"), []byte(mine), 0o600)
	if got := h.picked(); got != mine {
		t.Errorf("the person picked %q", got)
	}
	if got, err := h.hear(t.Context(), Sound{1}, "es", nil); err != nil || got == "" {
		t.Errorf("with a model of one's own: %q %v", got, err)
	}
}

func TestTheModelOfHex4(t *testing.T) {
	const tiny, cohere = "tinyasr-en-es-it-pt.tzf.gz", "cohere-transcribe-2.0-Q8_0.gguf"
	for _, c := range []struct {
		picked, here, lang, likely string
		file, code                 string
	}{
		{"", onlyEnglish + " " + v3, Auto, "es en", v3, Auto},
		{onlyEnglish, onlyEnglish + " " + v3, Auto, "es en", v3, Auto},
		{onlyEnglish, onlyEnglish + " " + v3, Auto, "en", onlyEnglish, "en"},
		{onlyEnglish, onlyEnglish + " " + v3, "en", "es en", onlyEnglish, "en"},
		{onlyEnglish, onlyEnglish, "es", "", "", ""},
		{onlyEnglish, onlyEnglish, Auto, "", "", ""},
		{cohere, cohere + " " + v3, "es", "", cohere, "es"},
		{"", tiny, Auto, "es en", tiny, "es"},
		{"", tiny, Auto, "", "", ""},
		{"mine.gguf", v3, "it", "", "mine.gguf", "it"},
		{"", "mine.gguf", "es", "", "", ""},
	} {
		file, code := choose4(c.picked, strings.Fields(c.here), c.lang, strings.Fields(c.likely))
		if file != c.file || code != c.code {
			t.Errorf("picked %q of %q, %s of %q: %q in %q, want %q in %q", c.picked, c.here, c.lang, c.likely, file, code, c.file, c.code)
		}
	}
}

func TestDownload(t *testing.T) {
	body := map[string]string{"/a": "first", "/b": "second"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if body[r.URL.Path] == "" {
			w.WriteHeader(404)
		}
		_, _ = w.Write([]byte(body[r.URL.Path]))
	}))
	defer srv.Close()
	pin := func(path, text string) file {
		sum := sha256.Sum256([]byte(text))
		return file{name: path[1:], url: srv.URL + path, size: int64(len(text)), sum: enc.EncodeToString(sum[:])}
	}
	o := &own{dir: filepath.Join(t.TempDir(), "speech"), client: srv.Client(), files: []file{pin("/a", "first"), pin("/b", "second")}}
	d := desk(noHex, o, none)
	wait := func() Status {
		for range 500 {
			if s := d.Status(); !s.Busy {
				return s
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("it does not end")
		return Status{}
	}
	if s := d.Status(); s.Ready || s.Size != 11 {
		t.Fatalf("%+v", s)
	}
	body["/b"] = "sec0nd"
	_ = d.Fetch(TinyASR)
	if s := wait(); s.Ready || !strings.Contains(s.Err, "not the file smithy expects") {
		t.Fatalf("other bytes than the pinned ones were taken: %+v", s)
	}
	body["/b"] = "second"
	_ = d.Fetch(TinyASR)
	if s := wait(); !s.Ready || s.Err != "" || s.Got != 11 {
		t.Fatalf("%+v", s)
	}
	if es, _ := os.ReadDir(o.dir); len(es) != 2 {
		t.Errorf("left over: %v", es)
	}
	// Changed on disk: not loaded, and gone, so that it is asked for again.
	_ = os.WriteFile(filepath.Join(o.dir, "a"), []byte("f1rst"), 0o600)
	if _, err := d.Hear(t.Context(), Sound{1}, Ask{Engine: Auto, Lang: "en"}); !errors.Is(err, ErrNoEngine) || d.Status().Ready {
		t.Errorf("%v %+v", err, d.Status())
	}
	if err := d.Remove(TinyASR); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(o.dir); !os.IsNotExist(err) {
		t.Error("the files stay")
	}
}

// The module is a program from elsewhere: what keeps it harmless is that it can ask for nothing.
func TestTheModuleImportsNothing(t *testing.T) {
	code, err := unpack(module)
	if err != nil {
		t.Fatal(err)
	}
	r := wazero.NewRuntime(t.Context())
	defer r.Close(t.Context())
	m, err := r.CompileModule(t.Context(), code)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(m.ImportedFunctions()) + len(m.ImportedMemories()); n != 0 {
		t.Fatalf("it imports %d things", n)
	}
	var bad [3]string
	for i, text := range []string{"no", "model", "here"} {
		bad[i] = filepath.Join(t.TempDir(), "model.gz")
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		_, _ = z.Write([]byte(text))
		_ = z.Close()
		if err := os.WriteFile(bad[i], b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := newVM(bad[:]); err == nil || !strings.HasPrefix(err.Error(), "the speech engine: ") {
		t.Fatalf("a model it cannot read: %v", err)
	}
}

// SMITHY_SPEECH is a folder with the engine's files and *.wav (16 kHz, mono, a header of 44 bytes), each with the words it must hear in a .txt.
func TestTheRealEngine(t *testing.T) {
	dir := os.Getenv("SMITHY_SPEECH")
	if dir == "" {
		t.Skip("SMITHY_SPEECH is not set")
	}
	d := desk(noHex, &own{dir: dir, files: modelFiles, open: newVM}, none)
	wavs, _ := filepath.Glob(filepath.Join(dir, "*.wav"))
	for _, w := range wavs {
		b, err := os.ReadFile(w)
		if err != nil {
			t.Fatal(err)
		}
		s, err := Parse(b[44:])
		if err != nil {
			t.Fatal(err)
		}
		begun := time.Now()
		got, err := d.Hear(t.Context(), s, Ask{Engine: TinyASR, Lang: Auto})
		want, _ := os.ReadFile(strings.TrimSuffix(w, "wav") + "txt")
		t.Logf("%s, %.1f s of sound in %v: %q", filepath.Base(w), float64(len(s))/Rate, time.Since(begun).Round(time.Millisecond), got.Text)
		if err != nil || got.Text != strings.TrimSpace(string(want)) {
			t.Errorf("%s: %q %v, want %q", w, got, err, want)
		}
	}
	d.own.unload()
	begun := time.Now()
	d.Warm(TinyASR)
	for {
		d.own.use.Lock()
		vm := d.own.vm
		d.own.use.Unlock()
		if vm != nil {
			break
		}
		if time.Since(begun) > 20*time.Second {
			t.Fatal("it does not warm up")
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Logf("loaded in %v", time.Since(begun).Round(time.Millisecond))
	if got, err := d.Hear(t.Context(), make(Sound, 2*Rate), Ask{Engine: TinyASR, Lang: Auto, Speaks: "Spanish"}); got.Text != "" || err != nil {
		t.Errorf("silence is %q %v", got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.Hear(ctx, make(Sound, 2*Rate), Ask{Engine: TinyASR, Lang: Auto}); !errors.Is(err, context.Canceled) {
		t.Errorf("given up: %v", err)
	}
}

// SMITHY_REAL_HEX is a real Hex (3 or 4) and SMITHY_WAVS a folder with sounds as above: what this machine's Hex hears in them.
func TestTheRealHex(t *testing.T) {
	bin := os.Getenv("SMITHY_REAL_HEX")
	if bin == "" {
		t.Skip("SMITHY_REAL_HEX is not set")
	}
	t.Setenv("SMITHY_HEX", bin)
	d := desk(findHex, &own{dir: t.TempDir(), files: modelFiles}, none)
	t.Logf("%+v", d.Status())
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
		begun := time.Now()
		got, err := d.Hear(t.Context(), s, Ask{Engine: Hex, Lang: Auto, Speaks: "Spanish"})
		want, _ := os.ReadFile(strings.TrimSuffix(w, "wav") + "txt")
		t.Logf("%s in %v: %+v", filepath.Base(w), time.Since(begun).Round(time.Millisecond), got)
		if err != nil || got.Text != strings.TrimSpace(string(want)) {
			t.Errorf("%s: %q %v, want %q", w, got.Text, err, want)
		}
	}
}
