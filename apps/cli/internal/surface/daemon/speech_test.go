package daemon

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/speech"
)

func TestReadAloud(t *testing.T) {
	sv := &Server{}
	defer sv.voice.Close()
	for body, want := range map[string]int{
		`{"text":"The build is green."}`:                           200,
		`{"text":"日本語"}`:                                           422,
		`{"text":"` + strings.Repeat("a", speech.MaxText+1) + `"}`: 400,
		`no`: 400,
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/v1/speech", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		sv.readAloud(w, r)
		var a api.Voiced
		if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil || w.Code != want {
			t.Errorf("%.40s: %d %v", body, w.Code, err)
		}
		if ok := want == 200; ok != (len(a.Sound) > speech.Rate) || ok != (a.Rate == speech.Rate) || ok != (a.Error == "") {
			t.Errorf("%.40s: %d bytes at %d, %q", body, len(a.Sound), a.Rate, a.Error)
		}
	}
}
