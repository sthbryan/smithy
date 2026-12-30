// Package ghx runs git and the GitHub CLI.
package ghx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SkillDir is the skill's scripts folder the launcher ran from (empty when run directly).
func SkillDir() string { return os.Getenv("SMITHY_SKILL_DIR") }

// RepoRoot is the top of the git checkout at dir, or "" outside one.
func RepoRoot(dir string) string {
	if !InCheckout(dir) {
		return ""
	}
	out, err := Git(Exec{}, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	return out
}

// InCheckout reports whether git could find a repo from dir: a .git in it or above, or git's
// variables naming one. It runs nothing, so a folder outside every repo costs no process.
func InCheckout(dir string) bool {
	if os.Getenv("GIT_DIR") != "" || os.Getenv("GIT_WORK_TREE") != "" {
		return true
	}
	d, err := filepath.Abs(dir)
	if err != nil {
		return true
	}
	if d, err = filepath.EvalSymlinks(d); err != nil {
		return true
	}
	for {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil || !errors.Is(err, os.ErrNotExist) {
			return true
		}
		up := filepath.Dir(d)
		if up == d {
			return false
		}
		d = up
	}
}

// Run runs a command and returns trimmed stdout; the error carries stderr's first line.
func Run(name string, args ...string) (string, error) {
	cmd, cancel := command(name, args...)
	defer cancel()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if i := strings.IndexByte(msg, '\n'); i > 0 {
			msg = msg[:i]
		}
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%s", msg)
	}
	return strings.TrimSpace(string(out)), nil
}

// GH runs gh and decodes its JSON output into v.
func GH(v any, args ...string) error {
	out, err := Run("gh", args...)
	if err != nil {
		return err
	}
	if out == "" {
		out = "null"
	}
	return json.Unmarshal([]byte(out), v)
}
