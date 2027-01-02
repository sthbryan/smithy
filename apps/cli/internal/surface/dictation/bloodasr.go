package dictation

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// BloodASR (github.com/SaddexRnx/BloodASR, Apache-2.0) runs TinyASR's models one language at a time and reads them from
// the disk a piece at a time, so it needs little memory. Its engine for browsers and what tells languages apart come from
// one commit, the languages from inside its programs for Linux of version 0.1.0, as its own web app gets them.
const (
	bloodAt    = "https://raw.githubusercontent.com/SaddexRnx/BloodASR/0ff88a0c09c547f6d0f14ae1c81e01301e784fdc/"
	bloodFiles = "https://github.com/SaddexRnx/BloodASR/releases/download/v0.1.0/bloodasr-"
	bloodSkip  = 1617361
)

var bloodBase = []file{
	{name: "engine.wasm", url: bloodAt + "docs/app/engine.wasm", size: 738041, sum: "e64ba945bf0fd739fc59ce6d661d81377d2caa820c2c3cc358dead28643aead1"},
	{name: "languages.bin", url: bloodAt + "models/languages.bin", size: 4443098, sum: "fd4535843d26625a3267b5ca269e145007c62188da718672930bb409653e64bc"},
}

var bloodPacks = map[string]file{
	"en": bloodPack("en", 30389548, "c713954c2c20783b69137478aa4330fe66e5e21dac39aef8862dd6dc0f045ba5"),
	"es": bloodPack("es", 29192494, "cbafacc86e90f52e5abd5a61e0cc878626c8c0288496ad9e3993940b6e7d5edd"),
	"it": bloodPack("it", 29193061, "bdd922bd866aea46a9a0f8e76e934e8d9907f7a22ce21fadd84e248fd11e94f6"),
	"pt": bloodPack("pt", 29193944, "160a8b7c6f07fb4504e6a37d40e5e0bf21ddd5e86f73b7810b3b7fbbc6f732c7"),
	"de": bloodPack("de", 30367436, "63844e8dfc9a908348820291b4fb69f4be57058d43e4ba72a445143623f38f15"),
	"fr": bloodPack("fr", 30367036, "f394b3d33420ab75ee3a5aaf8ce60103dc82d97f1ed74e89de573ac7b65de2d3"),
	"pl": bloodPack("pl", 30490803, "15ef7484946f9db4f8dbf9fb8efc196b7017b595e4b606525eb47c8e4dc04c09"),
}

func bloodPack(code string, size int64, sum string) file {
	return file{name: code + ".bin", url: bloodFiles + code + "-linux-x64", size: size, sum: sum, skip: bloodSkip}
}

// BloodLanguages are the ones of bloodPacks that Smithy knows by name; BloodASR has more.
var BloodLanguages = []string{"en", "es", "it", "pt", "de", "fr", "pl"}

// BloodTalks are the languages BloodASR needs for somebody who chose lang and is answered in speaks: the one they chose,
// else theirs and English. The likeliest comes first.
func BloodTalks(lang, speaks string) []string {
	if slices.Contains(BloodLanguages, lang) {
		return []string{lang}
	}
	if c := code(speaks); c != "en" && slices.Contains(BloodLanguages, c) {
		return []string{c, "en"}
	}
	return []string{"en"}
}

// bloodLanguages are the packs of langs, for own.more.
func bloodLanguages(langs []string) (l []file) {
	for _, c := range langs {
		if f, ok := bloodPacks[c]; ok {
			l = append(l, f)
		}
	}
	return l
}

// blood is the module with its languages open. Its calls run on the caller's goroutine, one at a time.
type blood struct {
	run   wazero.Runtime
	mod   api.Module
	files map[string]*os.File // what it may open, by the name it asks for
	open  []string            // the names it did open; its number for one is the place here, from bloodFirst
	langs []string
	desks map[string]uint64
}

const (
	// bloodFirst is the number of the first file it opens, after the three every program has.
	bloodFirst = 3
	// bloodOut is the room for the answer to one step, in bytes.
	bloodOut = 1 << 20
	// bloodSure is how sure it has to be of a language, from 0 to 1, to leave the likeliest one.
	bloodSure = 0.7
)

// newBlood loads the module. files are it, what tells languages apart, and one for each language, named by its code.
func newBlood(files []string) (_ running, err error) {
	ctx := ownMemory(context.Background())
	code, err := os.ReadFile(files[0])
	if err != nil {
		return nil, err
	}
	b := &blood{run: wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithMemoryLimitPages(maxMemory)), files: map[string]*os.File{}, desks: map[string]uint64{}}
	defer func() {
		if err != nil {
			b.close()
		}
	}()
	if err := b.grant(ctx); err != nil {
		return nil, err
	}
	if b.mod, err = b.run.InstantiateWithConfig(ctx, code, wazero.NewModuleConfig().WithStartFunctions()); err != nil {
		return nil, err
	}
	if _, err := b.call("__wasm_call_ctors"); err != nil {
		return nil, err
	}
	if b.files["/finder"], err = os.Open(files[1]); err != nil {
		return nil, err
	}
	for i, f := range files[2:] {
		if err := b.language(f, uint64(i+1)); err != nil { // #nosec G115 -- a few languages
			return nil, err
		}
	}
	return b, nil
}

