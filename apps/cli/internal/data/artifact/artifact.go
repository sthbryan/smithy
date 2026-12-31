// Package artifact keeps the pages agents make for a person to look at, one folder each under
// ~/.smithy/artifacts, and serves them. A page is code an agent wrote: it runs in a browser sandbox
// with an origin of its own (ADR 0028).
package artifact

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/x/fsx"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// EnabledKey is the setting that turns artifacts on or off.
const EnabledKey = "artifacts.enabled"

// Limits of one artifact.
const (
	MaxFiles = 500
	MaxBytes = 50 << 20
	maxTitle = 120
)

const (
	metaFile = "artifact.json"
	filesDir = "files"
	index    = "index.html"
)

// ErrOff is what publishing says while the setting is off.
var ErrOff = errors.New("artifacts are off; the user turns them on with: smithy config set " + EnabledKey + " true")

// ErrNotFound is an id no artifact has.
var ErrNotFound = errors.New("no such artifact")

var idForm = regexp.MustCompile(`^[a-z2-7]{26}$`)

// types are the files an artifact may hold and what each is served as.
var types = map[string]string{
	".html": "text/html; charset=utf-8", ".htm": "text/html; charset=utf-8", ".css": "text/css; charset=utf-8",
	".js": "text/javascript; charset=utf-8", ".mjs": "text/javascript; charset=utf-8", ".json": "application/json",
	".map": "application/json", ".wasm": "application/wasm", ".svg": "image/svg+xml", ".png": "image/png",
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".avif": "image/avif",
	".ico": "image/x-icon", ".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf",
	".txt": "text/plain; charset=utf-8", ".md": "text/plain; charset=utf-8", ".csv": "text/csv; charset=utf-8",
	".mp4": "video/mp4", ".webm": "video/webm", ".mp3": "audio/mpeg", ".wav": "audio/wav",
}

// Enabled reads the setting from the user's own settings: a cloned repo cannot turn artifacts on.
func Enabled() bool {
	v, err := config.UserGet(EnabledKey, "true")
	return err == nil && v != "false"
}

// Dir is the folder that holds every artifact.
func Dir() string { return filepath.Join(layout.Home(), "artifacts") }

// Path is where the daemon serves id.
func Path(id string) string { return "/a/" + id + "/" }

// Page is what to publish: HTML, or Source (an .html file, or a folder with an index.html). ID
// publishes over an artifact that exists and keeps its link.
type Page struct {
	ID, Title, HTML, Source string
	Agent, Session, Folder  string
	// Tell, when set, says what happened to an artifact, so that the daemon shows it.
	Tell func(session string, e api.ArtifactEvent)
}

// The states of an artifact's event.
const (
	New     = "new"
	Changed = "changed"
	Removed = "removed"
)

func (p Page) tell(a api.Artifact, state string) {
	if p.Tell != nil {
		p.Tell(p.Session, api.ArtifactEvent{Artifact: a, State: state})
	}
}

// Publish saves p whole and only then puts it in place of what the id had. Skipped are the files of a
// Source folder that were left out: hidden ones, links and kinds a page has no use for.
func Publish(p Page) (a api.Artifact, skipped []string, err error) {
	if !Enabled() {
		return a, nil, ErrOff
	}
	if (p.HTML == "") == (p.Source == "") {
		return a, nil, errors.New("give either html or a path, one of the two")
	}
	now := time.Now().UTC()
	a = api.Artifact{ID: strings.ToLower(rand.Text()), Created: now}
	if p.ID != "" {
		if a, err = Get(p.ID); err != nil {
			return a, nil, fmt.Errorf("%w: %s (leave id out for a new one)", err, text.Clean(p.ID))
		}
	}
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return a, nil, err
	}
	tmp, err := os.MkdirTemp(Dir(), ".new-")
	if err != nil {
		return a, nil, err
	}
	defer os.RemoveAll(tmp)
	files := filepath.Join(tmp, filesDir)
	if err := os.Mkdir(files, 0o700); err != nil {
		return a, nil, err
	}
	if p.HTML != "" {
		a.Bytes = int64(len(p.HTML))
		if a.Bytes > MaxBytes {
			return a, nil, tooBig()
		}
		err = os.WriteFile(filepath.Join(files, index), []byte(p.HTML), 0o600)
	} else {
		a.Bytes, skipped, err = take(p.Source, files)
	}
	if err != nil {
		return a, nil, err
	}
	a.Title = text.Cut(firstOf(text.Clean(p.Title), titleOf(filepath.Join(files, index)), a.Title, "Untitled"), maxTitle)
	if p.Session != "" && p.Session != a.Session {
		a.Bot = "" // of the conversation that had it before
	}
	a.Agent, a.Session, a.Folder = firstOf(p.Agent, a.Agent), firstOf(p.Session, a.Session), firstOf(p.Folder, a.Folder)
	a.Updated, a.Path = now, Path(a.ID)
	b, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return a, nil, err
	}
	if err := os.WriteFile(filepath.Join(tmp, metaFile), b, 0o600); err != nil {
		return a, nil, err
	}
	if err := swap(tmp, filepath.Join(Dir(), a.ID)); err != nil {
		return a, skipped, err
	}
	state := New
	if p.ID != "" {
		state = Changed
	}
	p.tell(a, state)
	return a, skipped, nil
}

