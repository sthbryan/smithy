package daemon

import (
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// This file is how work goes down and its result comes back up: a session that got work from another one owes it an
// answer, and what it says last is that answer, whether it is a bot or it codes. While others work for it, or a
// command of its own runs, it is not done, so a result goes up one step at a time and once.
//
// live.todo has who wrote to it and waits in its inbox, live.owes whose work has begun, both with one entry for each
// message. What nobody will wake it for again goes up by settle.

// answersLocked reports whether what session f writes to t is an answer or a report, not work for it.
func (sv *Server) answersLocked(f, t *live) bool {
	return f.worksFor(t.s.ID) || slices.Contains(f.telling, t.s.ID) || f.s.Parent == t.s.ID || sv.askedByLocked(f.s, t.s)
}

func (l *live) worksFor(id string) bool {
	return slices.Contains(l.owes, id) || slices.Contains(l.todo, id)
}

// waitsLocked reports whether something that l started will still write to it.
func (sv *Server) waitsLocked(l *live) bool { return sv.waitsPastLocked(l, nil) }

// waitsPastLocked is waitsLocked without the sessions in seen: work can go round in a ring, where each waits for the next.
func (sv *Server) waitsPastLocked(l *live, seen []*live) bool {
	if l.answers > 0 || len(l.s.Wakes) > 0 || sv.taskRuns.of(l.s.ID) {
		return true
	}
	seen = append(seen, l)
	for _, c := range sv.sessions {
		if slices.Contains(seen, c) {
			continue
		}
		if slices.Contains(c.telling, l.s.ID) || c.worksFor(l.s.ID) && (c.midTurn() || sv.waitsPastLocked(c, seen)) {
			return true
		}
	}
	return false
}

// beginLocked counts message m, whose turn starts, as begun.
func (l *live) beginLocked(m heard) {
	from, _ := strings.CutPrefix(m.by, "session:")
	if i := slices.Index(l.todo, from); m.answer {
		l.answers--
	} else if i >= 0 {
		l.todo = slices.Delete(l.todo, i, i+1)
		l.owes = append(l.owes, from)
	}
}

// dropLocked forgets the work of l, which was stopped, and returns whose it was.
func (l *live) dropLocked() []string {
	to := slices.Concat(l.owes, l.todo)
	l.owes, l.todo, l.answers, l.result = nil, nil, 0, ""
	slices.Sort(to)
	to = slices.Compact(to)
	l.telling = append(l.telling, to...) // it may be telling others right now
	return to
}

// dueLocked takes from what l owes those that get said, the answer of the turn that ended now, which by started.
// What it answers a person who wrote in its conversation stays there. ended says that nothing else waits for l.
func (sv *Server) dueLocked(l *live, by, said string, ended bool) []string {
	if human(by) {
		return nil
	}
	l.result = said
	if len(l.owes) == 0 || sv.waitsLocked(l) {
		return nil
	}
	from, _ := strings.CutPrefix(by, "session:")
	switch {
	case ended:
		l.telling, l.owes = l.owes, nil
	case slices.Contains(l.owes, from) && !slices.Contains(l.todo, from): // else it wrote again: one answer for all of it
		l.telling = []string{from}
		l.owes = slices.DeleteFunc(l.owes, func(id string) bool { return id == from })
	default:
		return nil
	}
	slices.Sort(l.telling)
	l.telling = slices.Compact(l.telling)
	return l.telling
}

// answerBack gives what l said last to those it was for.
func (sv *Server) answerBack(l *live, to []string, said string) {
	said = unhushed(said) // a report over that line is still one: whoever gave the work waits for it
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
		if _, err := sv.send(sv.BusKey(l.s.ID), id, "", text.Clip(said, MaxMail/4), true); err != nil && sv.log != nil {
			sv.log("answer of " + l.s.ID + ": " + err.Error())
		}
	}
	if len(to) > 0 {
		sv.mu.Lock()
		l.telling = nil
		sv.mu.Unlock()
	}
	sv.settle()
}

// settle gives the results that were held for something that will not come: who it was asked of had nothing to say, or
// was stopped. A session at rest gets no turn to do it in.
func (sv *Server) settle() {
	sv.mu.Lock()
	var l *live
	for _, x := range sv.sessions {
		if len(x.owes) > 0 && len(x.telling) == 0 && !x.midTurn() && len(x.inbox) == 0 && !sv.waitsLocked(x) {
			l = x
			break
		}
	}
	if l == nil {
		sv.mu.Unlock()
		return
	}
	said := l.result
	to := l.dropLocked()
	sv.mu.Unlock()
	sv.answerBack(l, to, said) // which looks for the next one
}
