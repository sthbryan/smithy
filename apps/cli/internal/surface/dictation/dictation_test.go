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

func noHex() engine { return nil }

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
	d := desk(func() engine { return h }, &own{dir: t.TempDir(), files: modelFiles})
	got, err := d.Hear(t.Context(), Sound{1}, Auto, "Spanish")
	if err != nil || got != "haz el deploy" || h.lang != Auto || strings.Join(h.of, ",") != "es,en" {
		t.Fatalf("%q %v, asked for %s of %v", got, err, h.lang, h.of)
	}
	if s := d.Status(); !s.Hex || s.Ready {
		t.Fatalf("%+v", s)
	}
}

func TestWithoutAModelTheEngineIsAskedFor(t *testing.T) {
	for name, hex := range map[string]func() engine{
		"no Hex":                   noHex,
		"Hex without the language": func() engine { return &fake{err: errCannot} },
	} {
		d := desk(hex, &own{dir: t.TempDir(), files: modelFiles})
		if _, err := d.Hear(t.Context(), Sound{1}, "es", ""); !errors.Is(err, ErrNoEngine) {
			t.Errorf("%s: %v", name, err)
		}
	}
	d := desk(func() engine { return &fake{err: errors.New("Hex: busy")} }, &own{dir: t.TempDir(), files: modelFiles})
	if _, err := d.Hear(t.Context(), Sound{1}, "es", ""); err == nil || err.Error() != "Hex: busy" {
		t.Errorf("what Hex said is lost: %v", err)
	}
	if _, err := d.Hear(t.Context(), Sound{1}, "--model", ""); err == nil || errors.Is(err, ErrNoEngine) {
		t.Errorf("a language nobody knows: %v", err)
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
	return hex{bin}, func(name string) string {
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
		`echo '{"status":"error","code":"busy","message":"Hex is busy"}'; exit 1`:  "Hex: Hex is busy",
		`echo oops >&2; exit 3`: "Hex gave no answer: exit status 3",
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

func TestOnlyTheNewHexIsHex(t *testing.T) {
	apps, home := t.TempDir(), t.TempDir()
	put := func(dir, id string) {
		c := filepath.Join(dir, "Hex.app", "Contents")
		if err := os.MkdirAll(c, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(c, "Info.plist"), []byte("<string>"+id+"</string>"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(apps, "com.kitlangton.Hex")
	if got := hexIn("darwin", home, apps); got != "" {
		t.Errorf("the older app has no command line: %s", got)
	}
	put(filepath.Join(home, "Applications"), "anomaly.hex")
	if got := hexIn("darwin", home, apps); got != filepath.Join(home, "Applications", "Hex.app", "Contents", "MacOS", "hex") {
		t.Errorf("found %q", got)
	}
	bin := t.TempDir()
	testkit.Exe(filepath.Join(bin, "hex"), "#!/bin/sh\n")
	t.Setenv("PATH", bin)
	if got := hexIn("linux", home, ""); got != "" {
		t.Errorf("any program called hex is taken for it: %s", got)
	}
	_ = os.MkdirAll(filepath.Join(home, ".local", "share", "hex"), 0o700)
	if got := hexIn("linux", home, ""); runtime.GOOS != "windows" && got == "" {
		t.Error("not found on Linux")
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
		return file{path[1:], srv.URL + path, int64(len(text)), enc.EncodeToString(sum[:])}
	}
	o := &own{dir: filepath.Join(t.TempDir(), "speech"), client: srv.Client(), files: []file{pin("/a", "first"), pin("/b", "second")}}
	d := desk(noHex, o)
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
	d.Fetch()
	if s := wait(); s.Ready || !strings.Contains(s.Err, "not the file smithy expects") {
		t.Fatalf("other bytes than the pinned ones were taken: %+v", s)
	}
	body["/b"] = "second"
	d.Fetch()
	if s := wait(); !s.Ready || s.Err != "" || s.Got != 11 {
		t.Fatalf("%+v", s)
	}
	if es, _ := os.ReadDir(o.dir); len(es) != 2 {
		t.Errorf("left over: %v", es)
	}
	// Changed on disk: not loaded, and gone, so that it is asked for again.
	_ = os.WriteFile(filepath.Join(o.dir, "a"), []byte("f1rst"), 0o600)
	if _, err := d.Hear(t.Context(), Sound{1}, "en", ""); !errors.Is(err, ErrNoEngine) || d.Status().Ready {
		t.Errorf("%v %+v", err, d.Status())
	}
	if err := d.Remove(); err != nil {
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
	if _, err := newVM(bad); err == nil || !strings.HasPrefix(err.Error(), "the speech engine: ") {
		t.Fatalf("a model it cannot read: %v", err)
	}
}

// SMITHY_SPEECH is a folder with the engine's files and *.wav (16 kHz, mono, a header of 44 bytes), each with the words it must hear in a .txt.
func TestTheRealEngine(t *testing.T) {
	dir := os.Getenv("SMITHY_SPEECH")
	if dir == "" {
		t.Skip("SMITHY_SPEECH is not set")
	}
	d := desk(noHex, &own{dir: dir, files: modelFiles})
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
		got, err := d.Hear(t.Context(), s, Auto, "")
		want, _ := os.ReadFile(strings.TrimSuffix(w, "wav") + "txt")
		t.Logf("%s, %.1f s of sound in %v: %q", filepath.Base(w), float64(len(s))/Rate, time.Since(begun).Round(time.Millisecond), got)
		if err != nil || got != strings.TrimSpace(string(want)) {
			t.Errorf("%s: %q %v, want %q", w, got, err, want)
		}
	}
	d.own.unload()
	begun := time.Now()
	d.Warm()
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
	if got, err := d.Hear(t.Context(), make(Sound, 2*Rate), Auto, "Spanish"); got != "" || err != nil {
		t.Errorf("silence is %q %v", got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.Hear(ctx, make(Sound, 2*Rate), Auto, ""); !errors.Is(err, context.Canceled) {
		t.Errorf("given up: %v", err)
	}
}
