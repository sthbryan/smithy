package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"

	authstore "github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/dictation"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// Scribe writes down what somebody says (package dictation).
type Scribe interface {
	Status() dictation.Status
	Fetch(engine string) error
	Warm(engine string)
	Remove(engine string) error
	Hear(ctx context.Context, s dictation.Sound, a dictation.Ask) (dictation.Heard, error)
}

func (sv *Server) scribe() Scribe {
	sv.scribeOnce.Do(func() {
		if sv.Scribe == nil {
			sv.Scribe = dictation.New(func() []string {
				_, a := dictationSettings()
				return dictation.BloodTalks(a.Lang, a.Speaks)
			})
		}
	})
	return sv.Scribe
}

// speechKey is the service whose stored key goes to the speech server of dictation.server.
const speechKey = "dictation"

// dictationSettings are read from the user's own file: a repo has no say in what listens.
func dictationSettings() (on bool, a dictation.Ask) {
	v, _ := config.UserGet("dictation.enabled", "true")
	a.Engine, _ = config.UserGet("dictation.engine", dictation.Auto)
	a.Lang, _ = config.UserGet("dictation.language", dictation.Auto)
	a.Speaks, _ = config.UserGet("you.language", "")
	a.Remote.URL, _ = config.UserGet("dictation.server", "")
	a.Remote.Model, _ = config.UserGet("dictation.server_model", "")
	a.Remote.Key = authstore.Stored(speechKey)
	a.Line, _ = config.UserGet("dictation.command", "")
	return v == "true", a
}

func (sv *Server) dictationNow(r *http.Request) api.Dictation {
	on, a := dictationSettings()
	s := sv.scribe().Status()
	ro := r.Header.Get("X-Smithy-Scope") == ScopeRO
	w, b := s.Whistle, s.Blood
	server := api.DictationServer{URL: text.Clean(a.Remote.URL), Model: text.Clean(a.Remote.Model), Key: a.Remote.Key != "", Goes: text.Clean(a.Remote.Goes())}
	return api.Dictation{On: on && !ro, Language: a.Lang, Languages: dictation.Languages, Choices: dictation.LanguagesOf(a.Engine),
		Speaks: dictation.Code(a.Speaks), Engine: a.Engine, Next: s.Next(a.Engine), HexVersion: text.Clean(s.HexVersion), HexWhy: text.Clean(s.HexWhy),
		Hex: s.Hex, Ready: s.Ready, Busy: s.Busy, Got: s.Got, Size: s.Size, Error: text.Clean(s.Err), Seconds: int(dictation.MaxTime.Seconds()), Cue: cueVolume(),
		Whistle:  api.DictationPack{Languages: dictation.WhistleLanguages, Ready: w.Ready, Busy: w.Busy, Got: w.Got, Size: w.Size, Error: text.Clean(w.Err)},
		BloodASR: api.DictationPack{Languages: dictation.BloodLanguages, Wants: dictation.BloodTalks(a.Lang, a.Speaks), Ready: b.Ready, Busy: b.Busy, Got: b.Got, Size: b.Size, Error: text.Clean(b.Err)},
		Server:   server, Command: api.DictationCommand{Line: text.Clean(a.Line), Why: text.Clean(dictation.Lacks(a.Line))},
		Editable: r.Header.Get("X-Smithy-Who") == "local"}
}

// cueVolume is how loud the microphone's own sounds are, 0 when they are off. The desktop app plays them without a page.
func cueVolume() int {
	for _, k := range []string{"ui.sounds", "ui.sounds_mic"} {
		if v, _ := config.UserGet(k, "true"); v == "false" {
			return 0
		}
	}
	v, _ := config.UserGet("ui.sounds_volume", "50")
	n, err := strconv.Atoi(v)
	if err != nil {
		return 50
	}
	return min(max(n, 0), 100)
}

// getDictation is GET /v1/dictation.
func (sv *Server) getDictation(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, sv.dictationNow(r))
}

