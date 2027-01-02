package dictation

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strings"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// Whistle (Cactus Compute, Apache-2.0) is its maker's own WebAssembly build and its model, both from one revision each on
// Hugging Face. A new build needs its letters looked up again (see the constants) and new sums.
var whistleFiles = []file{
	{name: "cactus.wasm", url: "https://huggingface.co/Cactus-Compute/cactus/resolve/d5ad8824d2f5305114f9b2eceb1e7c682b4edfc1/releases/4.0.0/wasm/cactus.wasm", size: 1241703, sum: "4198b30795ded7739fe6c9e80bf26d5a844767c081574d40c8dc0487cde8b4b6"},
	{name: "whistle.cact", url: "https://huggingface.co/Cactus-Compute/whistle/resolve/88cb00eeb8928ddbcd410b491584f938ba030b07/whistle.cact", size: 16919407, sum: "b6e02f048568ac5d01a2042556c658061e699acbc0aa2a1439f52f3d461dffeb"},
}

// What the module exports, under the letters its compiler gave them (cactus.js beside it says which is which).
const (
	wStart  = "r"
	wError  = "s" // cactus_last_error
	wHear   = "x" // cactus_transcribe
	wLoad   = "z" // cactus_load
	wFree   = "E"
	wMalloc = "F"
)

const (
	// whistlePart is the most sound it gets at once: a call cannot be stopped halfway.
	whistlePart = 25 * Rate
	// whistleOut is the room for its answer to one part, in bytes.
	whistleOut = 64 << 10
)

// whistle is the module with its model loaded. Its calls run on the caller's goroutine, one at a time.
type whistle struct {
	run wazero.Runtime
	mod api.Module
}

// newWhistle loads the module and the model, in the order of whistleFiles.
func newWhistle(files []string) (_ running, err error) {
	ctx := ownMemory(context.Background())
	code, err := os.ReadFile(files[0])
	if err != nil {
		return nil, err
	}
	w := &whistle{run: wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithMemoryLimitPages(maxMemory))}
	defer func() {
		if err != nil {
			w.close()
		}
	}()
	c, err := w.run.CompileModule(ctx, code)
	if err != nil {
		return nil, err
	}
	if err := grant(ctx, w.run, c); err != nil {
		return nil, err
	}
	if w.mod, err = w.run.InstantiateModule(ctx, c, wazero.NewModuleConfig().WithStartFunctions()); err != nil {
		return nil, err
	}
	if _, err := w.call(wStart); err != nil {
		return nil, err
	}
	return w, w.load(files[1])
}

// grant gives the module what it imports: more memory, up to maxMemory, an empty environment, and a clock that stands
// still, for it times itself. It also asks for files and a way to write; it needs none of them here, and touching one
// ends it.
func grant(ctx context.Context, run wazero.Runtime, c wazero.CompiledModule) error {
	b := run.NewHostModuleBuilder("a")
	for _, f := range c.ImportedFunctions() {
		from, name, _ := f.Import()
		if from != "a" {
			return errors.New("the speech engine asks for " + from)
		}
		do := func(_ context.Context, m api.Module, st []uint64) {
			switch mem := m.Memory(); name {
			case "m": // emscripten_resize_heap(bytes) says whether it could
				want, have := uint64(uint32(st[0])), uint64(mem.Size())               // #nosec G115 -- a 32-bit argument
				_, ok := mem.Grow(uint32((max(want, have) - have + 1<<16 - 1) >> 16)) // #nosec G115 -- pages of a 32-bit memory
				st[0] = 0
				if ok {
					st[0] = 1
				}
			case "k": // environ_sizes_get(count, bytes)
				mem.WriteUint32Le(uint32(st[0]), 0) // #nosec G115 -- addresses in 32-bit memory
				mem.WriteUint32Le(uint32(st[1]), 0) // #nosec G115
				st[0] = 0
			case "j": // environ_get
				st[0] = 0
			case "l": // clock_time_get(which, precision, where)
				mem.WriteUint64Le(uint32(st[2]), 0) // #nosec G115
				st[0] = 0
			case "a", "e": // a C++ exception nobody catches, and abort
				panic(errors.New("the speech engine gave up"))
			default:
				panic(errors.New("the speech engine asked for something it may not have"))
			}
		}
		b.NewFunctionBuilder().WithGoModuleFunction(api.GoModuleFunc(do), f.ParamTypes(), f.ResultTypes()).Export(name)
	}
	_, err := b.Instantiate(ctx)
	return err
}

func (w *whistle) close() { _ = w.run.Close(context.Background()) }

