package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestSettingsTopFindsTheRightCheckout covers every kind of folder git can be asked from.
func TestSettingsTopFindsTheRightCheckout(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "protocol.file.allow=always"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	at := func(p ...string) string { return filepath.Join(append([]string{root}, p...)...) }
	mkdir := func(p string) string {
		t.Helper()
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	repo := mkdir(at("repo", "sub"))
	repo = filepath.Dir(repo)
	git(repo, "init", "-q", "-b", "main")
	git(repo, "commit", "-q", "--allow-empty", "-m", "one")
	git(repo, "worktree", "add", "-q", at("linked"))
	mkdir(at("linked", "sub"))
	git(repo, "worktree", "add", "-q", at("own"))
	mkdir(at("own", ".smithy"))
	if err := os.WriteFile(at("own", ".smithy", "config.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(at("own"), "add", "-f", ".smithy/config.json")
	git(mkdir(at("super")), "init", "-q", "-b", "main")
	git(at("super"), "submodule", "add", "-q", repo, "mod")
	git(mkdir(at("bare.git")), "init", "-q", "--bare")
	mkdir(at("plain", "sub"))
	mkdir(at("broken", ".git"))
	if err := os.Symlink(at("repo", "sub"), at("plain", "link")); err != nil {
		t.Skip("no symlinks here")
	}

	for dir, want := range map[string]string{
		repo:                repo,
		at("repo", "sub"):   repo,
		at("plain", "link"): repo,
		at("linked"):        repo,
		at("linked", "sub"): repo,
		at("own"):           at("own"),
		at("super"):         at("super"),
		at("super", "mod"):  at("super", "mod"),
		at("bare.git"):      "",
		at("plain", "sub"):  "",
		at("broken"):        "",
		at("missing"):       "",
	} {
		if got := settingsTop(dir); got != want {
			t.Errorf("settingsTop(%s) = %q, want %q", dir, got, want)
		}
	}
	t.Setenv("GIT_DIR", at("repo", ".git"))
	t.Setenv("GIT_WORK_TREE", repo)
	if got := settingsTop(at("plain", "sub")); got != repo {
		t.Errorf("GIT_DIR and GIT_WORK_TREE name the repo: got %q", got)
	}
}
