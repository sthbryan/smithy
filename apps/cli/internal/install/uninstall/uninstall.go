// Package uninstall runs `smithy uninstall`: it lists everything smithy put on the machine, asks,
// and removes only that. The web's Settings > Uninstall draws the same plan and runs this command. The
// repo's uninstall.sh hands over to it, and removes the basics by itself where there is no smithy to run.
package uninstall

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/skills"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

const Usage = `usage: smithy uninstall [--yes] [--purge [--confirm-purge]] [--stop-serve]
  Lists what it would remove, with sizes, then asks (a terminal) or needs --yes:
  the installed versions and the smithy command (~/.local/share/smithy, ~/.local/bin/smithy), the
  desktop app (to the Trash on macOS) and its caches, a running daemon and its service, the skill folders
  ` + "`smithy skills install`" + ` wrote and the block ` + "`smithy setup block add`" + ` wrote, a downloaded
  cloudflared, smithy-* container images, and the PATH line install.sh or
  ` + "`smithy setup path add`" + ` added. ~/.smithy (bots, chats, keys, plans) and the desktop app's settings
  stay unless --purge, and then only after typing remove (or --confirm-purge without a terminal).
  --stop-serve also turns off the tailscale serve that sends your tailnet to smithy.
  What Homebrew, apt or an administrator installed is left to them: it says the command.
  Your projects, the coding agents and their logins are never touched.`

// Plan is what uninstall would remove.
type Plan struct {
	Items      []item // in the order they go
	Stays      []api.UninstallStay
	DaemonNote string // a recorded daemon pid that is not smithy's now: not signaled, and why
	Home       string // the smithy home, set with purge when it may go
	Refused    string // why purge keeps the smithy home (it does not look like smithy's)
	Serve      string // the address tailscale serve sends to smithy
	Blocked    string // why smithy cannot remove itself here
	Working    int
	Busy       bool

	app      *desktop
	manifest []string // the records of what was installed, which go with it
	empty    []string // folders to remove if they are left empty
}

// item is one line of the plan and how it goes.
type item struct {
	api.UninstallItem
	did string // what is said when it is done
	do  func() error
}

func (p *Plan) add(what, path string, yours bool, do func() error) {
	p.Items = append(p.Items, item{api.UninstallItem{What: what, Path: path, Size: size(path), Yours: yours}, "removed " + path, do})
}

// step adds something that is no folder: a program that runs, or a line in a file of the person's.
func (p *Plan) step(what, path, did string, do func() error) {
	p.Items = append(p.Items, item{api.UninstallItem{What: what, Path: path}, did, do})
}

// folder adds path, removed with what is in it.
func (p *Plan) folder(what, path string, yours bool) {
	p.add(what, path, yours, func() error { return remove(path) })
}

// HomeMarker marks a folder as smithy's home; install.sh writes it.
const HomeMarker = ".smithy-home"

// homeFiles are the names smithy itself keeps at the top of its home.
var homeFiles = map[string]bool{HomeMarker: true, "auth.json": true, "auth.key": true, "config.json": true, "kind": true, "installed-skills": true, "path-added": true,
	"accounts": true, "pool.json": true, "pool-state.json": true, "bin": true, "plans": true, "warden": true, "decisions": true, "proxy": true,
	"connect.json": true, "notify.json": true, "tasks-index.json": true, "telegram.offset": true, "tui.seen": true, "checkout": true,
	"tend": true, "loose": true, "auto": true, "skills": true, "apps.json": true, "artifacts": true, "bench": true, "bots": true,
	"cache": true, "pastes": true, "projects.json": true, "prompt.md": true, "servers.json": true, "sessions": true, "tasks": true,
	"tsnet": true, "update.log": true, "usage": true, "workflows": true, "memory": true, ".DS_Store": true}

// homePrefixes cover smithy's files that carry a suffix (db journals, rotated logs, locks).
var homePrefixes = []string{"smithy.db", "events", "daemon", "decide", "proxy", "telegram-"}

