package agents

import (
	"runtime"
	"strings"
)

// InstallCommand is the shell command that installs agent CLI name, from the catalog, and whether
// smithy may run it: a catalog entry that only points at a page ("see …") is shown, not run, and on
// Windows there is no shell here to run one in.
func InstallCommand(name string) (string, bool) {
	c := strings.TrimSpace(InstallHint[name])
	return c, c != "" && !strings.HasPrefix(c, "see ") && runtime.GOOS != "windows"
}
