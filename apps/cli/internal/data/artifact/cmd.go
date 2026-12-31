package artifact

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// Usage is `smithy artifact --help`.
const Usage = `usage: smithy artifact add <file.html|folder|-> [--title <t>] [--id <id>]
       smithy artifact open [<id>]
       smithy artifact list [--json]
       smithy artifact rm <id>

Pages an agent made for you to look at: a report, a mockup, a small app. They are kept in
~/.smithy/artifacts and the daemon serves each at a link of its own, for any agent on any harness.
add takes an .html file, a folder with an index.html, or HTML on stdin (-), and prints the link;
--id publishes over one you have and keeps its link. open shows one in your browser, the last one
without an id, and starts the daemon when none runs. The web app and /artifacts list them.
A page runs in a sandbox: it cannot reach Smithy, keep data in the browser or fetch other sites.
Turn them off with: smithy config set artifacts.enabled false`

// Main runs `smithy artifact`. link makes a path the daemon's address, "" while none runs; by says who
// publishes; open shows a path in the browser and returns its address.
func Main(args []string, by Page, link func(string) string, open func(string) (string, error), in io.Reader, out, errw io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintln(errw, "smithy artifact:", err)
		return 1
	}
	usage := func() int {
		fmt.Fprintln(errw, Usage)
		return 2
	}
	var rest []string
	asJSON := false
	for i := 0; i < len(args); i++ {
		k, v, eq := strings.Cut(args[i], "=")
		switch k {
		case "-h", "--help":
			fmt.Fprintln(out, Usage)
			return 0
		case "--json":
			asJSON = true
		case "--title", "--id":
			if !eq {
				if i++; i == len(args) {
					return usage()
				}
				v = args[i]
			}
			if k == "--id" {
				by.ID = v
			} else {
				by.Title = v
			}
		default:
			rest = append(rest, args[i])
		}
	}
	switch {
	case len(rest) == 2 && rest[0] == "add":
		if rest[1] == "-" {
			b, err := io.ReadAll(io.LimitReader(in, MaxBytes+1))
			if err != nil {
				return fail(err)
			}
			by.HTML = string(b)
		} else {
			by.Source, _ = filepath.Abs(rest[1])
		}
		a, skipped, err := Publish(by)
		if err != nil {
			return fail(err)
		}
		if len(skipped) > 0 {
			fmt.Fprintf(errw, "left out: %s\n", strings.Join(skipped, ", "))
		}
		fmt.Fprintf(errw, "published %q (id %s)\n", a.Title, a.ID)
		u := link(a.Path)
		if u == "" {
			fmt.Fprintln(errw, "no daemon is running to serve it; the person sees it with: smithy artifact open", a.ID)
			return 0
		}
		fmt.Fprintln(out, u)
	case len(rest) > 0 && len(rest) <= 2 && rest[0] == "open":
		if !Enabled() {
			return fail(ErrOff)
		}
		l := List()
		if len(rest) == 2 {
			l = slices.DeleteFunc(l, func(a api.Artifact) bool { return a.ID != rest[1] })
		}
		if len(l) == 0 {
			return fail(ErrNotFound)
		}
		u, err := open(l[0].Path)
		if err != nil {
			return fail(err)
		}
		fmt.Fprintln(out, u)
	case len(rest) == 1 && rest[0] == "list":
		l := List()
		if asJSON {
			b, err := json.MarshalIndent(l, "", "  ")
			if err != nil {
				return fail(err)
			}
			fmt.Fprintln(out, string(b))
			return 0
		}
		if !Enabled() {
			fmt.Fprintln(errw, "artifacts are off, so none is served")
		}
		for _, a := range l {
			where := link(a.Path)
			if where == "" {
				where = a.ID
			}
			fmt.Fprintf(out, "%s  %s  %s\n", a.Updated.Local().Format("2006-01-02 15:04"), where, text.Clean(a.Title))
		}
	case len(rest) == 2 && rest[0] == "rm":
		by.ID = rest[1]
		if err := Remove(by); err != nil {
			return fail(err)
		}
		fmt.Fprintln(out, "removed", rest[1])
	default:
		return usage()
	}
	return 0
}