// language opens the language in the file at path as number n. The first time it lays it out for use in a file beside it.
func (b *blood) language(path string, n uint64) error {
	code := strings.TrimSuffix(filepath.Base(path), ".bin")
	name, laid := "/ready"+strconv.FormatUint(n, 10), strings.TrimSuffix(path, ".bin")+".laid"
	if _, err := os.Stat(laid); err != nil {
		if err := b.lay(path, laid, name, n); err != nil {
			return err
		}
	}
	f, err := os.Open(laid) // #nosec G304 -- one of smithy's own
	if err != nil {
		return err
	}
	b.files[name] = f
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	desk, err := b.call("asr_open", 0, 0, uint64(fi.Size()), n) // #nosec G115 -- a size
	if err != nil || desk == 0 {
		_ = os.Remove(laid) // made anew the next time
		return errors.Join(err, errors.New("the speech engine cannot read its file for "+code))
	}
	b.langs, b.desks[code] = append(b.langs, code), desk
	return nil
}

func (b *blood) lay(path, laid, name string, n uint64) error {
	small, err := os.Open(path) // #nosec G304 -- one of smithy's own
	if err != nil {
		return err
	}
	defer small.Close()
	fi, err := small.Stat()
	if err != nil {
		return err
	}
	out, err := os.CreateTemp(filepath.Dir(laid), ".laid-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	b.files["/small"], b.files[name] = small, out
	size, err := b.call("asr_prepare", 0, 0, uint64(fi.Size()), n) // #nosec G115 -- a size
	delete(b.files, "/small")
	delete(b.files, name)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && uint32(size) == 0 { // #nosec G115 -- a 32-bit answer
		err = errors.New("the speech engine cannot use what was downloaded")
	}
	if err != nil {
		return err
	}
	return os.Rename(out.Name(), laid)
}

// grant gives the module the six calls it makes for files. It gets the ones in b.files and no others.
func (b *blood) grant(ctx context.Context) error {
	m := b.run.NewHostModuleBuilder("env")
	// move reads or writes n bytes of its memory at p, off bytes into the file fd.
	move := func(mod api.Module, fd, p, n uint32, do func(f *os.File, part []byte) (int, error)) int64 {
		f := b.file(fd)
		part, ok := mod.Memory().Read(p, n)
		if !ok || f == nil {
			return -1
		}
		k, err := do(f, part)
		if err != nil && !errors.Is(err, io.EOF) {
			return -1
		}
		return int64(k)
	}
	for name, f := range map[string]any{
		"open": func(_ context.Context, mod api.Module, p, _, _ uint32) int32 {
			raw, _ := mod.Memory().Read(p, 64)
			s, _, _ := strings.Cut(string(raw), "\x00")
			return b.number(s)
		},
		"close": func(context.Context, uint32) int32 { return 0 },
		// It may read and write all it can open: the files themselves are open for no more than they should be.
		"fcntl": func(context.Context, uint32, uint32, uint32) int32 { return int32(os.O_RDWR) },
		"fstat": func(_ context.Context, mod api.Module, _, p uint32) int32 {
			if part, ok := mod.Memory().Read(p, 96); ok {
				clear(part)
			}
			return 0
		},
		"pread": func(_ context.Context, mod api.Module, fd, p, n uint32, off int64) int64 {
			return move(mod, fd, p, n, func(f *os.File, part []byte) (int, error) { return f.ReadAt(part, off) })
		},
		"pwrite": func(_ context.Context, mod api.Module, fd, p, n uint32, off int64) int64 {
			return move(mod, fd, p, n, func(f *os.File, part []byte) (int, error) { return f.WriteAt(part, off) })
		},
	} {
		m.NewFunctionBuilder().WithFunc(f).Export(name)
	}
	_, err := m.Instantiate(ctx)
	return err
}

// number is what the module calls the file name by once it opened it, -1 when it may not.
func (b *blood) number(name string) int32 {
	if b.files[name] == nil {
		return -1
	}
	i := slices.Index(b.open, name)
	if i < 0 {
		i, b.open = len(b.open), append(b.open, name)
	}
	return int32(i + bloodFirst) // #nosec G115 -- a few files
}

// file is the one of that number, nil when there is none or no more.
func (b *blood) file(fd uint32) *os.File {
	if i := int(fd) - bloodFirst; i >= 0 && i < len(b.open) {
		return b.files[b.open[i]]
	}
	return nil
}

func (b *blood) close() {
	_ = b.run.Close(context.Background())
	for _, f := range b.files {
		_ = f.Close()
	}
}

func (b *blood) call(name string, args ...uint64) (uint64, error) {
	return callModule(b.mod, name, args...)
}

// put copies p into the module and gives where, for free.
func (b *blood) put(p []byte) (uint64, error) {
	at, err := b.call("blood_alloc", uint64(max(len(p), 2)), 16)
	if err == nil && (at == 0 || !b.mod.Memory().Write(uint32(at), p)) { // #nosec G115 -- an address in 32-bit memory
		err = errors.New("the speech engine has no memory left")
	}
	return at, err
}

func (b *blood) free(at uint64, n int) { _, _ = b.call("blood_free", at, uint64(max(n, 2))) } // #nosec G115 -- a length

func (b *blood) hear(ctx context.Context, s Sound, lang string, _ []string) (string, error) {
	pad := make(Sound, quiet)
	s = slices.Concat(pad, s, pad)
	if lang == Auto {
		var err error
		if lang, err = b.which(s); err != nil {
			return "", err
		}
	}
	desk, ok := b.desks[lang]
	if !ok {
		return "", errCannot
	}
	if _, err := b.call("asr_begin", desk, 0, 0); err != nil {
		return "", err
	}
	out, err := b.put(make([]byte, bloodOut))
	if err != nil {
		return "", err
	}
	defer b.free(out, bloodOut)
	var all []string
	for at := 0; at < len(s); at += step {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		end, what := min(at+step, len(s)), uint64(0)
		if end == len(s) {
			what = 2 // that was all
		}
		if all, err = b.step(desk, s[at:end], what, out, all); err != nil {
			return "", err
		}
	}
	return strings.TrimSpace(strings.Join(all, " ")), nil
}

// step hands in a part of the sound. The words that come back take the place of those in all from a number on.
func (b *blood) step(desk uint64, s Sound, what, out uint64, all []string) ([]string, error) {
	p := s.bytes()
	at, err := b.put(p)
	if err != nil {
		return nil, err
	}
	defer b.free(at, len(p))
	n, err := b.call("asr_hear", desk, at, uint64(len(s)), what, out, bloodOut)
	if err != nil {
		return nil, err
	}
	raw, _ := b.mod.Memory().Read(uint32(out), uint32(n)) // #nosec G115 -- within bloodOut
	var a struct {
		From  int
		Words [][]any
	}
	if n == 0 || json.Unmarshal(raw, &a) != nil || a.From < 0 || a.From > len(all) {
		return nil, errors.New("the speech engine gave up")
	}
	all = all[:a.From]
	for _, w := range a.Words {
		if len(w) > 0 {
			if t, ok := w[0].(string); ok {
				all = append(all, t)
			}
		}
	}
	return all, nil
}

// which is the language spoken in s, of the ones that are open, whose first is the likeliest.
func (b *blood) which(s Sound) (string, error) {
	if len(b.langs) == 0 {
		return "", errCannot
	}
	best := b.langs[0]
	if len(b.langs) == 1 {
		return best, nil
	}
	p, among := s.bytes(), []byte(strings.Join(b.langs, ","))
	at, err := b.put(p)
	if err != nil {
		return "", err
	}
	defer b.free(at, len(p))
	of, err := b.put(among)
	if err != nil {
		return "", err
	}
	defer b.free(of, len(among))
	const room = 256
	out, err := b.put(make([]byte, room))
	if err != nil {
		return "", err
	}
	defer b.free(out, room)
	n, err := b.call("asr_which", b.desks[best], 0, 0, at, uint64(len(s)), of, uint64(len(among)), uint64(math.Float32bits(0)), out, room)
	if err != nil {
		return "", err
	}
	raw, _ := b.mod.Memory().Read(uint32(out), uint32(n)) // #nosec G115 -- within room
	// Seconds of speech, and then how sure it is of each language, the surest first.
	if w := strings.Fields(string(raw)); len(w) >= 3 && slices.Contains(b.langs, w[2]) {
		if sure, err := strconv.ParseFloat(w[1], 64); err == nil && sure >= bloodSure {
			return w[2], nil
		}
	}
	return best, nil
}

// bytes are the samples of s as they lie in memory, 16-bit little-endian.
func (s Sound) bytes() []byte {
	p := make([]byte, 2*len(s))
	for i, x := range s {
		binary.LittleEndian.PutUint16(p[2*i:], uint16(x)) // #nosec G115 -- the same 16 bits
	}
	return p
}
