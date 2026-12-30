package skills

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFinderAsksGitOnce counts the git runs behind finding every skill: the web's setup reads them all.
func TestFinderAsksGitOnce(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "runs")
	fake := "#!/bin/sh\necho run >>'" + log + "'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", dir)
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	find := Finder()
	for _, s := range Known {
		find(s)
	}
	b, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		t.Skip("the stand-in git does not run here")
	}
	if string(b) != "run\n" {
		t.Errorf("finding %d skills ran git %d times, want 1", len(Known), len(b)/4)
	}
}
