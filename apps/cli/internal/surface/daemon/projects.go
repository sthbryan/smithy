package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/x/fsx"
	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
)

var projMu sync.Mutex

func projectsFile() string { return filepath.Join(layout.Home(), "projects.json") }

// Projects reads this daemon's saved projects; a missing file is an empty list.
func Projects() ProjectList {
	projMu.Lock()
	defer projMu.Unlock()
	return loadProjects()
}

func loadProjects() ProjectList {
	var l ProjectList
	if b, err := os.ReadFile(projectsFile()); err == nil && json.Unmarshal(b, &l) != nil {
		l = ProjectList{}
	}
	if l.Projects == nil {
		l.Projects = []Project{}
	}
	return l
}

func saveProjects(l ProjectList) error {
	b, _ := json.MarshalIndent(l, "", "  ")
	f := projectsFile()
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		return err
	}
	tmp := f + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, f)
}

// AddProject saves dir as a project (once) and, with def, makes it the default.
func AddProject(dir string, def bool) (ProjectList, error) {
	d, err := cleanDir(dir)
	if err != nil {
		return ProjectList{}, err
	}
	projMu.Lock()
	defer projMu.Unlock()
	l := loadProjects()
	l.Hidden = slices.DeleteFunc(l.Hidden, func(h string) bool { return h == d })
	if !slices.ContainsFunc(l.Projects, func(p Project) bool { return p.Dir == d }) {
		l.Projects = append(l.Projects, Project{Dir: d, Name: filepath.Base(d)})
	}
	if def {
		l.Default = d
	}
	err = saveProjects(l)
	l.Added = d
	return l, err
}

// NewProject makes the folder name inside dir and saves it as a project. It makes one folder, never
// the ones above it, and never touches one that is there.
func NewProject(dir, name string, def bool) (ProjectList, error) {
	in, err := cleanDir(dir)
	if err != nil {
		return ProjectList{}, err
	}
	name = strings.TrimSpace(name)
	if why := badName(name); why != "" {
		return ProjectList{}, &api.FieldError{Field: "name", Msg: why}
	}
	d := filepath.Join(in, name)
	switch err := os.Mkdir(d, 0o755); {
	case errors.Is(err, os.ErrExist):
		if !fsx.IsDir(d) {
			return ProjectList{}, &api.FieldError{Field: "name", Msg: "There is a file named " + name + " here. Choose another name."}
		}
		if real, err := cleanDir(d); err == nil {
			d = real
		}
		return ProjectList{}, &api.FieldError{Field: "name", Msg: "There is already a folder named " + name + " here.", Dir: d}
	case errors.Is(err, os.ErrPermission):
		return ProjectList{}, &api.FieldError{Field: "name", Msg: "Smithy is not allowed to make a folder here. Choose another place."}
	case err != nil:
		return ProjectList{}, &api.FieldError{Field: "name", Msg: "The folder could not be made. Try another name or another place."}
	}
	firstCommit(d)
	return AddProject(d, def)
}

// maxName is the most letters a new folder's name has: 4 bytes each still fit a file system's 255.
const maxName = 60

// deviceName is what Windows keeps for devices, with any extension.
var deviceName = lazyre.Lazy(`(?i)^(con|prn|aux|nul|com[0-9¹²³]|lpt[0-9¹²³])\s*(\.|$)`)

// badName says why name cannot be a new folder's, on any system; "" when it can.
func badName(name string) string {
	switch {
	case name == "":
		return "Give the folder a name."
	case utf8.RuneCountInString(name) > maxName:
		return fmt.Sprintf("That name is too long: use %d letters at most.", maxName)
	case strings.HasPrefix(name, "."):
		return "A name cannot start with a dot."
	case strings.HasSuffix(name, "."):
		return "A name cannot end with a dot."
	case strings.ContainsAny(name, `/\:*?"<>|`):
		return `A name cannot have any of / \ : * ? " < > |`
	case strings.ContainsFunc(name, func(r rune) bool {
		return r == utf8.RuneError || unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp, unicode.Bidi_Control)
	}):
		return "That name has characters that do not show. Type it again."
	case deviceName.MatchString(name):
		return "Windows keeps that name for itself. Choose another."
	}
	return ""
}

