package daemon

import (
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// This file is how work goes down and its result comes back up: a session that got work from another one owes it an
// answer, and what it says last is that answer, whether it is a bot or it codes. While others work for it, or a
// command of its own runs, it is not done, so a result goes up one step at a time and once.

// answersLocked reports whether what session f writes to t is an answer or a report, not work for it.
func (sv *Server) answersLocked(f, t *live) bool {
	return slices.Contains(f.owes, t.s.ID) || slices.Contains(f.telling, t.s.ID) || f.s.Parent == t.s.ID || sv.askedByLocked(f.s, t.s)
}

// waitsLocked reports whether something that l started will still write to it.
func (sv *Server) waitsLocked(l *live) bool {
	if l.answers > 0 || len(l.s.Wakes) > 0 || sv.taskRuns.of(l.s.ID) {
		return true
	}
	for _, c := range sv.sessions {
		busy := c.s.Status == StatusWorking || c.s.Status == StatusNeedsYou
		if c != l && (slices.Contains(c.telling, l.s.ID) || busy && slices.Contains(c.owes, l.s.ID)) {
			return true
		}
	}
	return false
}

// dueLocked takes from what l owes those that get the answer of the turn that ended now, which by started at began.
// What it answers a person who wrote in its conversation stays there.
func (sv *Server) dueLocked(l *live, by string, began time.Time, ended bool) []string {
	if len(l.owes) == 0 || sv.waitsLocked(l) {
		return nil
	}
	from, _ := strings.CutPrefix(by, "session:")
	var to []string
	switch i := slices.Index(l.owes, from); {
	case human(by):
		l.owes = nil
		return nil
	case ended:
		to, l.owes = l.owes, nil
	case i >= 0:
		l.owes = slices.Delete(l.owes, i, i+1)
		if slices.Contains(l.owes, from) { // it wrote again meanwhile: one answer for all of it
			return nil
		}
		to = []string{from}
	}
	slices.Sort(to)
	to = slices.DeleteFunc(slices.Compact(to), func(id string) bool {
		return sv.sessions[id] == nil || sv.saidLocked(l, id) >= maxAnswers ||
			slices.ContainsFunc(l.mail, func(m Mail) bool { return m.From == l.s.ID && m.To == id && !m.Time.Before(began) }) // told already
	})
	l.telling = to
	return to
}

// answerBack gives what l said last to those it was for.
func (sv *Server) answerBack(l *live, to []string, said string) {
	if len(to) == 0 {
		return
	}
	if said = strings.TrimSpace(said); quiet(said) { // a report over that line is still one: whoever gave the work waits for it
		said = strings.TrimSpace(said[:strings.LastIndexByte(said, '\n')+1])
	}
	none := said == ""
	if none {
		said = "I have nothing to add."
	}
	for _, id := range to {
		sv.mu.Lock()
		t := sv.sessions[id]
		skip := t == nil || none && !family(l.s, t.s) // who only told it something waits for nothing
		sv.mu.Unlock()
		if skip {
			continue
		}
		if _, err := sv.BusSend(sv.BusKey(l.s.ID), id, text.Clip(said, MaxMail/4)); err != nil && sv.log != nil {
			sv.log("answer of " + l.s.ID + ": " + err.Error())
		}
	}
	sv.mu.Lock()
	l.telling = nil
	sv.mu.Unlock()
}
