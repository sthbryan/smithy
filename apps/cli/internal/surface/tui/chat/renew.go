package chat

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

// renewal is what moving this machine's daemon to the version of this smithy needs.
type renewal struct {
	mine      string
	versionOf func(*api.Info) string
	workOf    func(*api.Info) (int, bool)
	restart   func() (*api.Info, error)
	in        io.Reader // nil without a terminal to ask in
	out       io.Writer
}

func renewLocal(i *api.Info) (*api.Info, error) {
	r := renewal{mine: kit.Version, versionOf: daemon.VersionOf, workOf: daemon.WorkOf, out: os.Stderr,
		restart: func() (*api.Info, error) {
			exe, err := os.Executable()
			if err != nil {
				return nil, err
			}
			return daemon.RestartOn(layout.Command(exe), io.Discard)
		}}
	if isTTY(os.Stdin) && isTTY(os.Stderr) {
		r.in = os.Stdin
	}
	return r.run(i)
}

// run restarts an older daemon on this binary: a smithy updated with install.sh or brew leaves the old
// one running, and the person only typed smithy. It asks when that would stop work. A daemon that is
// kept, or a newer one, is versionBlock's to explain.
func (r renewal) run(i *api.Info) (*api.Info, error) {
	v := r.versionOf(i)
	if daemon.SameVersion(v, r.mine) || !olderVersion(v, r.mine) {
		return i, nil
	}
	if n, busy := r.workOf(i); busy {
		if r.in == nil {
			return i, nil
		}
		what := "work is running"
		if n > 0 {
			what = fmt.Sprintf("%d session(s) are working", n)
		}
		fmt.Fprintf(r.out, "smithy: %s in the daemon, which is still %s. Restart it on %s? What is working stops where it is. [y/N] ", what, daemon.VTag(v), daemon.VTag(r.mine))
		line, _ := bufio.NewReader(r.in).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
			return i, nil
		}
	}
	fmt.Fprintf(r.out, "smithy: restarting the daemon on %s (it was %s)\n", daemon.VTag(r.mine), daemon.VTag(v))
	return r.restart()
}