// ownHome reports whether dir is smithy's own home: it holds the marker or smithy's database, or at least
// one of smithy's key files and nothing smithy does not write. Else it says why.
func ownHome(dir string) (bool, string) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return false, err.Error()
	}
	key, odd := false, []string{}
	for _, e := range es {
		n := e.Name()
		if n == HomeMarker || n == "smithy.db" && isDatabase(filepath.Join(dir, n)) {
			return true, ""
		}
		switch n {
		case "auth.json", "config.json", "kind", "installed-skills", "smithy.db":
			key = true
		}
		known := homeFiles[n]
		for _, pre := range homePrefixes {
			known = known || strings.HasPrefix(n, pre)
		}
		if !known {
			odd = append(odd, n)
		}
	}
	if len(odd) > 0 {
		return false, "it holds files smithy did not write: " + strings.Join(odd, " ")
	}
	if !key {
		return false, "it holds none of smithy's files"
	}
	return true, ""
}

// isDatabase reports whether p is an SQLite file, as smithy.db is.
func isDatabase(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 15)
	_, err = io.ReadFull(f, b)
	return err == nil && string(b) == "SQLite format 3"
}

// copiedFrom reports whether bin is a regular file byte-identical to an installed version under data.
func copiedFrom(bin, data string) bool {
	fi, err := os.Lstat(bin)
	if err != nil || !fi.Mode().IsRegular() {
		return false
	}
	mine, err := os.ReadFile(bin)
	if err != nil {
		return false
	}
	vs, _ := filepath.Glob(filepath.Join(data, "versions", "*", filepath.Base(bin)))
	for _, v := range vs {
		if b, err := os.ReadFile(v); err == nil && bytes.Equal(b, mine) {
			return true
		}
	}
	return false
}

// Engine runs the container engine; tests replace it.
var Engine = func(e string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, e, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func inside(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != "." && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel)
}

func lines(file string) []string {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// commandDirs are Homebrew's folders of commands, for a PATH without them; tests empty it.
var commandDirs = []string{"/opt/homebrew/bin", "/usr/local/bin", "/home/linuxbrew/.linuxbrew/bin"}

// Gather builds the plan from the machine; engine is "" to skip the images.
func Gather(purge bool, engine string) Plan {
	var p Plan
	away := elsewhere()
	if s, ok := daemon.FindService(); ok && s.System && !away {
		p.Blocked = "smithy's daemon is a system service, which an administrator has to remove first: " + daemon.SystemServiceRemoval
	} else if ok && !s.System && (s.File != "" || !away) {
		p.step("The background service", s.File, "removed the background service", func() error {
			if s.File != "" {
				if err := mayRemove(s.File); err != nil {
					return err
				}
			}
			return s.Remove(!away)
		})
		if s.File != "" { // folders smithy may have been the first to need
			units := filepath.Dir(s.File)
			p.empty = append(p.empty, filepath.Join(units, "default.target.wants"), units)
			if runtime.GOOS == "linux" {
				p.empty = append(p.empty, filepath.Dir(units), filepath.Dir(filepath.Dir(units)))
			}
		}
	}
	p.daemon()
	if !away {
		p.Serve = daemon.TailscaleServed()
	}
	p.images(engine)
	p.desktop()
	p.programs()
	p.agents()
	for _, rc := range lines(layout.PathRecord()) {
		if b, err := os.ReadFile(rc); err == nil && hasLine(string(b), layout.PathMarker) {
			p.step("The PATH line in your terminal's startup file", rc, "removed the PATH line from "+rc, func() error { return dropPathLine(rc) })
			p.manifest = append(p.manifest, layout.PathRecord())
			p.empty = append(p.empty, filepath.Dir(rc))
		}
	}
	// What smithy can download again goes even when the rest of its home stays.
	tools := filepath.Join(layout.Home(), "bin")
	if dirExists(tools) {
		p.folder("The tools smithy downloaded for itself", tools, false)
	}
	if purge && p.home() {
		p.Items[len(p.Items)-1].Size -= size(tools)
	}
	p.appData(purge) // last: a page that shows the end of this may be in the app
	return p
}

func dirExists(p string) bool { fi, err := os.Stat(p); return err == nil && fi.IsDir() }

// daemon adds the running daemon and every other smithy that runs from the folders that go: left alone,
// they would write their files again.
func (p *Plan) daemon() {
	var pid int
	if i, err := daemon.ReadInfo(); err == nil && i != nil && auto.Alive(i.PID) {
		if !daemon.IdentifiedAsSmithy(i) {
			p.DaemonNote = fmt.Sprintf("smithy uninstall: pid %d in daemon.json is not the smithy daemon (the pid was reused by another program); not signaled", i.PID)
		} else {
			pid = i.PID
			p.Working, p.Busy = daemon.WorkOf(i)
			p.step(fmt.Sprintf("The running daemon (pid %d)", pid), "", fmt.Sprintf("stopped the daemon (pid %d)", pid), func() error {
				var said bytes.Buffer
				if daemon.Stop(&said) != 0 {
					return fmt.Errorf("%s", strings.TrimSpace(said.String()))
				}
				return nil
			})
		}
	}
	others := func() []int {
		return slices.DeleteFunc(running(func(exe string) bool {
			return inside(exe, layout.DataDir()) || inside(exe, realPath(layout.DataDir())) || exe == layout.Link() || exe == filepath.Join(layout.BinDir(), "smt")
		}), func(n int) bool { return n == pid || n == os.Getppid() })
	}
	if n := len(others()); n > 0 {
		p.step(fmt.Sprintf("Other running smithy programs (%d), such as an open terminal or an agent at work", n), "", "closed the other smithy programs", func() error {
			if !end(others()) {
				return fmt.Errorf("one did not close")
			}
			return nil
		})
	}
}

func (p *Plan) images(engine string) {
	if engine == "" || elsewhere() {
		return
	}
	out, err := Engine(engine, "image", "ls", "--format", "{{.Repository}}:{{.Tag}}")
	if err != nil {
		return
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "smithy-") {
			p.step("Container image", l, "removed image "+l, func() error { _, err := Engine(engine, "image", "rm", l); return err })
		}
	}
}

