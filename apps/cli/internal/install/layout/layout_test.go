package layout

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// program writes an empty program at the path of the parts and returns it, links resolved.
func program(t *testing.T, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return real
}

func link(t *testing.T, to, at string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("links need a right there; Windows installs copies")
	}
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(to, at); err != nil {
		t.Fatal(err)
	}
}

// A service that remembered the version folder ran the old smithy after an update.
func TestCommandIsWhatAnUpdateKeeps(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_BIN_HOME", filepath.Join(d, "bin"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(d, "data"))
	t.Setenv("PATH", filepath.Join(d, "brew"))
	ours := program(t, VersionsDir(), "0.33.0", Exe())
	link(t, ours, Link())
	if got := Command(ours); got != Link() {
		t.Errorf("ours: %s, want %s", got, Link())
	}
	brew := program(t, d, "Cellar", "smithy-cli", "0.33.0", "bin", Exe())
	link(t, brew, filepath.Join(d, "brew", Exe()))
	if got, want := Command(brew), filepath.Join(d, "brew", Exe()); got != want {
		t.Errorf("Homebrew's: %s, want %s", got, want)
	}
	alone := program(t, d, "build", Exe())
	if got := Command(alone); got != alone {
		t.Errorf("one no command leads to: %s, want itself", got)
	}
	if got := Command(filepath.Join(d, "gone")); got != filepath.Join(d, "gone") {
		t.Errorf("a missing one: %s", got)
	}
}

func TestWhoseCopyItIs(t *testing.T) {
	d := t.TempDir()
	for _, c := range []struct {
		path, brew string
		app        bool
	}{
		{"Cellar/smithy-cli/0.33.0/bin/smithy", "0.33.0", false},
		{"Cellar/smithy-cli/0.33.0_1/libexec/smithy", "0.33.0", false},
		{"Cellar/smithy", "", false},
		{"smithy.app/Contents/Resources/cli/smithy", "", true},
		{"versions/0.33.0/smithy", "", false},
	} {
		p := program(t, d, c.path)
		if got := Homebrew(p); got != c.brew {
			t.Errorf("Homebrew(%s) = %q, want %q", c.path, got, c.brew)
		}
		if got := InApp(p); got != c.app {
			t.Errorf("InApp(%s) = %v", c.path, got)
		}
	}
	if gone := filepath.Join(d, "gone"); Homebrew(gone) != "" || InApp(gone) {
		t.Error("a missing file belongs to nobody")
	}
}

func TestLoginShell(t *testing.T) {
	t.Setenv("SHELL", "/opt/fish")
	if got := LoginShell(); got != "/opt/fish" {
		t.Errorf("$SHELL: %s", got)
	}
	t.Setenv("SHELL", "")
	if got := LoginShell(); !filepath.IsAbs(got) && runtime.GOOS != "windows" {
		t.Errorf("without $SHELL: %q", got)
	}
}

func TestOnPath(t *testing.T) {
	d := t.TempDir()
	t.Setenv("PATH", d+string(filepath.Separator)+string(os.PathListSeparator))
	if !OnPath(d) || OnPath(filepath.Join(d, "x")) || OnPath("") {
		t.Errorf("PATH=%s", os.Getenv("PATH"))
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.33.0", "0.32.9", true},
		{"v0.33.10", "0.33.9", true},
		{"0.33.0", "v0.33.0", false},
		{"0.32.0", "0.33.0", false},
		{"dev", "0.33.0", false},
		{"0.33.0", "", false},
		{"0.33.x", "0.1.0", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
