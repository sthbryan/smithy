// Package layout is where install.sh puts the smithy binary: the versions in
// $XDG_DATA_HOME/smithy/versions/<version> (default ~/.local/share), the command as a link at
// $XDG_BIN_HOME/smithy (default ~/.local/bin); on Windows %LOCALAPPDATA%\smithy\versions and
// %LOCALAPPDATA%\Programs\smithy. It also owns every home lookup: the user home, the smithy home
// ($SMITHY_HOME, else ~/.smithy) that holds data and config, and the warden and plans dirs.
package layout

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

func localAppData() string {
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return d
	}
	return filepath.Join(UserHome(), "AppData", "Local")
}

// DataDir holds the installed versions and dev builds.
func DataDir() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(localAppData(), "smithy")
	}
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "smithy")
	}
	return filepath.Join(UserHome(), ".local", "share", "smithy")
}

// VersionsDir holds one folder per installed version.
func VersionsDir() string { return filepath.Join(DataDir(), "versions") }

// DevDir holds the launcher's per-checkout dev builds.
func DevDir() string { return filepath.Join(DataDir(), "dev") }

// BinDir is the folder on PATH that holds the smithy command.
func BinDir() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(localAppData(), "Programs", "smithy")
	}
	if d := os.Getenv("XDG_BIN_HOME"); filepath.IsAbs(d) {
		return d
	}
	return filepath.Join(UserHome(), ".local", "bin")
}

// Exe is the binary's file name on this OS.
func Exe() string {
	if runtime.GOOS == "windows" {
		return "smithy.exe"
	}
	return "smithy"
}

// Link is the smithy command on PATH.
func Link() string { return filepath.Join(BinDir(), Exe()) }

// Command is the path to remember for the smithy binary exe: the command on PATH that leads to it
// (ours, Homebrew's), which stays when an update replaces the versioned folder; else exe itself.
func Command(exe string) string {
	real, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return exe
	}
	found, _ := exec.LookPath(Exe())
	for _, c := range []string{Link(), found} {
		if r, err := filepath.EvalSymlinks(c); err == nil && r == real && filepath.IsAbs(c) {
			return c
		}
	}
	return real
}

// Homebrew is the version of the Homebrew formula whose binary exe is: Homebrew keeps each one in
// <prefix>/Cellar/<formula>/<version>/, on every platform and prefix. "" when it is not one.
func Homebrew(exe string) string {
	real, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return ""
	}
	_, in, ok := strings.Cut(filepath.ToSlash(real), "/Cellar/")
	f := strings.Split(in, "/")
	if !ok || len(f) < 3 {
		return ""
	}
	v, _, _ := strings.Cut(f[1], "_") // a formula revision: 0.33.0_1
	return v
}

// BrewUpgrade updates Homebrew's copy; Homebrew 6 wants the tap spelled out.
const BrewUpgrade = "brew upgrade sthbryan/tap/smithy-cli"

// InApp reports whether exe is the copy inside the macOS desktop app.
func InApp(exe string) bool {
	real, err := filepath.EvalSymlinks(exe)
	return err == nil && strings.Contains(filepath.ToSlash(real), ".app/Contents/")
}

// LoginShell is the person's shell: $SHELL, else what the system has for them (a desktop entry or a
// container may not set it).
func LoginShell() string {
	if s := os.Getenv("SHELL"); s != "" {
		return s
	}
	if runtime.GOOS == "darwin" {
		return "/bin/zsh"
	}
	b, _ := os.ReadFile("/etc/passwd")
	uid := strconv.Itoa(os.Getuid())
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Split(l, ":"); len(f) == 7 && f[2] == uid && f[6] != "" {
			return f[6]
		}
	}
	return "/bin/sh"
}

// SkillsManifest lists, one per line, the skill folders `smithy skills install` wrote.
func SkillsManifest() string { return filepath.Join(Home(), "installed-skills") }

// PathRecord lists, one per line, the shell startup files a PATH line was added to.
func PathRecord() string { return filepath.Join(Home(), "path-added") }

// PathMarker precedes the PATH line install.sh and `smithy setup path add` write.
const PathMarker = "# smithy: run `smithy` from any terminal"

// OnPath reports whether dir is an entry of $PATH.
func OnPath(dir string) bool {
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if p != "" && filepath.Clean(p) == filepath.Clean(dir) {
			return true
		}
	}
	return false
}

// Semver reads major.minor.patch, a leading v and a -suffix ignored; ok is false for anything else
// (a dev build).
func Semver(s string) ([3]int, bool) {
	var v [3]int
	core, _, _ := strings.Cut(strings.TrimPrefix(s, "v"), "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// Newer reports whether release a comes after release b.
func Newer(a, b string) bool {
	va, oka := Semver(a)
	vb, okb := Semver(b)
	return oka && okb && slices.Compare(va[:], vb[:]) > 0
}