// putDictation is PUT /v1/dictation {on, language, engine, server, model, key, command}: the settings, of the machine that
// listens. Where the sound and a key go and what program runs, only that machine's own token changes.
func (sv *Server) putDictation(w http.ResponseWriter, r *http.Request) {
	if !configGuard(w, r) {
		return
	}
	var c api.DictationChange
	if !readBody(w, r, &c, `{"on":bool,"language":…,"engine":…,"server":…,"model":…,"key":…,"command":…}`) {
		return
	}
	if (c.Server != nil || c.Model != nil || c.Key != nil || c.Command != nil) && !localOnly(w, r) {
		return
	}
	bad := func(err error) { writeJSON(w, 400, map[string]string{"error": text.Clean(err.Error())}) }
	set := map[string]string{}
	if c.On != nil {
		set["dictation.enabled"] = strconv.FormatBool(*c.On)
	}
	if c.Language != nil {
		set["dictation.language"] = *c.Language
	}
	if c.Engine != nil {
		set["dictation.engine"] = *c.Engine
		// A language the new engine does not know would only make it fail.
		if _, a := dictationSettings(); c.Language == nil && !slices.Contains(dictation.LanguagesOf(*c.Engine), a.Lang) {
			set["dictation.language"] = dictation.Auto
		}
	}
	for k, v := range map[string]*string{"dictation.server": c.Server, "dictation.server_model": c.Model, "dictation.command": c.Command} {
		if v != nil {
			set[k] = *v
		}
	}
	_, was := dictationSettings()
	for k, v := range set {
		if _, _, _, err := config.Apply(false, k, v); err != nil {
			bad(err)
			return
		}
	}
	// A key was given for one server: another one does not get it.
	if _, now := dictationSettings(); c.Key == nil && was.Remote.Key != "" && was.Remote.URL != "" && was.Remote.Host() != now.Remote.Host() {
		c.Key = new(string)
	}
	if c.Key != nil {
		var err error
		if *c.Key == "" {
			_, err = authstore.Remove(speechKey)
		} else {
			err = authstore.Set(speechKey, *c.Key)
		}
		if err != nil {
			bad(err)
			return
		}
	}
	writeJSON(w, 200, sv.dictationNow(r))
}

// dictate is POST /v1/dictation {sound: base64, engine}: what was said, as text. Nothing of it is kept or logged.
func (sv *Server) dictate(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	on, a := dictationSettings()
	if !on {
		writeJSON(w, 403, api.Written{Error: "dictation is off (dictation.enabled)"})
		return
	}
	var said api.Said
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, int64(dictation.MaxBytes)/3*4+4<<10)).Decode(&said); err != nil {
		writeJSON(w, 400, api.Written{Error: `body must be {"sound":base64}, at most ` + strconv.Itoa(int(dictation.MaxTime.Minutes())) + " minutes of it"})
		return
	}
	sound, err := dictation.Parse(said.Sound)
	if err != nil {
		writeJSON(w, 400, api.Written{Error: err.Error()})
		return
	}
	if said.Engine != "" {
		if !slices.Contains(dictation.Engines, said.Engine) {
			writeJSON(w, 400, api.Written{Error: "no such speech engine"})
			return
		}
		// Only the settings send a sound out of this machine, or to a program: no single request does.
		if (said.Engine == dictation.Server || said.Engine == dictation.Command) && said.Engine != a.Engine {
			writeJSON(w, 403, api.Written{Error: "choose that engine in Settings > Voice first"})
			return
		}
		a.Engine = said.Engine
	}
	out, err := sv.scribe().Hear(r.Context(), sound, a)
	switch {
	case errors.Is(err, dictation.ErrNoEngine):
		writeJSON(w, 409, api.Written{Error: err.Error(), NoEngine: true})
	case errors.Is(err, context.DeadlineExceeded):
		writeJSON(w, 504, api.Written{Error: "Writing it down took too long."})
	case err != nil:
		writeJSON(w, 500, api.Written{Error: text.Clean(err.Error())})
	default:
		writeJSON(w, 200, api.Written{Text: text.Clean(out.Text), Engine: text.Clean(out.Engine), Note: text.Clean(out.Note)})
	}
}

// warmEngine is POST /v1/dictation/warm: somebody begins to talk. It answers at once, with what there is to write it down.
func (sv *Server) warmEngine(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	d := sv.dictationNow(r)
	if d.On {
		sv.scribe().Warm(d.Engine)
	}
	writeJSON(w, 200, d)
}

// speechModels is GET /v1/dictation/models: what the speech server of the settings says it has.
func (sv *Server) speechModels(w http.ResponseWriter, r *http.Request) {
	_, a := dictationSettings()
	if a.Remote.URL == "" || r.Header.Get("X-Smithy-Scope") == ScopeRO {
		writeJSON(w, 200, api.DictationModels{Models: []string{}})
		return
	}
	l, err := a.Remote.Models(r.Context())
	if err != nil {
		writeJSON(w, 200, api.DictationModels{Models: []string{}, Error: text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, api.DictationModels{Models: l})
}

// ownEngine is ?engine= of a download or its removal; without it, TinyASR.
func ownEngine(r *http.Request) string {
	return cmpOr(r.URL.Query().Get("engine"), dictation.TinyASR)
}

// fetchEngine is POST /v1/dictation/engine?engine=: download TinyASR, Whistle or BloodASR; GET /v1/dictation follows it.
func (sv *Server) fetchEngine(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	if err := sv.scribe().Fetch(ownEngine(r)); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 202, sv.dictationNow(r))
}

// removeEngine is DELETE /v1/dictation/engine?engine=.
func (sv *Server) removeEngine(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	if err := sv.scribe().Remove(ownEngine(r)); err != nil {
		writeJSON(w, 409, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, sv.dictationNow(r))
}
