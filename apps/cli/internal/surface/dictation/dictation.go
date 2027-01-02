// Package dictation turns what somebody says into text (ADR 0029): with Hex when it is installed on this machine, else
// with a small engine that smithy runs itself (TinyASR in WebAssembly), whose model is downloaded once, when the person
// says so. Or with the one the person chose, which may be a server or a program of their own. The sound is not kept, and
// leaves this machine only for a server the person gave the address of.
package dictation

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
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

// Auto is the language of somebody who chose none: the engine hears which it is. It is also the choice of engine of
// somebody who made none: Hex when it works, else TinyASR.
const Auto = "auto"

// The engines one can choose (dictation.engine). Mac is the Mac's own, which only the Mac app reaches: it never gets
// here. Server and Command are the person's own (Remote, and a command line).
const (
	Hex     = "hex"
	TinyASR = "tinyasr"
	Mac     = "mac"
	Whistle = "whistle"
	Blood   = "bloodasr"
	Server  = "server"
	Command = "command"
)

// Engines are the values of dictation.engine.
var Engines = []string{Auto, Hex, TinyASR, Mac, Whistle, Blood, Server, Command}

// Languages are the ones TinyASR knows, by code; Hex may know more.
var Languages = []string{"en", "es", "it", "pt"}

// WhistleLanguages are the ones Whistle knows.
var WhistleLanguages = []string{"en", "de", "fr", "es", "it", "nl", "pl"}

// LanguagesOf are the ones to choose from with engine. What a server, a program or the Mac knows is theirs to say.
func LanguagesOf(engine string) []string {
	switch engine {
	case Whistle:
		return WhistleLanguages
	case Blood:
		return BloodLanguages
	case Mac, Server, Command:
		return []string{"en", "es", "it", "pt", "de", "fr", "nl", "pl"}
	}
	return Languages
}

// names are the languages of LanguagesOf any engine as you.language says them.
var names = map[string]string{"English": "en", "Spanish": "es", "Italian": "it", "Portuguese": "pt", "German": "de", "French": "fr", "Dutch": "nl", "Polish": "pl"}

// ErrNoEngine: nothing here can write this down until TinyASR is downloaded.
var ErrNoEngine = errors.New("the speech engine is not downloaded")

// errCannot is an engine that is here and has no model for the language.
var errCannot = errors.New("no model for this language")

// Failed is an engine that could not write it down: which, and why in its own words.
type Failed struct{ Engine, Why string }

func (f *Failed) Error() string {
	return f.Engine + " could not write it down: " + strings.TrimRight(f.Why, ".") + "."
}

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

// found is the Hex of this machine. why is what keeps it from being asked, "" when nothing does.
type found struct {
	engine
	version, why string
}

func (f *found) name() string { return strings.TrimSpace("Hex " + f.version) }

// Desk is the dictation of one daemon.
type Desk struct {
	hex     func() *found // nil when Hex is not here
	own     *own          // TinyASR
	whistle *own
	blood   *own
	one     chan struct{} // this machine writes down one thing at a time
}

// New is a desk that keeps the engines it downloads with the other tools smithy downloads for itself. talks are the
// languages BloodASR needs now (BloodTalks).
func New(talks func() []string) *Desk {
	bin := filepath.Join(layout.Home(), "bin")
	d := desk(findHex,
		&own{dir: filepath.Join(bin, "speech"), client: http.DefaultClient, files: modelFiles, open: newVM},
		&own{dir: filepath.Join(bin, "whistle"), client: http.DefaultClient, files: whistleFiles, open: newWhistle})
	d.blood = &own{dir: filepath.Join(bin, "bloodasr"), client: http.DefaultClient, files: bloodBase, open: newBlood, more: func() []file { return bloodLanguages(talks()) }}
	return d
}

func desk(hex func() *found, tiny, whistle *own) *Desk {
	return &Desk{hex: hex, own: tiny, whistle: whistle, blood: &own{files: bloodBase}, one: make(chan struct{}, 1)}
}