// swap puts the folder src at dst; what dst had comes back if that fails.
func swap(src, dst string) error {
	old := src + ".old"
	had := os.Rename(dst, old) == nil
	if err := os.Rename(src, dst); err != nil {
		if had {
			_ = os.Rename(old, dst)
		}
		return err
	}
	return os.RemoveAll(old)
}

func firstOf(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

func tooBig() error {
	return fmt.Errorf("too big: an artifact holds at most %d files and %d MB", MaxFiles, MaxBytes>>20)
}

// take copies source into dst. It reads through os.Root, so nothing outside the folder comes along.
func take(source, dst string) (total int64, skipped []string, err error) {
	st, err := os.Stat(source)
	if err != nil {
		return 0, nil, fmt.Errorf("cannot read %s", source)
	}
	if !st.IsDir() {
		if e := strings.ToLower(filepath.Ext(source)); e != ".html" && e != ".htm" || !st.Mode().IsRegular() {
			return 0, nil, errors.New("an artifact is an .html file or a folder with an index.html")
		}
		r, err := os.OpenRoot(filepath.Dir(source))
		if err != nil {
			return 0, nil, err
		}
		defer r.Close()
		n, err := copyOne(r, filepath.Base(source), filepath.Join(dst, index), MaxBytes)
		return n, nil, err
	}
	r, err := os.OpenRoot(source)
	if err != nil {
		return 0, nil, err
	}
	defer r.Close()
	if st, err := r.Stat(index); err != nil || !st.Mode().IsRegular() {
		return 0, nil, fmt.Errorf("%s has no index.html", source)
	}
	n := 0
	err = fs.WalkDir(r.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == "." {
			return err
		}
		hidden := strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules"
		if d.IsDir() {
			if hidden {
				skipped = append(skipped, p+"/")
				return fs.SkipDir
			}
			return nil
		}
		if _, ok := types[strings.ToLower(path.Ext(p))]; !ok || hidden || !d.Type().IsRegular() {
			skipped = append(skipped, p)
			return nil
		}
		if n++; n > MaxFiles {
			return tooBig()
		}
		to := filepath.Join(dst, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return err
		}
		c, err := copyOne(r, p, to, MaxBytes-total)
		total += c
		return err
	})
	return total, skipped, err
}

func copyOne(r *os.Root, name, to string, left int64) (int64, error) {
	in, err := r.Open(name)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, io.LimitReader(in, left+1))
	if err = errors.Join(err, out.Close()); err == nil && n > left {
		err = tooBig()
	}
	return n, err
}

var titleTag = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

func titleOf(file string) string {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 64<<10))
	m := titleTag.FindSubmatch(b)
	if m == nil {
		return ""
	}
	return text.Clean(html.UnescapeString(string(bytes.TrimSpace(m[1]))))
}

// Get is one artifact.
func Get(id string) (api.Artifact, error) {
	var a api.Artifact
	if !idForm.MatchString(id) {
		return a, ErrNotFound
	}
	b, err := os.ReadFile(filepath.Join(Dir(), id, metaFile))
	if err != nil || json.Unmarshal(b, &a) != nil {
		return a, ErrNotFound
	}
	a.ID, a.Path = id, Path(id)
	return a, nil
}

// List is every artifact, the last changed first.
func List() []api.Artifact {
	out := []api.Artifact{}
	es, _ := os.ReadDir(Dir())
	for _, e := range es {
		if a, err := Get(e.Name()); err == nil {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(a, b api.Artifact) int { return b.Updated.Compare(a.Updated) })
	return out
}

// KeepBots writes who made it in every artifact of the conversations in bots (a bot's name by session), which
// are about to be the only ones that knew.
func KeepBots(bots map[string]string) error {
	var errs []error
	for _, a := range List() {
		bot := bots[a.Session]
		if a.Session == "" || bot == "" || a.Bot == bot {
			continue
		}
		a.Bot = bot
		b, err := json.MarshalIndent(a, "", "  ")
		if err == nil {
			err = fsx.WriteAtomic(filepath.Join(Dir(), a.ID, metaFile), b, 0o600)
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// Remove deletes the artifact p.ID and its files.
func Remove(p Page) error {
	a, err := Get(p.ID)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(Dir(), p.ID)); err != nil {
		return err
	}
	// It is gone for every conversation, so the news belongs to none: it outlives them.
	p.Session = ""
	p.tell(a, Removed)
	return nil
}

var inLink = regexp.MustCompile(`(?:^|/a/|#/artifacts/)([a-z2-7]{26})/?$`)

// IDOf is the id s names: an id, or a link to its page or to where the web app opens it, whatever name
// this machine is reached by. "" is neither; whoever asks looks whether there is one with that id.
func IDOf(s string) string {
	if m := inLink.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}
