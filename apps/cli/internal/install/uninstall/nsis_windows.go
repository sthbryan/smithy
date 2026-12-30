package uninstall

import (
	"os/exec"
	"path/filepath"
	"syscall"
)

// runNSIS runs the app's own uninstaller and waits for it. _?= makes it work from where it is instead of
// from a copy that is not waited for; NSIS wants it last and never in quotes, also with spaces in the path.
func runNSIS(p string) error {
	c := exec.Command(p) // #nosec G204 -- the app's own uninstaller
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + p + `" /S _?=` + filepath.Dir(p)}
	return c.Run()
}