// ours is the engine of that name that smithy downloads and runs itself, nil for the others.
func (d *Desk) ours(engine string) *own {
	switch engine {
	case TinyASR:
		return d.own
	case Whistle:
		return d.whistle
	case Blood:
		return d.blood
	}
	return nil
}

// Status is what the desk has to work with.
type Status struct {
	Hex        bool   // Hex is on this machine and can be asked
	HexVersion string // its version, when it has one
	HexWhy     string // Hex is here and cannot be asked: why
	Pack              // TinyASR
	Whistle    Pack
	Blood      Pack
}

// Pack is an engine that smithy downloads.
type Pack struct {
	Ready bool // it is here
	// Busy says a download goes on; Got is how much of Size is here, Err why the last one failed.
	Busy      bool
	Got, Size int64
	Err       string
}

// Next is the engine that will be asked when the person chose engine, "" when none is there yet. Whistle, BloodASR, a server and a
// program say themselves what they lack, for nothing steps in for them.
func (s Status) Next(engine string) string {
	switch {
	case engine == Mac, engine == Whistle, engine == Blood, engine == Server, engine == Command:
		return engine
	case engine != TinyASR && s.Hex:
		return Hex
	case engine != Hex && s.Ready:
		return TinyASR
	}
	return ""
}

// Status says what is here now.
func (d *Desk) Status() Status {
	s := Status{Pack: d.own.status(), Whistle: d.whistle.status(), Blood: d.blood.status()}
	if h := d.hex(); h != nil {
		s.Hex, s.HexVersion, s.HexWhy = h.why == "", h.version, h.why
	}
	return s
}

// errNotOurs is an engine that smithy does not download.
var errNotOurs = errors.New("smithy does not download that engine")

// Fetch downloads TinyASR, Whistle or BloodASR in the background; Status follows it.
func (d *Desk) Fetch(engine string) error {
	o := d.ours(engine)
	if o == nil {
		return errNotOurs
	}
	o.start()
	return nil
}

// Warm gets the engine of smithy's own ready in the background, when it is the one that will be asked. Clients call it as the
// person begins to talk.
func (d *Desk) Warm(engine string) {
	if o := d.ours(d.Status().Next(engine)); o != nil {
		go o.warm()
	}
}

// Remove deletes TinyASR, Whistle or BloodASR.
func (d *Desk) Remove(engine string) error {
	o := d.ours(engine)
	if o == nil {
		return errNotOurs
	}
	return o.remove()
}

// Ask is how to write a sound down. Engine is one of Engines, Lang one of LanguagesOf it or Auto. Speaks is the language
// the person is answered in, as you.language has it ("" for none): it helps to tell languages that sound alike. Remote
// is for Server, Line for Command.
type Ask struct {
	Engine, Lang, Speaks string
	Remote               Remote
	Line                 string
}

// Heard is the words, and who wrote them down. Note says that another engine should have and could not.
type Heard struct{ Text, Engine, Note string }

// ownName is what people know the engine by that steps in for Hex.
const ownName = "TinyASR"

// title is what people know engine by.
func title(engine string) string {
	switch engine {
	case Auto:
		return "The automatic choice"
	case Hex:
		return "Hex"
	case Whistle:
		return "Whistle"
	case Blood:
		return "BloodASR"
	}
	return ownName
}