func (p *Plan) desktop() {
	d := findDesktop()
	p.app = &d
	p.Stays = append(p.Stays, d.stays...)
	for _, b := range d.bundles {
		p.add(theApp, b, false, func() error { return removeApp(b) })
		if system == "darwin" {
			p.Items[len(p.Items)-1].did = "moved " + b + " to the Trash"
		}
	}
}

// appData closes the desktop app and removes what it keeps outside its bundle.
func (p *Plan) appData(purge bool) {
	d := p.app
	if len(d.pids) > 0 {
		p.step("The open window of the desktop app", "", "closed the desktop app", d.close)
	}
	for _, f := range d.cache {
		p.folder("What the desktop app keeps to be faster", f, false)
	}
	if purge {
		for _, f := range d.data {
			p.folder("The desktop app's settings and the computers it paired with", f, true)
		}
	}
}

// programs adds the installed versions and the commands that lead to them.
func (p *Plan) programs() {
	data := layout.DataDir()
	if dirExists(data) {
		p.add("smithy's programs", data, false, func() error {
			if err := mayRemove(data); err != nil {
				return err
			}
			stepAside()
			return remove(data)
		})
	}
	command := func(path string) { p.folder("The command you type", path, false) }
	leads := func(l string) (link, ours bool) {
		t, err := os.Readlink(l)
		if err != nil {
			return false, false
		}
		if !filepath.IsAbs(t) {
			t = filepath.Join(layout.BinDir(), t)
		}
		return true, inside(t, data)
	}
	switch link, ours := leads(layout.Link()); {
	case link && ours:
		command(layout.Link())
	case link:
	case runtime.GOOS == "windows" && dirExists(layout.BinDir()) && filepath.Base(layout.BinDir()) == "smithy":
		command(layout.BinDir()) // Windows: %LOCALAPPDATA%\Programs\smithy is ours
	case copiedFrom(layout.Link(), data):
		command(layout.Link()) // a copy (not a link) of one of smithy's installed versions
	}
	// The smt shortcut and the desktop app's AppImage link, when they point into smithy's data.
	for _, n := range []string{"smt", "smithy-desktop"} {
		if _, ours := leads(filepath.Join(layout.BinDir(), n)); ours {
			command(filepath.Join(layout.BinDir(), n))
		}
	}
	p.empty = append(p.empty, layout.BinDir(), filepath.Dir(data), filepath.Dir(filepath.Dir(data)))
	if elsewhere() {
		return
	}
	for _, d := range append(filepath.SplitList(os.Getenv("PATH")), commandDirs...) {
		if layout.Homebrew(filepath.Join(d, layout.Exe())) != "" {
			p.Stays = append(p.Stays, api.UninstallStay{What: "The smithy command that Homebrew installed", How: "brew uninstall smithy-cli", Command: true})
			break
		}
	}
}

