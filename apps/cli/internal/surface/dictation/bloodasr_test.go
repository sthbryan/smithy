package dictation

import (
	"context"
	"crypto/sha256"
	enc "encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestBloodTalks(t *testing.T) {
	for _, c := range []struct {
		lang, speaks string
		want         []string
	}{
		{Auto, "Spanish", []string{"es", "en"}},
		{Auto, "English", []string{"en"}},
		{Auto, "Dutch", []string{"en"}}, // it does not know it
		{Auto, "", []string{"en"}},
		{"fr", "Spanish", []string{"fr"}},
		{"nl", "Spanish", []string{"es", "en"}}, // chosen for another engine
	} {
		if got := BloodTalks(c.lang, c.speaks); !slices.Equal(got, c.want) {
			t.Errorf("%s, answered in %s: %v", c.lang, c.speaks, got)
		}
	}
	for _, l := range BloodLanguages {
		if len(bloodLanguages([]string{l})) != 1 || !slices.Contains(LanguagesOf(Blood), l) {
			t.Errorf("no file for %s", l)
		}
	}
}

// A language is a part of a larger file, and another choice of language needs another one.
func TestALanguageInsideAFile(t *testing.T) {
	whole := "program|hola|hello|rest"
	ranges := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ranges {
			r.Header.Del("Range")
		}
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader(whole))
	}))
	defer srv.Close()
	part := func(s string) file {
		sum := sha256.Sum256([]byte(s))
		return file{name: s, url: srv.URL, size: int64(len(s)), sum: enc.EncodeToString(sum[:]), skip: int64(strings.Index(whole, s))}
	}
	now := []file{part("hola")}
	o := &own{dir: t.TempDir(), client: srv.Client(), more: func() []file { return now }}
	if err := o.fetch(t.Context()); err != nil || !o.ready() {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(o.dir, "hola")); string(b) != "hola" {
		t.Errorf("%q", b)
	}
	now = append(now, part("hello"))
	if s := o.status(); s.Ready || s.Got != 4 || s.Size != 9 {
		t.Errorf("with one of two: %+v", s)
	}
	ranges = false
	if err := o.fetch(t.Context()); err == nil || o.ready() {
		t.Errorf("a server that gives the whole file: %v", err)
	}
}

// The module may open what it is handed, and nothing else on the disk.
func TestBloodOpensOnlyItsFiles(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b := &blood{files: map[string]*os.File{"/ready1": f}}
	for _, name := range []string{"", "/etc/passwd", "ready1", "/ready2", f.Name()} {
		if n := b.number(name); n != -1 {
			t.Errorf("%q is number %d", name, n)
		}
	}
	n := b.number("/ready1")
	if n != bloodFirst || b.number("/ready1") != n || b.file(uint32(n)) != f { // #nosec G115 -- 3
		t.Errorf("its own is number %d", n)
	}
	for _, fd := range []uint32{0, 1, 2, 4, 1 << 31, 1<<32 - 1} {
		if b.file(fd) != nil {
			t.Errorf("%d is a file", fd)
		}
	}
	delete(b.files, "/ready1")
	if b.file(bloodFirst) != nil {
		t.Error("it keeps what was taken away")
	}
	// It gets six calls, all of env; a module that wants more does not start.
	m := filepath.Join(t.TempDir(), "m.wasm")
	if err := os.WriteFile(m, touchy('a'), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := newBlood([]string{m, m}); err == nil {
		t.Error("it may import from elsewhere")
	}
}

// SMITHY_BLOODASR is a folder for BloodASR's files, which are downloaded when they are not there, and SMITHY_WAVS one with
// sounds as TestTheRealEngine has them.
func TestTheRealBlood(t *testing.T) {
	dir := os.Getenv("SMITHY_BLOODASR")
	if dir == "" {
		t.Skip("SMITHY_BLOODASR is not set")
	}
	d := desk(noHex, none, none)
	d.blood = &own{dir: dir, client: http.DefaultClient, files: bloodBase, open: newBlood, more: func() []file { return bloodLanguages([]string{"es", "en"}) }}
	if err := d.blood.fetch(t.Context()); err != nil {
		t.Fatal(err)
	}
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
		got, err := d.Hear(t.Context(), s, Ask{Engine: Blood, Lang: Auto})
		if err != nil {
			t.Error(err)
		}
		t.Logf("%s, %.1f s of sound in %v: %q", filepath.Base(w), float64(len(s))/Rate, time.Since(begun).Round(time.Millisecond), got.Text)
	}
	if got, err := d.Hear(t.Context(), make(Sound, 2*Rate), Ask{Engine: Blood, Lang: Auto}); err != nil || got.Text != "" {
		t.Errorf("silence: %q %v", got.Text, err)
	}
	long := make(Sound, 0, int(MaxTime.Seconds())*Rate)
	if len(wavs) > 0 {
		b, _ := os.ReadFile(wavs[0])
		one, _ := Parse(b[44:])
		for len(long)+len(one) < cap(long) {
			long = append(long, one...)
		}
		begun := time.Now()
		got, err := d.Hear(t.Context(), long, Ask{Engine: Blood, Lang: "es"})
		t.Logf("%.0f s of sound in %v, %d words, %v", float64(len(long))/Rate, time.Since(begun).Round(time.Millisecond), len(strings.Fields(got.Text)), err)
	}
	// What a power cut left of the unpacked file is made anew.
	d.blood.unload()
	if err := os.WriteFile(filepath.Join(dir, "es.laid"), []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err1 := d.Hear(t.Context(), make(Sound, Rate), Ask{Engine: Blood, Lang: "es"})
	_, err2 := d.Hear(t.Context(), make(Sound, Rate), Ask{Engine: Blood, Lang: "es"})
	if err2 != nil {
		t.Errorf("a broken file: %v, then %v", err1, err2)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.Hear(ctx, make(Sound, 2*Rate), Ask{Engine: Blood, Lang: Auto}); !errors.Is(err, context.Canceled) {
		t.Errorf("given up: %v", err)
	}
}
