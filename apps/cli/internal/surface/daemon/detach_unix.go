//go:build !windows

package daemon

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// terminate asks pid to shut down cleanly (SIGTERM).
func terminate(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) }

// killHard ends pid at once (SIGKILL); only for a daemon that ignored terminate.
func killHard(pid int) error { return syscall.Kill(pid, syscall.SIGKILL) }

// procName is the executable path ps reports for pid, or /proc where a small Linux has no ps ("" when
// unknown).
func procName(pid int) string {
	out, err := exec.Command("ps", "-o", "comm=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		exe, _ := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe")
		return exe
	}
	return strings.TrimSpace(string(out))
}