// firstCommit gives the new folder d a git repository with an empty commit: what a session changed,
// the PR view and worktrees all compare with one. It is best effort: without git d is still a
// project, and inside a repository d is part of that one.
func firstCommit(d string) {
	if top := ProjectRoot(d); fsx.Exists(filepath.Join(top, ".git")) && !Wide(top) {
		return
	}
	set := []string{"-c", "commit.gpgsign=false", "-c", "core.hooksPath=" + os.DevNull}
	if _, err := runIn(d, "git", "config", "init.defaultBranch"); err != nil {
		set = append(set, "-c", "init.defaultBranch=main")
	}
	if _, err := runIn(d, "git", "config", "user.email"); err != nil {
		set = append(set, "-c", "user.name=smithy", "-c", "user.email=smithy@localhost")
	}
	if _, err := runIn(d, "git", append(set, "init", "-q")...); err == nil {
		_, _ = runIn(d, "git", append(set, "commit", "-q", "--allow-empty", "-m", "Start the project")...)
	}
}

// Wide reports whether dir is the home folder or one above it.
func Wide(dir string) bool {
	home := layout.UserHome()
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	return InProject(home, dir)
}

// RemoveProject forgets dir and hides it from the known projects until it is added or opened
// again; sessions already started there keep it, and no file is touched.
func RemoveProject(dir string) (ProjectList, error) {
	d := filepath.Clean(dir)
	if real, err := filepath.EvalSymlinks(d); err == nil {
		d = real
	}
	projMu.Lock()
	defer projMu.Unlock()
	l := loadProjects()
	l.Projects = slices.DeleteFunc(l.Projects, func(p Project) bool { return p.Dir == d })
	if l.Default == d {
		l.Default = ""
	}
	if !slices.Contains(l.Hidden, d) {
		l.Hidden = append(l.Hidden, d)
	}
	return l, saveProjects(l)
}

// unhide lists dir again when a local client opens it after it was removed.
func unhide(dir string) {
	projMu.Lock()
	defer projMu.Unlock()
	l := loadProjects()
	if !slices.Contains(l.Hidden, dir) {
		return
	}
	l.Hidden = slices.DeleteFunc(l.Hidden, func(h string) bool { return h == dir })
	_ = saveProjects(l)
}

// ListDirs is the file picker's view of dir on this machine ("" is the home folder).
func ListDirs(dir string) (DirList, error) {
	if dir == "" {
		dir = layout.UserHome()
	}
	d, err := cleanDir(dir)
	if err != nil {
		return DirList{}, err
	}
	es, err := os.ReadDir(d)
	if err != nil {
		return DirList{}, errors.New("dir: not readable")
	}
	l := DirList{Dir: d, Dirs: []string{}, Wide: Wide(d)}
	if p := filepath.Dir(d); p != d {
		l.Parent = p
	}
	for _, e := range es {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.IsDir() || (e.Type()&os.ModeSymlink != 0 && fsx.IsDir(filepath.Join(d, e.Name()))) {
			l.Dirs = append(l.Dirs, e.Name())
		}
	}
	sort.Strings(l.Dirs)
	return l, nil
}

// ProjectRoot is the project dir belongs to: its git root, or dir itself outside a repo.
func ProjectRoot(dir string) string {
	for d := filepath.Clean(dir); ; {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		up := filepath.Dir(d)
		if up == d {
			return filepath.Clean(dir)
		}
		d = up
	}
}

// ChildRepos is the git repos one level inside dir, sorted; at most 200 are read.
func ChildRepos(dir string) []string {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for i, e := range es {
		if i >= 200 {
			break
		}
		if strings.HasPrefix(e.Name(), ".") || !e.IsDir() {
			continue
		}
		c := filepath.Join(dir, e.Name())
		if _, err := os.Stat(filepath.Join(c, ".git")); err == nil {
			out = append(out, c)
		}
	}
	return out
}