// agents adds what smithy gave the coding agents: its skills, and the block in their instructions.
func (p *Plan) agents() {
	for _, d := range lines(layout.SkillsManifest()) {
		fi, err := os.Lstat(d)
		rel, rerr := filepath.Rel(layout.UserHome(), d)
		if err != nil || !fi.IsDir() || rerr != nil || !strings.HasPrefix(rel, ".") || strings.HasPrefix(rel, "..") || filepath.Base(filepath.Dir(d)) != "skills" || !isKnown(filepath.Base(d)) {
			continue
		}
		if _, err := os.Stat(filepath.Join(d, "SKILL.md")); err == nil {
			p.folder("smithy's skills in your coding agents", d, false)
			p.manifest = append(p.manifest, layout.SkillsManifest())
			p.empty = append(p.empty, filepath.Dir(d))
		}
	}
	for _, f := range agents.BlockFiles() {
		p.step("smithy's note in your agents' instructions", f, "removed smithy's note from "+f, func() error {
			if err := mayRemove(f); err != nil {
				return err
			}
			return agents.DropBlock(f)
		})
	}
}

// home adds the smithy home; false when it is not there or does not look like smithy's.
func (p *Plan) home() bool {
	h := filepath.Clean(layout.Home())
	if !dirExists(h) {
		return false
	}
	if h == filepath.Clean(layout.UserHome()) || h == filepath.Dir(h) {
		p.Refused = "smithy uninstall: refusing to purge " + h + ": it is not a folder of smithy's own"
		return false
	}
	if ok, why := ownHome(h); !ok {
		p.Refused = "smithy uninstall: refusing to purge " + h + ": not smithy's home (" + why + "); remove it yourself if you mean to"
		return false
	}
	if dirExists(filepath.Join(h, "tsnet")) {
		p.Stays = append(p.Stays, api.UninstallStay{What: "smithy's own device in your tailnet", How: "Remove it in the Tailscale admin console, under Machines."})
	}
	p.Home = h
	p.folder("Your bots, chats, plans and keys", h, true)
	return true
}

func isKnown(name string) bool {
	for _, k := range skills.Known {
		if k == name {
			return true
		}
	}
	return false
}

func hasLine(text, line string) bool {
	for _, l := range strings.Split(text, "\n") {
		if l == line {
			return true
		}
	}
	return false
}

// Empty reports whether there is nothing to remove.
func (p Plan) Empty() bool { return len(p.Items) == 0 }

func size(p string) int64 {
	if p == "" {
		return 0
	}
	var n int64
	_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if i, e := d.Info(); e == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return n
}

func human(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1fG", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1fM", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%dK", (n+1023)/1024)
}

// List writes the plan, one line per item, with sizes.
func (p Plan) List(w io.Writer) {
	if p.Busy {
		what := "smithy is working"
		if p.Working > 0 {
			what = fmt.Sprintf("%d session(s) are working", p.Working)
		}
		fmt.Fprintln(w, "smithy uninstall: "+what+", and this stops them where they are")
	}
	fmt.Fprintln(w, "smithy uninstall: would remove")
	for _, x := range p.Items {
		switch {
		case x.Path == "":
			fmt.Fprintf(w, "  %-8s %s\n", "", x.What)
		case x.Size == 0:
			fmt.Fprintf(w, "  %-8s %s: %s\n", "", x.What, x.Path)
		default:
			fmt.Fprintf(w, "  %-8s %s\n", human(x.Size), x.Path)
		}
	}
	if p.Home != "" {
		fmt.Fprintf(w, "  %-8s %s holds: %s\n", "", p.Home, strings.Join(entries(p.Home), " "))
	}
	if p.Refused != "" {
		fmt.Fprintln(w, p.Refused)
	}
	if p.DaemonNote != "" {
		fmt.Fprintln(w, p.DaemonNote)
	}
	if len(p.Stays) > 0 {
		fmt.Fprintln(w, "smithy uninstall: not removed by smithy")
		p.stays(w)
	}
}

