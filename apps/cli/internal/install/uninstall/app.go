package uninstall

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// appID is the desktop app's identifier (apps/desktop/src-tauri/tauri.conf.json): its folders carry it.
const appID = "com.justcallmebryan.smithy"

// caskrooms are Homebrew's folders of installed apps; /Applications is the machine's. Tests move them.
var (
	caskrooms    = []string{"/opt/homebrew/Caskroom", "/usr/local/Caskroom"}
	applications = "/Applications"
)

// system is the one whose app is looked for; tests look for each one's on any of them.
var system = runtime.GOOS

// desktop is the desktop app as it is on this computer.
type desktop struct {
	bundles []string // what to remove: the .app, the AppImage or the setup's uninstaller
	pids    []int    // its running processes
	cache   []string
	data    []string // its settings and the computers it paired
	stays   []api.UninstallStay
	wait    time.Duration // how long it may take to close by itself
}

// close ends the open app: by itself, when it has a moment to, else by asking the system.
func (d *desktop) close() error {
	if gone(d.pids, d.wait) || end(d.pids) {
		return nil
	}
	return fmt.Errorf("it did not close")
}

func (d *desktop) stay(what, how string, command bool) {
	d.stays = append(d.stays, api.UninstallStay{What: what, How: how, Command: command})
}

const theApp = "The desktop app"

func findDesktop() desktop {
	var d desktop
	switch system {
	case "darwin":
		d.mac()
	case "windows":
		d.windows()
	default:
		d.linux()
	}
	d.cache, d.data = existing(d.cache), existing(d.data)
	return d
}

func existing(ps []string) []string {
	return slices.DeleteFunc(ps, func(p string) bool { _, err := os.Lstat(p); return err != nil })
}

// isBundle reports whether p is the desktop app's bundle, by the identifier inside it.
func isBundle(p string) bool {
	b, err := os.ReadFile(filepath.Join(p, "Contents", "Info.plist"))
	return err == nil && strings.Contains(string(b), "<string>"+appID+"</string>")
}

// sameFile reports whether two paths are one file: most Macs' disks ignore the case of a name.
func sameFile(a, b string) bool {
	x, err := os.Stat(a)
	y, err2 := os.Stat(b)
	return err == nil && err2 == nil && os.SameFile(x, y)
}

// mounts is what `mount` says: a line per mounted file system. Tests replace it.
var mounts = func() string {
	b, _ := exec.Command("/sbin/mount").Output()
	return string(b)
}

// original is where a translocated bundle really is: macOS runs a downloaded app that was never moved
// from a read-only mirror of it, and the list of mounts names its source. "" when it does not say.
func original(bundle string) string {
	for _, l := range strings.Split(mounts(), "\n") {
		from, rest, ok := strings.Cut(l, " on ")
		at, kind, ok2 := strings.Cut(rest, " (")
		if ok && ok2 && strings.HasPrefix(kind, "nullfs") && filepath.IsAbs(from) && within(realPath(bundle), realPath(at)) {
			return from
		}
	}
	return ""
}

func (d *desktop) mac() {
	home := layout.UserHome()
	dirs := []string{filepath.Join(home, "Applications")}
	if !elsewhere() {
		dirs = append(dirs, applications)
	}
	var found []string
	for _, dir := range dirs {
		// Up to v0.32 the app was smithy.app, and one that updated itself keeps that name.
		found = append(found, filepath.Join(dir, "Smithy.app"), filepath.Join(dir, "smithy.app"))
	}
	for _, p := range programs() {
		bundle, _, ok := strings.Cut(p.exe, "/Contents/MacOS/")
		if !ok || !isBundle(bundle) || elsewhere() && !inside(realPath(bundle), realPath(home)) {
			continue
		}
		d.pids = append(d.pids, p.pid)
		if strings.Contains(bundle, "/AppTranslocation/") {
			if bundle = original(bundle); bundle == "" {
				d.stay(theApp, "Move Smithy to the Trash from where you opened it: macOS does not say where that is.", false)
				continue
			}
		}
		if strings.HasPrefix(bundle, "/Volumes/") {
			d.stay(theApp, "It runs from its disk image. Eject the image in Finder, and delete the .dmg you downloaded.", false)
			continue
		}
		found = append(found, bundle)
	}
	cask := false
	for _, c := range caskrooms {
		_, err := os.Stat(filepath.Join(c, "smithy-desktop"))
		cask = cask || err == nil && !elsewhere()
	}
	if cask {
		d.stay(theApp+", which Homebrew installed", "brew uninstall --cask smithy-desktop", true)
	}
	for _, b := range found {
		if !isBundle(b) || slices.ContainsFunc(d.bundles, func(had string) bool { return sameFile(had, b) }) || cask && filepath.Dir(b) == applications {
			continue
		}
		d.bundles = append(d.bundles, b)
	}
	lib := filepath.Join(home, "Library")
	d.cache = []string{filepath.Join(lib, "Caches", appID), filepath.Join(lib, "HTTPStorages", appID), filepath.Join(lib, "HTTPStorages", appID+".binarycookies"),
		filepath.Join(lib, "Saved Application State", appID+".savedState")}
	d.data = []string{filepath.Join(lib, "Application Support", appID), filepath.Join(lib, "WebKit", appID), filepath.Join(lib, "Preferences", appID+".plist")}
}

