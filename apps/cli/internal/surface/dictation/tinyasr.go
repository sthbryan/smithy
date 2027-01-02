package dictation

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	enc "encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// tinyasr.wasm.gz is TinyASR's library (github.com/dkaraush/tinyasr, Apache-2.0), built from source by
// tools/scripts/tinyasr-wasm.sh. The module imports nothing: it can compute, and reach no file, network or clock.
//
//go:embed tinyasr.wasm.gz
var module []byte

// file is one download: name in the engine's folder, where it comes from, its bytes and its sha256.
type file struct {
	name, url string
	size      int64
	sum       string
	skip      int64 // where it begins in what url gives
}

// models is the revision of the models on Hugging Face (Apache-2.0; the voice detector is Silero's, MIT). A new one
// needs new sums, and may need the module of the same day.
const models = "https://huggingface.co/TelegramMessenger/TinyASR/resolve/0b8ad96c026b90e3d47e20fa2b3d7b0c87a68239/models/"

var modelFiles = []file{
	{name: "speech.tzf.gz", url: models + "en-es-it-pt.tzf.gz", size: 32201841, sum: "7f2dcfcf16abd076769291aff538afa48ae08697c1ec69b90c7b9896f28b2e20"},
	{name: "voice.onnx.gz", url: models + "silero_vad.onnx.gz", size: 1936861, sum: "4f4fd094f7d05a852d037c5c190c91fd2c0b87047f4f788da63ad7322e7fbc13"},
	{name: "language.bin.gz", url: models + "tinylid.bin.gz", size: 3877996, sum: "40237963d6012b31ac8a62a3efe887f0a1a1a07ed6dd99bf0b3e48b739029876"},
}

const (
	// keepLoaded is how long the engine stays in memory (about 110 MB) after it was used. Loading it takes half a
	// second, which one does not notice: it is done while the person talks (Warm).
	keepLoaded = time.Minute
	// maxMemory is the most the module may take, in WebAssembly pages of 64 KB.
	maxMemory = 512 << 20 >> 16
	// step is how much sound the engine gets at a time; between two it can be stopped.
	step = 5 * Rate
	// quiet is the silence put before and after the sound: without it words at its edges, and a sound of one word, get lost.
	quiet = Rate / 2
)

// own is an engine that smithy downloads and runs itself: its files, and the running module while it is in use.
type own struct {
	dir    string
	client *http.Client
	files  []file
	more   func() []file // what it needs beside files for the languages of now; nil: nothing
	open   func(files []string) (running, error)

	mu   sync.Mutex // the download
	busy bool
	got  int64
	err  string

	use  sync.Mutex // the module
	vm   running
	with []file // what vm was opened with
	rest *time.Timer
}

// need is every file it needs now, in the order open takes them.
func (o *own) need() []file {
	if o.more == nil {
		return o.files
	}
	return slices.Concat(o.files, o.more())
}

// running is such an engine loaded in memory.
type running interface {
	engine
	close()
}

func (o *own) ready() bool { return o.hasAll(o.need()) }

func (o *own) hasAll(files []file) bool {
	for _, f := range files {
		if !o.has(f) {
			return false
		}
	}
	return true
}

func (o *own) has(f file) bool {
	fi, err := os.Stat(filepath.Join(o.dir, f.name))
	return err == nil && fi.Size() == f.size
}

func (o *own) status() Pack {
	o.mu.Lock()
	defer o.mu.Unlock()
	s := Pack{Ready: o.ready(), Busy: o.busy, Got: o.got, Err: o.err}
	if !s.Busy {
		s.Got = 0 // what is here: another language may lack one file of several
	}
	for _, f := range o.need() {
		if s.Size += f.size; !s.Busy && o.has(f) {
			s.Got += f.size
		}
	}
	return s
}

// start downloads what is missing, unless a download goes on already.
func (o *own) start() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.busy {
		return
	}
	o.busy, o.got, o.err = true, 0, ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		err := o.fetch(ctx)
		o.mu.Lock()
		defer o.mu.Unlock()
		if o.busy = false; err != nil {
			o.err = err.Error()
		}
	}()
}

func (o *own) fetch(ctx context.Context) error {
	if err := os.MkdirAll(o.dir, 0o700); err != nil {
		return err
	}
	for _, f := range o.need() {
		if o.has(f) {
			o.count(f.size)
		} else if err := o.fetchFile(ctx, f); err != nil {
			return fmt.Errorf("could not download the speech engine: %w", err)
		}
	}
	return nil
}

func (o *own) count(n int64) { o.mu.Lock(); o.got += n; o.mu.Unlock() }