func (p Plan) stays(w io.Writer) {
	for _, s := range p.Stays {
		fmt.Fprintf(w, "  %s: %s\n", s.What, s.How)
	}
}

func entries(dir string) []string {
	es, _ := os.ReadDir(dir)
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

// lastWrites is how long programs that were closed may still write a file.
var lastWrites = time.Second

// Apply removes what the plan lists; it reports each step to w and returns the failures.
func (p Plan) Apply(w io.Writer) int {
	failed := 0
	say := func(f string, a ...any) { fmt.Fprintf(w, "smithy uninstall: "+f+"\n", a...) }
	for _, x := range p.Items {
		name := x.Path
		if name == "" {
			name = x.What
		}
		if err := x.do(); err != nil {
			failed++
			say("could not remove %s: %v", name, err)
		} else {
			say("%s", x.did)
		}
	}
	dropHandler()
	if failed == 0 {
		for _, m := range p.manifest {
			_ = remove(m)
		}
	}
	// A program that was ending may have written its last file after its folder went.
	if p.Home != "" {
		time.Sleep(lastWrites)
		if err := remove(p.Home); err != nil {
			say("could not remove %s: %v", p.Home, err)
			failed++
		}
	}
	prune(p.empty...)
	if p.Home == "" && dirExists(layout.Home()) {
		say("kept %s (bots, chats, keys, plans); --purge removes it", layout.Home())
	}
	return failed
}

// dropPathLine removes the marker line and the PATH line after it from rc.
func dropPathLine(rc string) error {
	if err := mayRemove(rc); err != nil {
		return err
	}
	b, err := os.ReadFile(rc)
	if err != nil {
		return err
	}
	var out []string
	ls := strings.Split(string(b), "\n")
	for i := 0; i < len(ls); i++ {
		if ls[i] == layout.PathMarker {
			if i+1 < len(ls) && (strings.HasPrefix(ls[i+1], "export PATH=") || strings.HasPrefix(ls[i+1], "fish_add_path ")) {
				i++
			}
			// The blank line before it came with it; one between two of the person's own lines may stay.
			if n := len(out); n > 0 && out[n-1] == "" && strings.TrimSpace(strings.Join(ls[i+1:], "")) == "" {
				out = out[:n-1]
			}
			continue
		}
		out = append(out, ls[i])
	}
	fi, err := os.Stat(rc)
	if err != nil {
		return err
	}
	text := strings.Join(out, "\n")
	if strings.TrimSpace(text) == "" && fi.Mode().IsRegular() {
		return remove(rc) // smithy's line was all it had
	}
	return os.WriteFile(rc, []byte(text), fi.Mode().Perm())
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func ask(in *bufio.Reader, w io.Writer, q string) string {
	fmt.Fprint(w, q)
	s, _ := in.ReadString('\n')
	return strings.TrimSpace(s)
}

// sure asks for the word that deletes home, which stands out from the sentence, and once more after a
// word that is not it. An empty answer is a no.
func sure(in *bufio.Reader, w io.Writer, home string) bool {
	word := `"remove"`
	if f, ok := w.(*os.File); ok && isTerminal(f) && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" {
		word = "\x1b[1;7m remove \x1b[0m"
	}
	fmt.Fprintf(w, "\nsmithy uninstall: %s holds your bots, chats, plans and keys. They cannot be brought back.\n", home)
	for range 2 {
		switch a := ask(in, w, fmt.Sprintf("Type %s and press Enter to delete them, or only Enter to keep them: ", word)); strings.ToLower(strings.Trim(a, `"'`)) {
		case "remove", "purge":
			return true
		case "":
			return false
		}
		fmt.Fprintln(w, "That is not the word.")
	}
	return false
}

// Main runs `smithy uninstall`.
func Main(args []string) int {
	return Run(args, os.Stdin, isTerminal(os.Stdin), os.Stderr, leftoverEngine())
}

// leftoverEngine is docker or podman when one is on PATH, to remove the smithy-* images; "" skips them.
func leftoverEngine() string {
	for _, e := range []string{"docker", "podman"} {
		if _, err := exec.LookPath(e); err == nil {
			return e
		}
	}
	return ""
}

// ForDaemon is the plan the web shows: everything, each thing the person may keep marked as theirs.
func ForDaemon() api.Uninstall {
	p := Gather(true, leftoverEngine())
	out := api.Uninstall{Items: []api.UninstallItem{}, Stays: append([]api.UninstallStay{}, p.Stays...), Home: layout.Home(), Serve: p.Serve,
		HomeKept: strings.TrimPrefix(p.Refused, "smithy uninstall: "), Refused: p.Blocked, Working: p.Working, Busy: p.Busy}
	for _, x := range p.Items {
		out.Items = append(out.Items, x.UninstallItem)
	}
	return out
}

// closeWait is how long the desktop app, which shows the end of it, may stay open when it is the one that
// asked.
const closeWait = time.Minute

const stopServe = "tailscale serve --https=443 off"

// Run is Main with its input, terminal check, output and container engine given.
func Run(args []string, stdin io.Reader, tty bool, w io.Writer, engine string) int {
	yes, purge, confirm, serve := false, false, false, false
	log := os.Getenv(daemon.UninstallLog) // the web's: a file it may remove
	for _, a := range args {
		switch a {
		case "--yes", "-y":
			yes = true
		case "--purge":
			purge = true
		case "--confirm-purge":
			confirm = true
		case "--stop-serve":
			serve = true
		case "-h", "--help":
			fmt.Fprintln(w, Usage)
			return 0
		default:
			fmt.Fprintln(w, Usage)
			return 2
		}
	}
	p := Gather(purge, engine)
	if p.Blocked != "" {
		fmt.Fprintln(w, "smithy uninstall: "+p.Blocked)
		return 1
	}
	if p.Empty() {
		if p.Refused != "" {
			fmt.Fprintln(w, p.Refused)
		}
		if p.DaemonNote != "" {
			fmt.Fprintln(w, p.DaemonNote)
		}
		fmt.Fprintln(w, "smithy uninstall: nothing to remove")
		p.stays(w)
		return 0
	}
	p.List(w)
	in := bufio.NewReader(stdin)
	if !yes {
		if !tty {
			fmt.Fprintln(w, "smithy uninstall: no terminal to ask; nothing removed. Re-run with --yes")
			return 1
		}
		switch strings.ToLower(ask(in, w, "smithy uninstall: remove all of the above? [y/N] ")) {
		case "y", "yes":
		default:
			fmt.Fprintln(w, "smithy uninstall: nothing removed")
			return 1
		}
	}
	if p.Home != "" && !confirm {
		keep := true
		if !tty {
			fmt.Fprintf(w, "smithy uninstall: keeping %s: --purge without a terminal also needs --confirm-purge\n", p.Home)
		} else if !sure(in, w, p.Home) {
			fmt.Fprintf(w, "smithy uninstall: keeping %s\n", p.Home)
		} else {
			keep = false
		}
		if keep {
			p = Gather(false, engine)
		}
	}
	if p.Serve != "" && !serve && tty {
		a := strings.ToLower(ask(in, w, fmt.Sprintf("smithy uninstall: tailscale serve still sends %s here; turn it off too? [y/N] ", p.Serve)))
		serve = a == "y" || a == "yes"
	}
	if log != "" {
		p.app.wait = closeWait
	}
	code := 0
	if p.Apply(w) > 0 {
		code = 1
	}
	switch {
	case p.Serve == "":
	case !serve:
		fmt.Fprintf(w, "smithy uninstall: tailscale serve still sends %s here; to turn it off: %s\n", p.Serve, stopServe)
	default:
		if err := daemon.StopTailscaleServe(); err != nil {
			fmt.Fprintf(w, "smithy uninstall: tailscale serve could not be turned off: %v\n", err)
			code = 1
		} else {
			fmt.Fprintln(w, "smithy uninstall: turned off tailscale serve")
		}
	}
	if len(p.Stays) > 0 {
		fmt.Fprintln(w, "smithy uninstall: left for you")
		p.stays(w)
	}
	if log != "" && code == 0 {
		_ = os.Remove(log)
	}
	return code
}