// knownProjects is every project the daemon knows, last active first: the saved ones, the folders
// local clients opened, and the project roots of the sessions not archived; Hidden ones are left
// out. A known folder that is no repo but holds repos is a parent of the known projects inside it.
func knownProjects(saved ProjectList, folders []string, ss []Session) []Known {
	hidden := map[string]bool{}
	for _, h := range saved.Hidden {
		hidden[h] = true
	}
	by := map[string]*Known{}
	add := func(dir string) *Known {
		if hidden[dir] {
			return nil
		}
		k := by[dir]
		if k == nil {
			k = &Known{Dir: dir, Name: filepath.Base(dir)}
			by[dir] = k
		}
		return k
	}
	for _, p := range saved.Projects {
		if k := add(ProjectRoot(p.Dir)); k != nil {
			k.Saved = true
		}
	}
	for _, f := range folders {
		add(ProjectRoot(f))
	}
	for _, s := range ss {
		if s.Archived || s.Dir == "" {
			continue
		}
		if k := add(ProjectRoot(s.Dir)); k != nil {
			k.Sessions++
			if at := lastOf(s); at.After(k.Last) {
				k.Last = at
			}
		}
	}
	for _, k := range by {
		if _, err := os.Stat(filepath.Join(k.Dir, ".git")); err == nil {
			k.Git = true
		} else {
			k.Repos = ChildRepos(k.Dir)
		}
	}
	for _, k := range by {
		for _, p := range by {
			if len(p.Repos) > 0 && p != k && InProject(k.Dir, p.Dir) && (k.Parent == "" || len(p.Dir) > len(k.Parent)) {
				k.Parent = p.Dir
			}
		}
	}
	for _, k := range by {
		if k.Parent == "" {
			continue
		}
		p := by[k.Parent]
		p.Sessions += k.Sessions
		if k.Last.After(p.Last) {
			p.Last = k.Last
		}
	}
	out := make([]Known, 0, len(by))
	for _, k := range by {
		out = append(out, *k)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Last.Equal(out[j].Last) {
			return out[i].Last.After(out[j].Last)
		}
		return out[i].Dir < out[j].Dir
	})
	return out
}

func lastOf(s Session) time.Time {
	if s.Active.After(s.Updated) {
		return s.Active
	}
	return s.Updated
}

func (sv *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, sv.withKnown(Projects()))
}

// withKnown fills l.Known from l, the registered folders and the sessions.
func (sv *Server) withKnown(l ProjectList) ProjectList {
	sv.mu.Lock()
	ss := make([]Session, 0, len(sv.sessions))
	for _, x := range sv.sessions {
		ss = append(ss, x.s)
	}
	folders := make([]string, 0, len(sv.folders))
	for d := range sv.folders {
		folders = append(folders, d)
	}
	sv.mu.Unlock()
	l.Known = knownProjects(l, folders, ss)
	return l
}

func (sv *Server) addProject(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Dir     string `json:"dir"`
		In      string `json:"in"`  // instead of dir: where to make a folder,
		New     string `json:"new"` // and its name
		Default bool   `json:"default"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"dir\":…,\"default\":true|false}, or in and new instead of dir"})
		return
	}
	var l ProjectList
	var err error
	if req.In != "" {
		l, err = NewProject(req.In, req.New, req.Default)
	} else {
		l, err = AddProject(req.Dir, req.Default)
	}
	if fe := (*api.FieldError)(nil); errors.As(err, &fe) {
		code := 400
		if fe.Dir != "" {
			code = 409
		}
		writeJSON(w, code, fe)
		return
	}
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, sv.withKnown(l))
}

func (sv *Server) removeProject(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Dir string `json:"dir"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil || req.Dir == "" {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"dir\":…}"})
		return
	}
	l, err := RemoveProject(req.Dir)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "projects not saved"})
		return
	}
	sv.mu.Lock()
	for f := range sv.folders {
		if slices.Contains(l.Hidden, ProjectRoot(f)) {
			delete(sv.folders, f)
		}
	}
	sv.mu.Unlock()
	writeJSON(w, 200, sv.withKnown(l))
}

func (sv *Server) browse(w http.ResponseWriter, r *http.Request) {
	l, err := ListDirs(r.URL.Query().Get("dir"))
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, l)
}