// fetchFile gives f its name only when all of it is here and is what was pinned.
func (o *own) fetchFile(ctx context.Context, f file) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.url, nil)
	if err != nil {
		return err
	}
	want := http.StatusOK
	if f.skip > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", f.skip, f.skip+f.size-1))
		want = http.StatusPartialContent
	}
	res, err := o.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != want {
		return fmt.Errorf("%s answered %s", req.URL.Host, res.Status)
	}
	tmp, err := os.CreateTemp(o.dir, ".download-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h, counter(o.count)), io.LimitReader(res.Body, f.size+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n != f.size || enc.EncodeToString(h.Sum(nil)) != f.sum {
		return fmt.Errorf("%s is not the file smithy expects", f.name)
	}
	return os.Rename(tmp.Name(), filepath.Join(o.dir, f.name))
}

type counter func(int64)

func (c counter) Write(b []byte) (int, error) { c(int64(len(b))); return len(b), nil }

func (o *own) remove() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.busy {
		return errors.New("the speech engine is still downloading")
	}
	o.unload()
	return os.RemoveAll(o.dir)
}

func (o *own) unload() {
	o.use.Lock()
	defer o.use.Unlock()
	o.drop()
}

func (o *own) drop() {
	if o.vm != nil {
		o.vm.close()
		o.vm = nil
		debug.FreeOSMemory()
	}
}

// warm has the engine in memory by the time there is something to write down.
func (o *own) warm() {
	o.use.Lock()
	defer o.use.Unlock()
	_ = o.wake() // what is wrong is said when it is asked to write
}

// wake loads the engine unless it is loaded, and counts its time in memory from now.
func (o *own) wake() error {
	files := o.need()
	if o.vm != nil && !slices.Equal(o.with, files) { // another language
		o.drop()
	}
	if o.vm == nil {
		vm, err := o.load(files)
		if err != nil {
			return err
		}
		o.vm, o.with = vm, files
	}
	if o.rest != nil {
		o.rest.Stop()
	}
	o.rest = time.AfterFunc(keepLoaded, o.unload)
	return nil
}

func (o *own) hear(ctx context.Context, s Sound, lang string, likely []string) (string, error) {
	o.use.Lock()
	defer o.use.Unlock()
	if err := o.wake(); err != nil {
		return "", err
	}
	text, err := o.vm.hear(ctx, s, lang, likely)
	if err != nil {
		o.drop() // what it was doing is left halfway in its memory
		return "", err
	}
	return text, o.wake() // it is loaded: its time in memory begins again
}

func (o *own) load(need []file) (running, error) {
	if !o.hasAll(need) {
		return nil, ErrNoEngine
	}
	var files []string
	for _, f := range need {
		if err := o.check(f); err != nil {
			return nil, err
		}
		files = append(files, filepath.Join(o.dir, f.name))
	}
	// Compiling the module takes several times what the engine itself needs, and Go would keep it for minutes.
	defer debug.FreeOSMemory()
	return o.open(files)
}

// check says whether f is still what was pinned; else it goes, to be downloaded again.
func (o *own) check(f file) error {
	p := filepath.Join(o.dir, f.name)
	r, err := os.Open(p) // #nosec G304 -- a fixed name in smithy's own folder
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(h, r)
	_ = r.Close()
	if err == nil && enc.EncodeToString(h.Sum(nil)) != f.sum {
		_ = os.Remove(p)
		return ErrNoEngine
	}
	return err
}

func unpack(b []byte) ([]byte, error) {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(z)
}

// vm is the module with its models loaded. Its calls run on the caller's goroutine, one at a time.
type vm struct {
	run      wazero.Runtime
	mod      api.Module
	asr, lid uint64 // the recognizer, and what tells the language
	fail     uint64 // where the module writes why it refused
}

const failLen = 512

// newVM loads the module with its models, files packed with gzip: the recognizer, the voice detector and the language
// detector.
func newVM(models []string) (_ running, err error) {
	ctx := ownMemory(context.Background())
	code, err := unpack(module)
	if err != nil {
		return nil, err
	}
	run := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithMemoryLimitPages(maxMemory))
	v := &vm{run: run}
	defer func() {
		if err != nil {
			v.close()
		}
	}()
	err = v.guard(func() {
		if v.mod, err = run.InstantiateWithConfig(ctx, code, wazero.NewModuleConfig().WithStartFunctions()); err != nil {
			panic(err)
		}
		v.fail = v.put(make([]byte, failLen))
		var at, n [3]uint64
		for i, m := range models {
			at[i], n[i] = v.unpack(m)
		}
		if v.asr = v.call("tinyasr_load", at[0], n[0], at[1], n[1], v.fail, failLen); v.asr == 0 {
			panic(v.refused())
		}
		if v.lid = v.call("tinylid_load", at[2], n[2]); v.lid == 0 {
			panic(errors.New("the language model did not load"))
		}
		v.call("tinylid_set_vad", v.lid, at[1], n[1])
		for i := range at {
			v.call("tinylid_dealloc", at[i], n[i]+1)
		}
	})
	return v, err
}

