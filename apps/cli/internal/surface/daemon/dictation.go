package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/dictation"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// Scribe writes down what somebody says, on this machine (package dictation).
type Scribe interface {
	Status() dictation.Status
	Fetch()
	Warm(engine string)
	Remove() error
	Hear(ctx context.Context, s dictation.Sound, a dictation.Ask) (dictation.Heard, error)
}

func (sv *Server) scribe() Scribe {
	sv.scribeOnce.Do(func() {
		if sv.Scribe == nil {
			sv.Scribe = dictation.New()
		}
	})
	return sv.Scribe
}

// dictationSettings are read from the user's own file: a repo has no say in what listens.
func dictationSettings() (on bool, a dictation.Ask) {
	v, _ := config.UserGet("dictation.enabled", "true")
	a.Engine, _ = config.UserGet("dictation.engine", dictation.Auto)
	a.Lang, _ = config.UserGet("dictation.language", dictation.Auto)
	a.Speaks, _ = config.UserGet("you.language", "")
	return v == "true", a
}

func (sv *Server) dictationNow(r *http.Request) api.Dictation {
	on, a := dictationSettings()
	s := sv.scribe().Status()
	return api.Dictation{On: on && r.Header.Get("X-Smithy-Scope") != ScopeRO, Language: a.Lang, Languages: dictation.Languages,
		Speaks: dictation.Code(a.Speaks), Engine: a.Engine, Next: s.Next(a.Engine), HexVersion: text.Clean(s.HexVersion), HexWhy: text.Clean(s.HexWhy),
		Hex: s.Hex, Ready: s.Ready, Busy: s.Busy, Got: s.Got, Size: s.Size, Error: text.Clean(s.Err), Seconds: int(dictation.MaxTime.Seconds()), Cue: cueVolume()}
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

// putDictation is PUT /v1/dictation {on, language, engine}: the settings, of the machine that listens.
func (sv *Server) putDictation(w http.ResponseWriter, r *http.Request) {
	if !configGuard(w, r) {
		return
	}
	var c api.DictationChange
	if !readBody(w, r, &c, `{"on":bool,"language":…,"engine":…}`) {
		return
	}
	set := map[string]string{}
	if c.On != nil {
		set["dictation.enabled"] = strconv.FormatBool(*c.On)
	}
	if c.Language != nil {
		set["dictation.language"] = *c.Language
	}
	if c.Engine != nil {
		set["dictation.engine"] = *c.Engine
	}
	for k, v := range set {
		if _, _, _, err := config.Apply(false, k, v); err != nil {
			writeJSON(w, 400, map[string]string{"error": text.Clean(err.Error())})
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

// fetchEngine is POST /v1/dictation/engine: download smithy's own speech engine; GET /v1/dictation follows it.
func (sv *Server) fetchEngine(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	sv.scribe().Fetch()
	writeJSON(w, 202, sv.dictationNow(r))
}

// removeEngine is DELETE /v1/dictation/engine.
func (sv *Server) removeEngine(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	if err := sv.scribe().Remove(); err != nil {
		writeJSON(w, 409, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, sv.dictationNow(r))
}
