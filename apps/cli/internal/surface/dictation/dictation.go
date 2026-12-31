// Package dictation turns what somebody says into text on this machine: with Hex when it is installed here, else with
// a small engine of smithy's own (TinyASR in WebAssembly, ADR 0029), whose model is downloaded once, when the person
// says so. The sound is sent nowhere and not kept.
package dictation

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
)

const (
	// Rate is the samples a second of the sound every engine takes: one channel, 16 bits.
	Rate = 16000
	// MaxTime is the longest one can talk at once.
	MaxTime = 3 * time.Minute
	// MaxBytes is that much sound.
	MaxBytes = int(MaxTime/time.Second) * Rate * 2

	// maxWork is how long writing it down may take: Hex may first have to load a large model.
	maxWork = 2 * time.Minute
)

// Auto is the language of somebody who chose none: the engine hears which it is.
const Auto = "auto"

// Languages are the ones smithy's own engine knows, by code; Hex may know more.
var Languages = []string{"en", "es", "it", "pt"}

// names are Languages as you.language says them.
var names = map[string]string{"English": "en", "Spanish": "es", "Italian": "it", "Portuguese": "pt"}

// ErrNoEngine: nothing here can write this down until smithy's own engine is downloaded.
var ErrNoEngine = errors.New("the speech engine is not downloaded")

// errCannot is an engine that is here and has no model for the language.
var errCannot = errors.New("no model for this language")

// Sound is what was said: samples of one channel at Rate.
type Sound []int16

// Parse reads sound as clients send it: 16-bit little-endian samples with nothing around them.
func Parse(b []byte) (Sound, error) {
	switch {
	case len(b) == 0 || len(b)%2 != 0:
		return nil, errors.New("the sound must be 16-bit samples of one channel, 16000 a second")
	case len(b) > MaxBytes:
		return nil, fmt.Errorf("that is over %d minutes; say it in parts", int(MaxTime.Minutes()))
	}
	s := make(Sound, len(b)/2)
	for i := range s {
		s[i] = int16(uint16(b[2*i]) | uint16(b[2*i+1])<<8) // #nosec G115 -- the same 16 bits, read as signed
	}
	return s, nil
}

// engine writes sound down in lang. When that is Auto, likely are the languages to choose from, the likeliest first
// (empty: any it knows). No text and no error is sound without words.
type engine interface {
	hear(ctx context.Context, s Sound, lang string, likely []string) (string, error)
}

// Desk is the dictation of one daemon.
type Desk struct {
	hex func() engine // nil when Hex is not here
	own *own
	one chan struct{} // this machine writes down one thing at a time
}

// New is a desk that keeps the engine it downloads with the other tools smithy downloads for itself.
func New() *Desk {
	return desk(findHex, &own{dir: filepath.Join(layout.Home(), "bin", "speech"), client: http.DefaultClient, files: modelFiles})
}

func desk(hex func() engine, o *own) *Desk {
	return &Desk{hex: hex, own: o, one: make(chan struct{}, 1)}
}

// Status is what the desk has to work with.
type Status struct {
	Hex   bool // Hex is on this machine
	Ready bool // smithy's own engine is downloaded
	// Busy says a download goes on; Got is how much of Size is here, Err why the last one failed.
	Busy      bool
	Got, Size int64
	Err       string
}

// Status says what is here now.
func (d *Desk) Status() Status {
	s := d.own.status()
	s.Hex = d.hex() != nil
	return s
}

// Fetch downloads smithy's own engine in the background; Status follows it.
func (d *Desk) Fetch() { d.own.start() }

// Warm gets smithy's own engine ready in the background, when it is the one that will be asked. Clients call it as the
// person begins to talk.
func (d *Desk) Warm() {
	if d.own.ready() && d.hex() == nil {
		go d.own.warm()
	}
}

// Remove deletes smithy's own engine.
func (d *Desk) Remove() error { return d.own.remove() }

// Hear writes s down. lang is one of Languages or Auto. speaks is the language the person is answered in, as
// you.language has it ("" for none): it helps to tell languages that sound alike.
func (d *Desk) Hear(ctx context.Context, s Sound, lang, speaks string) (string, error) {
	if lang != Auto && !slices.Contains(Languages, lang) {
		return "", fmt.Errorf("the language must be %s or one of %v", Auto, Languages)
	}
	ctx, cancel := context.WithTimeout(ctx, maxWork)
	defer cancel()
	select {
	case d.one <- struct{}{}:
		defer func() { <-d.one }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	var likely []string
	if c := names[speaks]; c != "" {
		likely = append(likely, c)
		if c != "en" {
			likely = append(likely, "en")
		}
	}
	if hex := d.hex(); hex != nil {
		text, err := hex.hear(ctx, s, lang, likely)
		switch {
		case err == nil || ctx.Err() != nil:
			return text, err
		case d.own.ready(): // it can still be written down
		case errors.Is(err, errCannot):
			return "", ErrNoEngine
		default:
			return "", err
		}
	}
	return d.own.hear(ctx, s, lang, likely)
}
