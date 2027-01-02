package daemon

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/speech"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// readAloud is POST /v1/speech {text}: the sound of a few English sentences. Nothing of it is kept or logged.
func (sv *Server) readAloud(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var a api.Aloud
	// JSON may write a byte as six.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 6*speech.MaxText+1<<10)).Decode(&a); err != nil || len(a.Text) > speech.MaxText {
		writeJSON(w, 400, api.Voiced{Error: `body must be {"text":…}, at most ` + strconv.Itoa(speech.MaxText) + " bytes of it"})
		return
	}
	sound, err := sv.voice.Say(r.Context(), a.Text)
	switch {
	case errors.Is(err, speech.ErrNothing):
		writeJSON(w, 422, api.Voiced{Error: err.Error()})
	case err != nil:
		writeJSON(w, 500, api.Voiced{Error: text.Clean(err.Error())})
	default:
		writeJSON(w, 200, api.Voiced{Sound: sound, Rate: speech.Rate})
	}
}
