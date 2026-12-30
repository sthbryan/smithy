package agents

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/skills"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
)

const pathMarker = layout.PathMarker

func binDir() string { return layout.BinDir() }

// RCFile is the shell startup file `setup path add` writes to: the one a new terminal reads. macOS
// terminals open login shells, which for bash read the first of three files only.
func RCFile() string {
	home := layout.UserHome()
	switch filepath.Base(layout.LoginShell()) {
	case "zsh":
		return filepath.Join(home, ".zshrc")
	case "fish":
		return filepath.Join(envOr(os.Getenv, "XDG_CONFIG_HOME", filepath.Join(home, ".config")), "fish", "config.fish")
	case "bash":
		if runtime.GOOS != "darwin" {
			return filepath.Join(home, ".bashrc")
		}
		for _, f := range []string{".bash_profile", ".bash_login", ".profile"} {
			if _, err := os.Stat(filepath.Join(home, f)); err == nil {
				return filepath.Join(home, f)
			}
		}
		return filepath.Join(home, ".bash_profile")
	}
	return filepath.Join(home, ".profile")
}

func pathLine(rc string) string {
	if strings.HasSuffix(rc, "config.fish") {
		return "fish_add_path " + binDir()
	}
	return `export PATH="` + binDir() + `:$PATH"`
}

func onPath() string {
	p, err := exec.LookPath("smithy")
	if err != nil {
		return ""
	}
	return p
}

func pathCmd(args []string) int {
	if len(args) == 0 || args[0] == "status" {
		rc := RCFile()
		switch {
		case onPath() != "":
			fmt.Println("path: smithy is on PATH (" + onPath() + ")")
		case hasPathLine(rc):
			fmt.Println("path: added in " + rc + "; open a new terminal")
		default:
			fmt.Printf("path: smithy is not on PATH (smithy setup path add writes `%s` to %s)\n", pathLine(rc), rc)
		}
		return 0
	}
	if args[0] != "add" {
		fmt.Fprintln(os.Stderr, "usage: smithy setup path [status|add]")
		return 2
	}
	rc, added, err := AddPath()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if !added {
		fmt.Println("already in " + rc)
		return 0
	}
	fmt.Printf("added %s to %s; open a new terminal, then run `smithy status`\n", binDir(), rc)
	return 0
}

func hasPathLine(rc string) bool {
	b, _ := os.ReadFile(rc)
	return strings.Contains(string(b), pathMarker)
}

// AddPath adds the folder of the smithy command to PATH in the shell's startup file and records the
// file for uninstall; added is false when the line is there already.
func AddPath() (rc string, added bool, err error) {
	rc = RCFile()
	if hasPathLine(rc) {
		return rc, false, nil
	}
	if err := os.MkdirAll(filepath.Dir(rc), 0o755); err != nil {
		return rc, false, err
	}
	b, _ := os.ReadFile(rc)
	f, err := os.OpenFile(rc, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return rc, false, err
	}
	sep := "\n"
	if len(b) == 0 || strings.HasSuffix(string(b), "\n") {
		sep = ""
	}
	_, err = fmt.Fprintf(f, "%s\n%s\n%s\n", sep, pathMarker, pathLine(rc))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return rc, false, err
	}
	RecordPathFile(rc)
	return rc, true, nil
}

// RecordPathFile notes rc in layout.PathRecord, so uninstall removes the PATH line it got.
func RecordPathFile(rc string) { skills.RecordLine(layout.PathRecord(), rc) }