func (w *whistle) call(name string, args ...uint64) (uint64, error) {
	return callModule(w.mod, name, args...)
}

// callModule calls a function of a module, and gives a trap in it as an error.
func callModule(mod api.Module, name string, args ...uint64) (uint64, error) {
	r, err := mod.ExportedFunction(name).Call(context.Background(), args...)
	if err != nil {
		why, _, _ := strings.Cut(err.Error(), "\n") // then comes where in the module
		return 0, errors.New(strings.TrimSuffix(why, " (recovered by wazero)"))
	}
	if len(r) == 0 {
		return 0, nil
	}
	return r[0], nil
}

// room is where the module has n bytes free, as a view that is good until its memory grows.
func (w *whistle) room(n int) (at uint64, b []byte, err error) {
	at, err = w.call(wMalloc, uint64(n)) // #nosec G115 -- a length
	if err != nil {
		return 0, nil, err
	}
	b, ok := w.mod.Memory().Read(uint32(at), uint32(n)) // #nosec G115 -- an address and a length in 32-bit memory
	if at == 0 || !ok {
		return 0, nil, errors.New("the speech engine has no memory left")
	}
	return at, b, nil
}

func (w *whistle) load(model string) error {
	f, err := os.Open(model) // #nosec G304 -- one of smithy's own
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	at, b, err := w.room(int(fi.Size()))
	if err != nil {
		return err
	}
	if _, err := io.ReadFull(f, b); err != nil {
		return err
	}
	r, err := w.call(wLoad, at, uint64(len(b)))
	if err == nil && int32(r) < 0 { // #nosec G115 -- a C int
		err = w.refused()
	}
	if err == nil {
		_, err = w.call(wFree, at) // it has taken what it needs
	}
	return err
}

// refused is why the module said no, in its words.
func (w *whistle) refused() error {
	at, err := w.call(wError)
	if err != nil {
		return err
	}
	b, _ := w.mod.Memory().Read(uint32(at), 512) // #nosec G115 -- an address in 32-bit memory
	why, _, _ := strings.Cut(string(b), "\x00")
	return fmt.Errorf("the speech engine: %s", why)
}

func (w *whistle) hear(ctx context.Context, s Sound, lang string, _ []string) (string, error) {
	var said []string
	for _, part := range s.parts(whistlePart) {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		t, err := w.part(part, lang)
		if err != nil {
			return "", err
		}
		if t != "" {
			said = append(said, t)
		}
	}
	return strings.Join(said, " "), nil
}

func (w *whistle) part(s Sound, lang string) (string, error) {
	n := 4 * len(s)
	// The sound, the language as a C string, no words to expect, and the answer.
	at, _, err := w.room(n + 4 + whistleOut)
	if err != nil {
		return "", err
	}
	b, _ := w.mod.Memory().Read(uint32(at), uint32(n+4)) // #nosec G115 -- room made sure of it
	for i, x := range s {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(float32(x)/(1<<15)))
	}
	clear(b[n:])
	code, none, out := uint64(0), at+uint64(n+3), at+uint64(n+4) // #nosec G115 -- lengths
	if lang != Auto {
		copy(b[n:n+3], lang)
		code = at + uint64(n) // #nosec G115 -- a length
	}
	r, err := w.call(wHear, at, uint64(len(s)), code, none, 0, out, whistleOut)
	if err != nil {
		return "", err
	}
	if int32(r) < 0 { // #nosec G115 -- a C int
		return "", w.refused()
	}
	b, _ = w.mod.Memory().Read(uint32(out), whistleOut) // #nosec G115 -- room made sure of it
	if i := slices.Index(b, 0); i >= 0 {
		b = b[:i]
	}
	var a struct{ Text string }
	if err := json.Unmarshal(b, &a); err != nil {
		return "", fmt.Errorf("the speech engine: %w", err)
	}
	_, err = w.call(wFree, at)
	return strings.TrimSpace(a.Text), err
}

// parts cuts s in pieces of at most most samples, each where it is quietest in the last third: between words.
func (s Sound) parts(most int) (out []Sound) {
	const window = Rate / 10
	for len(s) > most {
		cut, least := most, math.MaxInt
		for at := most * 2 / 3; at+window <= most; at += window / 2 {
			loud := 0
			for _, x := range s[at : at+window] {
				loud += max(int(x), -int(x))
			}
			if loud < least {
				cut, least = at+window/2, loud
			}
		}
		out, s = append(out, s[:cut]), s[cut:]
	}
	return append(out, s)
}