// handler is the menu entry the app writes on Linux so smithy:// links open it.
func handler() string {
	return filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "applications", "smithy-shell-handler.desktop")
}

func xdg(env, def string) string {
	if d := os.Getenv(env); filepath.IsAbs(d) {
		return d
	}
	return filepath.Join(layout.UserHome(), filepath.FromSlash(def))
}

// dpkgList is what a .deb of the app leaves; tests move it.
var dpkgList = "/var/lib/dpkg/info/smithy.list"

func (d *desktop) linux() {
	for _, l := range lines(handler()) {
		if exec, ok := strings.CutPrefix(l, "Exec="); ok {
			exec, _, _ = strings.Cut(strings.TrimPrefix(exec, `"`), `"`)
			// The one install.sh placed goes with smithy's programs.
			if strings.HasSuffix(exec, ".AppImage") && !inside(exec, layout.DataDir()) && len(existing([]string{exec})) == 1 {
				d.bundles = append(d.bundles, exec)
			}
		}
	}
	if b, err := os.ReadFile(dpkgList); err == nil && strings.Contains(string(b), "smithy-shell") && !elsewhere() {
		d.stay(theApp+", which a .deb installed", "sudo apt remove smithy", true)
	}
	for _, p := range programs() {
		if filepath.Base(p.exe) == "smithy-shell" && !elsewhere() {
			d.pids = append(d.pids, p.pid)
		}
	}
	d.cache = []string{filepath.Join(xdg("XDG_CACHE_HOME", ".cache"), appID), handler()}
	d.data = []string{filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), appID), filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), appID)}
}

func (d *desktop) windows() {
	// The setup installs into %LOCALAPPDATA%\smithy, beside smithy's own versions.
	if u := filepath.Join(layout.DataDir(), "uninstall.exe"); len(existing([]string{u})) == 1 && !elsewhere() {
		d.bundles = append(d.bundles, u)
	}
	d.data = []string{filepath.Join(filepath.Dir(layout.DataDir()), appID)}
	if a := os.Getenv("APPDATA"); filepath.IsAbs(a) {
		d.data = append(d.data, filepath.Join(a, appID))
	}
}

// removeApp takes one of the bundles away: to the Trash on macOS, by its own uninstaller on Windows.
func removeApp(p string) error {
	switch {
	case system == "darwin":
		return trash(p)
	case system == "windows":
		return runNSIS(p)
	}
	return remove(p)
}

// trashJS asks Foundation for the Trash, as Finder does: a terminal may not be let into ~/.Trash, and an
// app on another disk goes to that disk's own.
const trashJS = `ObjC.import("Foundation"); function run(a) { var e = $(); if (!$.NSFileManager.defaultManager.trashItemAtURLResultingItemURLError($.NSURL.fileURLWithPath(a[0]), null, e)) throw new Error(e.localizedDescription.js) }`

// trash moves p to the person's Trash, under another name when one like it is there.
func trash(p string) error {
	if err := mayRemove(p); err != nil {
		return err
	}
	ext := filepath.Ext(p)
	name := strings.TrimSuffix(filepath.Base(p), ext)
	to := filepath.Join(layout.UserHome(), ".Trash", name+ext)
	if _, err := os.Lstat(to); err == nil {
		to = filepath.Join(filepath.Dir(to), name+" "+time.Now().Format("2006-01-02 15.04.05")+ext)
	}
	if elsewhere() {
		_ = os.MkdirAll(filepath.Dir(to), 0o700)
	}
	err := os.Rename(p, to)
	if err == nil || elsewhere() { // the system's Trash is the account's, not this HOME's
		return err
	}
	return systemTrash(p)
}

func systemTrash(p string) error {
	if out, err := exec.Command("/usr/bin/osascript", "-l", "JavaScript", "-e", trashJS, p).CombinedOutput(); err != nil { // #nosec G204 -- a fixed script
		return fmt.Errorf("%s (drag it to the Trash yourself)", strings.TrimSpace(string(out)))
	}
	return nil
}

// dropHandler takes the app's smithy:// entry out of the person's list of link programs.
func dropHandler() {
	for _, f := range []string{filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "mimeapps.list"), filepath.Join(filepath.Dir(handler()), "mimeapps.list")} {
		b, err := os.ReadFile(f)
		if err != nil || !strings.Contains(string(b), filepath.Base(handler())) {
			continue
		}
		var out []string
		more := false
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "x-scheme-handler/smithy=") && strings.Contains(l, filepath.Base(handler())) {
				continue
			}
			t := strings.TrimSpace(l)
			more = more || t != "" && !strings.HasPrefix(t, "[")
			out = append(out, l)
		}
		if !more {
			_ = remove(f) // only headings are left
			continue
		}
		if fi, err := os.Stat(f); err == nil {
			_ = os.WriteFile(f, []byte(strings.Join(out, "\n")), fi.Mode().Perm())
		}
	}
}