// unpack puts the unpacked file straight into the module, without a copy of it in Go's memory: where it is and its size.
func (v *vm) unpack(file string) (at, n uint64) {
	r, err := os.Open(file) // #nosec G304 -- one of smithy's own
	if err != nil {
		panic(err)
	}
	defer r.Close()
	var end [4]byte // a gzip file ends with its unpacked size
	if _, err = r.Seek(-4, io.SeekEnd); err == nil {
		if _, err = io.ReadFull(r, end[:]); err == nil {
			_, err = r.Seek(0, io.SeekStart)
		}
	}
	if err != nil {
		panic(err)
	}
	z, err := gzip.NewReader(r)
	if err != nil {
		panic(err)
	}
	n = uint64(binary.LittleEndian.Uint32(end[:]))
	at = v.room(n)
	b, _ := v.mod.Memory().Read(uint32(at), uint32(n)) // #nosec G115 -- room made sure of it
	if _, err = io.ReadFull(z, b); err != nil {
		panic(err)
	}
	return at, n
}

func (v *vm) close() { _ = v.run.Close(context.Background()) }

func (v *vm) hear(ctx context.Context, s Sound, lang string, likely []string) (out string, err error) {
	pcm := make([]byte, 4*(len(s)+2*quiet))
	for i, x := range s {
		binary.LittleEndian.PutUint32(pcm[4*(quiet+i):], math.Float32bits(float32(x)/(1<<15)))
	}
	n := len(s) + 2*quiet
	err = v.guard(func() {
		p := v.put(pcm)
		defer v.free(p, pcm)
		if lang == Auto {
			lang = v.language(p, n, likely)
		}
		code := []byte(lang)
		l := v.put(code)
		defer v.free(l, code)
		f := v.call("tinyasr_file_new", v.asr, l, 0, v.fail, failLen)
		if f == 0 {
			panic(v.refused())
		}
		defer v.call("tinyasr_file_free", f)
		var b strings.Builder
		for at := 0; at < n; at += step {
			if ctx.Err() != nil {
				panic(ctx.Err())
			}
			v.call("tinyasr_file_push", f, p+uint64(4*at), uint64(min(step, n-at))) // #nosec G115 -- both within the sound
			v.words(f, &b)
		}
		v.call("tinyasr_file_finish", f)
		v.words(f, &b)
		out = b.String()
	})
	return out, err
}

// language is which of likely (or of all it knows) is spoken in the n samples at p. Without speech any will do.
func (v *vm) language(p uint64, n int, likely []string) string {
	if len(likely) == 0 {
		likely = Languages
	}
	of, to := []byte(strings.Join(likely, ",")), make([]byte, 32)
	c, l := v.put(of), v.put(to)
	defer v.free(c, of)
	defer v.free(l, to)
	if v.call("tinylid_detect", v.lid, p, uint64(n), c, l, uint64(len(to)), 0) != 1 { // #nosec G115 -- a length
		return likely[0]
	}
	return v.text(l)
}

// words adds what f has written down so far to b.
func (v *vm) words(f uint64, b *strings.Builder) {
	for {
		p := v.call("tinyasr_file_next", f)
		if p == 0 {
			return
		}
		var ws []struct {
			Text string
			Join bool // goes on from the word before without a space
		}
		if err := json.Unmarshal([]byte(v.text(p)), &ws); err != nil {
			panic(err)
		}
		for _, w := range ws {
			if b.Len() > 0 && !w.Join {
				b.WriteByte(' ')
			}
			b.WriteString(w.Text)
		}
	}
}

// guard gives the error that f, or a call it made into the module, ended with.
func (v *vm) guard(f func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(error)
			if !ok {
				panic(r)
			}
			err = e
		}
	}()
	f()
	return nil
}

func (v *vm) refused() error { return errors.New("the speech engine: " + v.text(v.fail)) }

func (v *vm) call(name string, args ...uint64) uint64 {
	r, err := v.mod.ExportedFunction(name).Call(context.Background(), args...)
	if err != nil {
		panic(err)
	}
	if len(r) == 0 {
		return 0
	}
	return r[0]
}

func size(b []byte) uint64 { return uint64(len(b)) }

// room is where the module has n bytes free, with a zero after them, as C strings end.
func (v *vm) room(n uint64) uint64 {
	p := v.call("tinylid_alloc", n+1)
	if p == 0 || !v.mod.Memory().WriteByte(uint32(p+n), 0) { // #nosec G115 -- an address in 32-bit memory
		panic(errors.New("the speech engine has no memory left"))
	}
	return p
}

// put copies b into the module.
func (v *vm) put(b []byte) uint64 {
	p := v.room(size(b))
	v.mod.Memory().Write(uint32(p), b) // #nosec G115 -- room made sure of it
	return p
}

func (v *vm) free(p uint64, b []byte) { v.call("tinylid_dealloc", p, size(b)+1) }

// text is the C string at p.
func (v *vm) text(p uint64) string {
	m := v.mod.Memory()
	b, ok := m.Read(uint32(p), m.Size()-uint32(p)) // #nosec G115 -- an address in 32-bit memory
	if !ok {
		panic(errors.New("the speech engine gave a bad address"))
	}
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}
