package chat

import (
	"errors"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// Updating with install.sh or brew left the old daemon running, and smithy answered with an error.
func TestAnOlderDaemonMovesToThisSmithy(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		daemon, mine, answer string
		sessions             int
		busy, noTerminal     bool
		restarts             bool
		says                 string
	}{
		"idle":              {daemon: "0.32.0", mine: "0.33.0", restarts: true, says: "restarting the daemon on v0.33.0 (it was v0.32.0)"},
		"idle, no terminal": {daemon: "0.32.0", mine: "0.33.0", noTerminal: true, restarts: true, says: "restarting"},
		"working, yes":      {daemon: "0.32.0", mine: "0.33.0", sessions: 2, busy: true, answer: "y\n", restarts: true, says: "2 session(s) are working"},
		"working, no":       {daemon: "0.32.0", mine: "0.33.0", sessions: 2, busy: true, answer: "\n", says: "[y/N]"},
		"a workflow, no":    {daemon: "0.32.0", mine: "0.33.0", busy: true, answer: "n\n", says: "work is running"},
		"working, no one":   {daemon: "0.32.0", mine: "0.33.0", sessions: 1, busy: true, noTerminal: true},
		"same":              {daemon: "0.33.0", mine: "0.33.0"},
		"newer":             {daemon: "0.34.0", mine: "0.33.0"},
		"this is a dev one": {daemon: "0.32.0", mine: "dev"},
		"that is a dev one": {daemon: "dev", mine: "0.33.0"},
	} {
		old, fresh := &api.Info{PID: 1}, &api.Info{PID: 2}
		var out strings.Builder
		r := renewal{mine: c.mine, out: &out, in: strings.NewReader(c.answer),
			versionOf: func(*api.Info) string { return c.daemon },
			workOf:    func(*api.Info) (int, bool) { return c.sessions, c.busy },
			restart:   func() (*api.Info, error) { return fresh, nil }}
		if c.noTerminal {
			r.in = nil
		}
		i, err := r.run(old)
		if err != nil || (i == fresh) != c.restarts {
			t.Errorf("%s: restarted %v, want %v (%v)", name, i == fresh, c.restarts, err)
		}
		if !strings.Contains(out.String(), c.says) || c.says == "" && out.Len() > 0 {
			t.Errorf("%s: said %q, want %q", name, out.String(), c.says)
		}
	}
	r := renewal{mine: "0.33.0", out: &strings.Builder{}, versionOf: func(*api.Info) string { return "0.32.0" },
		workOf: func(*api.Info) (int, bool) { return 0, false }, restart: func() (*api.Info, error) { return nil, errors.New("no") }}
	if _, err := r.run(&api.Info{}); err == nil {
		t.Error("a restart that failed was hidden")
	}
}
