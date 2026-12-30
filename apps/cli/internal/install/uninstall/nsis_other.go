//go:build !windows

package uninstall

import (
	"os/exec"
	"path/filepath"
)

// runNSIS is Windows' own; elsewhere only a test calls it, on a stand-in.
func runNSIS(p string) error {
	return exec.Command(p, "/S", "_?="+filepath.Dir(p)).Run() // #nosec G204 -- the app's own uninstaller
}
