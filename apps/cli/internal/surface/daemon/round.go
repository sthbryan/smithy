package daemon

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// maxRound is how many bots one message goes to.
const maxRound = 12

// AskRound sends msg to each of the bots, in a new conversation with it. One that cannot start does not stop the
// others: why is in Failed. The error is for a message that went to none.
func (sv *Server) AskRound(names []string, dir, msg, by string) (api.Round, error) {
	var to []string
	for _, n := range names {
		if n = strings.TrimSpace(n); n != "" && !slices.Contains(to, n) {
			to = append(to, n)
		}
	}
	switch {
	case len(to) < 2 || len(to) > maxRound:
		return api.Round{}, fmt.Errorf("%w: bots must be 2 to %d names", errBadRequest, maxRound)
	case strings.TrimSpace(msg) == "":
		return api.Round{}, fmt.Errorf("%w: message says what you want from them", errBadRequest)
	}
	r := api.Round{ID: "r-" + randomHex(), Sessions: []Session{}, Failed: map[string]string{}}
	var first error
	for i, name := range to {
		own := msg
		if i < len(to)-1 { // the last one takes the images themselves
			own = sv.copyPastes(msg)
		}
		s, err := sv.startBotOn(r.ID, name, "", "", "", dir, own, by)
		if err != nil && s.ID == "" {
			if r.Failed[name] = err.Error(); first == nil {
				first = err
			}
			continue
		}
		r.Sessions = append(r.Sessions, s)
	}
	if len(r.Sessions) == 0 {
		return api.Round{}, first
	}
	return r, nil
}

// tellRound sends msg to every conversation of a round that is not archived, as AskRound does for a new one.
func (sv *Server) tellRound(id, msg, by string) (api.Round, error) {
	r := api.Round{ID: id, Sessions: []Session{}, Failed: map[string]string{}}
	var all []Session
	for _, s := range sv.Sessions() {
		if id != "" && s.Round == id && !s.Archived {
			all = append(all, s)
		}
	}
	if len(all) == 0 {
		return api.Round{}, errNoSession
	}
	var first error
	for i, s := range all {
		own := msg
		if i < len(all)-1 {
			own = sv.copyPastes(msg)
		}
		if err := sv.SendSession(s.ID, own, by); err != nil {
			if r.Failed[s.Bot] = err.Error(); first == nil {
				first = err
			}
			continue
		}
		r.Sessions = append(r.Sessions, s)
	}
	if len(r.Sessions) == 0 {
		return api.Round{}, first
	}
	return r, nil
}

func randomHex() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// copyPastes is msg with a copy of each image it attaches from the shared folder: a conversation takes the ones its
// first message names.
func (sv *Server) copyPastes(msg string) string {
	sv.pastes.mu.Lock()
	defer sv.pastes.mu.Unlock()
	if sv.pastes.dir == "" || !strings.Contains(msg, sv.pastes.dir) {
		return msg
	}
	lines := strings.Split(msg, "\n")
	for i, p := range lines {
		if filepath.Dir(p) != sv.pastes.dir {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if to := filepath.Join(sv.pastes.dir, randomHex()+filepath.Ext(p)); writeNew(to, b) == nil {
			lines[i] = to
		}
	}
	return strings.Join(lines, "\n")
}

// askRound is POST /v1/bots/ask: with bots it starts a round, with round it writes to one that is there.
func (sv *Server) askRound(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Bots    []string `json:"bots"`
		Round   string   `json:"round"`
		Dir     string   `json:"dir"`
		Message string   `json:"message"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxMessage+4<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"bots\":[…],\"dir\":…,\"message\":…}"})
		return
	}
	var round api.Round
	var err error
	if who := r.Header.Get("X-Smithy-Who"); req.Round != "" {
		round, err = sv.tellRound(req.Round, req.Message, who)
	} else {
		round, err = sv.AskRound(req.Bots, req.Dir, req.Message, who)
	}
	if err != nil {
		sessionErr(w, err)
		return
	}
	writeJSON(w, 201, round)
}