// Hear writes s down. An engine the person chose is the only one asked; without a choice TinyASR steps in for a Hex that
// fails.
func (d *Desk) Hear(ctx context.Context, s Sound, a Ask) (Heard, error) {
	if a.Lang != Auto && !slices.Contains(LanguagesOf(a.Engine), a.Lang) {
		if name := spoken(a.Lang, nil); a.Lang == code(name) { // another engine knows it
			return Heard{}, &Failed{title(a.Engine), "it does not know " + name + ". Choose another language or engine in Settings > Voice"}
		}
		return Heard{}, fmt.Errorf("the language must be %s or one of %v", Auto, LanguagesOf(a.Engine))
	}
	ctx, cancel := context.WithTimeout(ctx, maxWork)
	defer cancel()
	select {
	case d.one <- struct{}{}:
		defer func() { <-d.one }()
	case <-ctx.Done():
		return Heard{}, ctx.Err()
	}
	var likely []string
	if c := Code(a.Speaks); c != "" {
		likely = append(likely, c)
		if c != "en" {
			likely = append(likely, "en")
		}
	}
	switch a.Engine {
	case Mac:
		return Heard{}, &Failed{"The Mac's own recognizer", "it works only in Smithy's Mac app. Here, choose another one in Settings > Voice"}
	case TinyASR:
		return d.tiny(ctx, s, a.Lang, likely, "")
	case Whistle, Blood:
		o := d.ours(a.Engine)
		if !o.ready() {
			return Heard{}, &Failed{title(a.Engine), "it is not downloaded yet. Settings > Voice has it"}
		}
		return asked(ctx, o, title(a.Engine), s, a.Lang)
	case Server:
		if a.Remote.URL == "" {
			return Heard{}, &Failed{"The speech server", "it has no address yet. Give it one in Settings > Voice"}
		}
		return asked(ctx, a.Remote, a.Remote.Host(), s, a.Lang)
	case Command:
		if why := Lacks(a.Line); why != "" {
			return Heard{}, &Failed{"Your program", why}
		}
		return asked(ctx, line(a.Line), line(a.Line).name(), s, a.Lang)
	}
	h := d.hex()
	switch {
	case h == nil && a.Engine == Hex:
		return Heard{}, &Failed{"Hex", "it is not on the computer where Smithy runs"}
	case h == nil, h.why != "" && a.Engine != Hex:
		return d.tiny(ctx, s, a.Lang, likely, "")
	case h.why != "":
		return Heard{}, &Failed{h.name(), h.why}
	}
	alone := a.Engine == Hex || !d.own.ready()
	hctx := ctx
	if !alone { // a Hex that hangs leaves time for the other
		var stop context.CancelFunc
		hctx, stop = context.WithTimeout(ctx, maxWork/2)
		defer stop()
	}
	text, err := h.hear(hctx, s, a.Lang, likely)
	switch {
	case err == nil:
		return Heard{Text: text, Engine: h.name()}, nil
	case ctx.Err() != nil:
		return Heard{}, ctx.Err()
	case errors.Is(err, errCannot):
		err = errors.New("it has no model for " + spoken(a.Lang, likely) + ". You can download Parakeet v3 in Hex's settings")
	case errors.Is(err, context.DeadlineExceeded):
		err = errors.New("it took too long")
	}
	failed := &Failed{h.name(), err.Error()}
	if alone {
		return Heard{}, failed
	}
	return d.tiny(ctx, s, a.Lang, likely, failed.Error()+" "+ownName+" did.")
}

// asked is the answer of the one engine that is asked, called name.
func asked(ctx context.Context, e engine, name string, s Sound, lang string) (Heard, error) {
	text, err := e.hear(ctx, s, lang, nil)
	switch {
	case ctx.Err() != nil:
		return Heard{}, ctx.Err()
	case err != nil:
		return Heard{}, &Failed{name, err.Error()}
	}
	return Heard{Text: text, Engine: name}, nil
}

func (d *Desk) tiny(ctx context.Context, s Sound, lang string, likely []string, note string) (Heard, error) {
	text, err := d.own.hear(ctx, s, lang, likely)
	if err != nil && !errors.Is(err, ErrNoEngine) && ctx.Err() == nil {
		err = &Failed{ownName, err.Error()}
	}
	if err != nil {
		return Heard{}, err
	}
	return Heard{Text: text, Engine: ownName, Note: note}, nil
}

// Code is the code of a language as you.language has it, "" for one that is not in Languages.
func Code(speaks string) string {
	if c := code(speaks); slices.Contains(Languages, c) {
		return c
	}
	return ""
}

func code(name string) string { return names[name] }

// spoken is the language somebody talks in, as people say it.
func spoken(lang string, likely []string) string {
	if lang == Auto && len(likely) > 0 {
		lang = likely[0]
	}
	for name, code := range names {
		if code == lang {
			return name
		}
	}
	return "more languages than English"
}
