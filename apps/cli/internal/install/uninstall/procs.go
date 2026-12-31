package uninstall

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

type program struct {
	pid int
	exe string
}

// programs are the running programs with the path of each; none on Windows, where the app's own
// uninstaller closes it. Tests replace it.
var programs = func() []program {
	var out []program
	if runtime.GOOS == "linux" {
		links, _ := filepath.Glob("/proc/[0-9]*/exe")
		for _, l := range links {
			if exe, err := os.Readlink(l); err == nil {
				pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(l)))
				out = append(out, program{pid, strings.TrimSuffix(exe, " (deleted)")})
			}
		}
		return out
	}
	if runtime.GOOS != "darwin" {
		return nil
	}
	b, _ := exec.Command("/bin/ps", "-axo", "pid=,comm=").Output()
	for _, l := range strings.Split(string(b), "\n") {
		n, exe, _ := strings.Cut(strings.TrimSpace(l), " ")
		if pid, err := strconv.Atoi(n); err == nil {
			out = append(out, program{pid, strings.TrimSpace(exe)})
		}
	}
	return out
}

// running are the pids of the programs match takes, this one left out.
func running(match func(exe string) bool) []int {
	var out []int
	for _, p := range programs() {
		if p.pid != os.Getpid() && filepath.IsAbs(p.exe) && match(p.exe) {
			out = append(out, p.pid)
		}
	}
	return out
}

// gone waits up to d for every pid to end.
func gone(pids []int, d time.Duration) bool {
	for end := time.Now().Add(d); ; time.Sleep(100 * time.Millisecond) {
		left := 0
		for _, p := range pids {
			if auto.Alive(p) {
				left++
			}
		}
		if left == 0 {
			return true
		}
		if time.Now().After(end) {
			return false
		}
	}
}

// end asks the programs to close, and ends the ones that did not.
func end(pids []int) bool {
	for _, p := range pids {
		if pr, err := os.FindProcess(p); err == nil {
			_ = pr.Signal(syscall.SIGTERM)
		}
	}
	if gone(pids, 5*time.Second) {
		return true
	}
	for _, p := range pids {
		if pr, err := os.FindProcess(p); err == nil {
			_ = pr.Kill()
		}
	}
	return gone(pids, 2*time.Second)
}

// stepAside moves this program out of the folder that goes: Windows deletes no program that runs, but
// lets it be renamed.
func stepAside() {
	if runtime.GOOS != "windows" {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	to := filepath.Join(os.TempDir(), "smithy-gone-"+strconv.Itoa(os.Getpid())+".exe")
	if os.Rename(exe, to) == nil {
		_ = exec.Command("cmd", "/c", "ping -n 5 127.0.0.1 >nul & del /f /q \""+to+"\"").Start() // #nosec G204 -- our own copy
	}
}
