// Package speech reads text aloud in English (ADR 0029) with Kanti Tiny, a voice that is part of smithy: a WebAssembly
// module of 360 KB that only computes. Other languages are for the voices of the person's own device.
package speech

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"errors"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// module is made by tools/scripts/kanti-wasm.mjs.
//
//go:embed kanti.wasm.gz
var module []byte

const (
	// Rate is the samples a second of the sound: one channel, 16 bits.
	Rate = 24000
	// MaxText is the most it reads at once, in bytes: a few sentences, over half a minute of sound.
	MaxText = 600

	keepLoaded = time.Minute
	maxMemory  = 32 << 20 >> 16 // in pages of 64 KB; it takes 2.4 MB
	seed       = 0x5eed1234     // its makers' own: the same text sounds the same each time
)

// ErrNothing is a text with nothing to say in English.
var ErrNothing = errors.New("there is nothing to read in English")

// Voice is the voice of one daemon. It says one thing at a time, and leaves memory a minute after the last.
type Voice struct {
	mu   sync.Mutex
	run  wazero.Runtime
	mod  api.Module
	heap uint64 // where the module leaves memory to its caller
	out  []byte
	rest *time.Timer
}

// Say is text as sound, 16-bit little-endian samples at Rate. Parts it cannot say are left out.
func (v *Voice) Say(ctx context.Context, text string) ([]byte, error) {
	if len(text) > MaxText {
		return nil, errors.New("that is too long to read at once")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.wake(); err != nil {
		v.drop()
		return nil, err
	}
	v.out = nil
	defer func() { v.out = nil }()
	if err := v.say(ctx, strings.Join(strings.Fields(strings.ReplaceAll(text, "\x00", " ")), " ")); err != nil {
		v.drop() // what it was doing is left halfway in its memory
		return nil, err
	}
	if len(v.out) == 0 {
		return nil, ErrNothing
	}
	return v.out, nil
}

// say adds the sound of text to v.out. A text the module refuses, which is one too long once numbers are words or one
// without anything it can say, is tried in halves.
func (v *Voice) say(ctx context.Context, text string) error {
	if text == "" {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	mem := v.mod.Memory()
	if need := v.heap + uint64(len(text)) + 1; need > uint64(mem.Size()) {
		if _, ok := mem.Grow(1); !ok {
			return errors.New("the voice has no memory left")
		}
	}
	mem.Write(uint32(v.heap), append([]byte(text), 0)) // #nosec G115 -- an address in 32-bit memory
	was := len(v.out)
	r, err := v.mod.ExportedFunction("render").Call(ctx, v.heap, seed)
	if err != nil {
		why, _, _ := strings.Cut(err.Error(), "\n")
		return errors.New("the voice gave up: " + why)
	}
	if uint32(r[0]) == 0 { // #nosec G115 -- a C int
		return nil
	}
	v.out = v.out[:was]
	at := strings.LastIndexByte(text[:len(text)/2+1], ' ')
	if at < 0 {
		at = strings.IndexByte(text, ' ')
	}
	if at < 0 {
		return nil
	}
	if err := v.say(ctx, text[:at]); err != nil {
		return err
	}
	return v.say(ctx, text[at+1:])
}

// wake loads the module unless it is loaded, and counts its time in memory from now.
func (v *Voice) wake() error {
	if v.mod == nil {
		if err := v.load(); err != nil {
			return err
		}
	}
	if v.rest != nil {
		v.rest.Stop()
	}
	v.rest = time.AfterFunc(keepLoaded, v.Close)
	return nil
}

func (v *Voice) load() error {
	z, err := gzip.NewReader(bytes.NewReader(module))
	if err != nil {
		return err
	}
	code, err := io.ReadAll(z)
	if err != nil {
		return err
	}
	ctx := context.Background()
	v.run = wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithMemoryLimitPages(maxMemory))
	// The one thing it can do outside its memory: hand over n samples of sound that begin at p.
	_, err = v.run.NewHostModuleBuilder("env").NewFunctionBuilder().WithFunc(func(_ context.Context, m api.Module, p, n, _ uint32) {
		b, ok := m.Memory().Read(p, 2*n)
		if !ok {
			panic(errors.New("sound from outside its memory"))
		}
		v.out = append(v.out, b...)
	}).Export("pcm").Instantiate(ctx)
	if err != nil {
		return err
	}
	if v.mod, err = v.run.InstantiateWithConfig(ctx, code, wazero.NewModuleConfig().WithStartFunctions()); err != nil {
		return err
	}
	v.heap = v.mod.ExportedGlobal("__heap_base").Get()
	_, err = v.mod.ExportedFunction("voice_init").Call(ctx)
	return err
}

// Close takes the voice out of memory; the next Say loads it again.
func (v *Voice) Close() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.drop()
}

func (v *Voice) drop() {
	if v.run != nil {
		_ = v.run.Close(context.Background())
		v.run, v.mod = nil, nil
	}
}
