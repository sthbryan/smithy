package uninstall

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
)

// accountHome is this account's home folder as the system has it, whatever HOME says; "" when it
// has none.
var accountHome = func() string {
	if runtime.GOOS == "windows" {
		if u, err := user.Current(); err == nil {
			return u.HomeDir
		}
		return ""
	}
	u, err := user.LookupId(strconv.Itoa(os.Getuid()))
	if err != nil {
		return ""
	}
	return u.HomeDir
}

// realPath is p with links resolved as far as it exists.
func realPath(p string) string {
	p = filepath.Clean(p)
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	if d := filepath.Dir(p); d != p {
		return filepath.Join(realPath(d), filepath.Base(p))
	}
	return p
}

// elsewhere reports whether HOME is not this account's home (a trial in a folder of its own, a test).
// Then only what is under that HOME is smithy's to remove: the service manager, /Applications, the
// container images and tailscale belong to the account, whose own smithy may be using them.
func elsewhere() bool {
	a := accountHome()
	return a != "" && realPath(a) != realPath(layout.UserHome())
}

// within reports whether p is dir or inside it.
func within(p, dir string) bool { return p == dir || inside(p, dir) }

// mayRemove is asked before anything is deleted or moved: p must be one thing inside a folder, never a
// home or what holds it; with another HOME, nothing of the account's own home. In a test it stops the
// run instead when p is not in the temp folder.
func mayRemove(p string) error {
	if !filepath.IsAbs(p) {
		return fmt.Errorf("%q is not a full path", p)
	}
	// The link itself goes, not what it points to: only its folder is resolved.
	at := filepath.Join(realPath(filepath.Dir(p)), filepath.Base(filepath.Clean(p)))
	home := realPath(layout.UserHome())
	if testing.Testing() && !inside(at, realPath(os.TempDir())) {
		panic("a test was about to remove " + p + ", which is not in the temp folder")
	}
	if at == filepath.Dir(at) || within(home, at) {
		return errors.New("it holds your home folder")
	}
	if a := accountHome(); elsewhere() && within(at, realPath(a)) && !inside(at, home) {
		return fmt.Errorf("HOME is %s, and this is in %s", layout.UserHome(), a)
	}
	return nil
}

// remove deletes p and what is in it.
func remove(p string) error {
	if err := mayRemove(p); err != nil {
		return err
	}
	return os.RemoveAll(p)
}

// prune removes dirs that are empty now, in the order given.
func prune(dirs ...string) {
	for _, d := range dirs {
		if strings.TrimSpace(d) != "" && mayRemove(d) == nil {
			_ = os.Remove(d) // only an empty folder
		}
	}
}
