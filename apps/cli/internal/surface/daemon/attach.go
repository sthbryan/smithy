package daemon

import (
	"cmp"
	"context"
	"fmt"
	neturl "net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/artifact"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// This file is what a person or the conversation's own agent attaches to a session by hand. It is kept as
// one more ref of the session's links (links.go), so it lives and goes with the session.

const (
	// A ref is a URL, an issue id, artifact:<id> or file:<path under the session's folder>.
	artifactRef = "artifact:"
	fileRef     = "file:"

	artifactsMax = 50
	linkTitleMax = 120
)

var repoURLRe = lazyre.Lazy(`^https://(?:github\.com|gitlab\.com|bitbucket\.org)/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+?)(?:\.git)?/?$`)

// attachRef is the ref of what, as a person or an agent writes it: a link, an issue id, an artifact or a
// file. a is set for an artifact.
func attachRef(dir, what string) (ref string, a api.Artifact, err error) {
	what = strings.TrimSpace(what)
	if id := artifact.IDOf(strings.TrimPrefix(what, artifactRef)); id != "" {
		if a, err := artifact.Get(id); err == nil {
			return artifactRef + id, a, nil
		}
	}
	if strings.Contains(what, "://") {
		if !strings.HasPrefix(what, "https://") || !webURL(what) {
			return "", a, fmt.Errorf("%w: a link must be a whole https:// address", errBadRequest)
		}
		return what, a, nil
	}
	if id := strings.ToUpper(what); linear.IDRe.MatchString(id) || ghIssueRefRe.MatchString(id) {
		return id, a, nil
	}
	rel, ok := fileIn(dir, strings.TrimPrefix(what, fileRef))
	if !ok {
		return "", a, fmt.Errorf("%w: it must be an https link, an issue (TK-123, #12), an artifact or a file in this conversation's folder", errBadRequest)
	}
	return fileRef + rel, a, nil
}

// fileIn is p as a slash path under dir, when it is a file there. os.Root keeps a link in the folder from
// leading out of it.
func fileIn(dir, p string) (string, bool) {
	if filepath.IsAbs(p) {
		p = under(dir, p)
	}
	rel, err := localPath(p)
	if err != nil || !validFile(filepath.ToSlash(rel)) {
		return "", false
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", false
	}
	defer root.Close()
	st, err := root.Stat(rel)
	return filepath.ToSlash(rel), err == nil && st.Mode().IsRegular()
}

// under is the absolute path p from dir, whichever of the names of a linked folder it is written with.
func under(dir, p string) string {
	if at, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
		p = filepath.Join(at, filepath.Base(p))
	}
	if d, err := filepath.EvalSymlinks(dir); err == nil {
		dir = d
	}
	rel, err := filepath.Rel(dir, p)
	if err != nil {
		return p
	}
	return rel
}

// validFile reports whether p can be the path of a file ref: clean, local and one plain line.
func validFile(p string) bool {
	return p != "." && len(p) <= 1000 && path.Clean(p) == p && filepath.IsLocal(filepath.FromSlash(p)) && text.Clean(p) == p
}

// attach links what to session id under title ("" keeps the one it has) and returns its ref.
func (sv *Server) attach(id, what, title string) (string, error) {
	sv.mu.Lock()
	l := sv.sessions[id]
	if l == nil {
		sv.mu.Unlock()
		return "", errNoSession
	}
	dir := l.s.Dir
	sv.mu.Unlock()
	ref, a, err := attachRef(dir, what)
	if err != nil {
		return "", err
	}
	title = text.Cut(text.Clean(title), linkTitleMax)
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if l = sv.sessions[id]; l == nil {
		return "", errNoSession
	}
	has := slices.Contains(l.s.Links, ref)
	if !has && len(l.s.Links) >= linksMax {
		return "", fmt.Errorf("%w: too many links on this session", errBadRequest)
	}
	if _, known := sv.artifacts[a.ID]; a.ID != "" && !known {
		sv.keepArtifactLocked("", api.ArtifactEvent{Artifact: a})
	}
	if !has || title != "" && title != l.titles[ref] || slices.Contains(l.hidden, ref) {
		if _, err := sv.appendLocked(KindSessionLink, id, sessionLink{ref, title}); err != nil {
			return "", err
		}
		l.link(ref, title)
	}
	sv.setLinksLocked(id, l, l.lastLinks(id))
	return ref, nil
}

// detach takes what off session id and returns its ref. It deletes nothing, and what was found by itself
// (the branch's pull request, an artifact made here) stays away.
func (sv *Server) detach(id, what string) (string, error) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	l := sv.sessions[id]
	if l == nil {
		return "", errNoSession
	}
	ref := l.refOf(what)
	if !validLinkRef(ref) {
		return "", fmt.Errorf("%w: ref must be a linked URL, an issue id, an artifact or a file", errBadRequest)
	}
	if _, err := sv.appendLocked(KindSessionUnlink, id, sessionLink{Ref: ref}); err != nil {
		return "", err
	}
	unlink(l, ref)
	sv.setLinksLocked(id, l, l.lastLinks(id))
	return ref, nil
}

// refOf is the ref what names. A file may be gone by now, so nothing here asks for it.
func (l *live) refOf(what string) string {
	what = strings.TrimSpace(what)
	if slices.Contains(l.s.Links, what) {
		return what
	}
	if id := artifact.IDOf(strings.TrimPrefix(what, artifactRef)); id != "" {
		return artifactRef + id
	}
	if ref := linkRef(what); validLinkRef(ref) {
		return ref
	}
	if filepath.IsAbs(what) {
		what = under(l.s.Dir, what)
	}
	return fileRef + path.Clean(filepath.ToSlash(strings.TrimPrefix(what, fileRef)))
}

// Attach is the MCP tool attach: the key is the conversation it acts on, so an agent reaches no other.
func (sv *Server) Attach(_ context.Context, key string, q api.AttachReq) (string, error) {
	sv.mu.Lock()
	l, err := sv.senderLocked(key)
	id := ""
	if err == nil {
		id = l.s.ID
	}
	sv.mu.Unlock()
	if err != nil {
		return "", err
	}
	if q.Remove {
		if _, err := sv.detach(id, q.What); err != nil {
			return "", err
		}
		return "Taken off this conversation.", nil
	}
	ref, err := sv.attach(id, q.What, q.Title)
	if err != nil {
		return "", err
	}
	if sv.Links != nil && online(ref) {
		sv.Links.soon(id) // its state is read on the next look, not while the agent waits
	}
	return "Attached. The person sees it in this conversation's Links.", nil
}

// Attach is the tool attach for an API session in the daemon itself.
func (l localTasker) Attach(ctx context.Context, q api.AttachReq) (string, error) {
	return l.sv.Attach(ctx, l.key, q)
}

// online reports whether ref is something to read from another service.
func online(ref string) bool {
	return !strings.HasPrefix(ref, artifactRef) && !strings.HasPrefix(ref, fileRef)
}

// withOwnLocked fills in what nobody has to be asked for: the artifacts, the files, the titles given by
// hand, and the attached links that are no pull request or issue or could not be read as one.
func (sv *Server) withOwnLocked(l *live, out SessionLinks) SessionLinks {
	out.PRs, out.Issues, out.URLs, out.Files = slices.Clone(out.PRs), slices.Clone(out.Issues), nil, nil
	for i, p := range out.PRs {
		out.PRs[i].Title = cmp.Or(l.titles[p.URL], p.Title)
	}
	for i, is := range out.Issues {
		out.Issues[i].Title = cmp.Or(l.titles[is.URL], l.titles[is.ID], is.Title)
	}
	ids := slices.Clone(l.artifacts)
	for _, ref := range l.s.Links {
		title := l.titles[ref]
		if id, ok := strings.CutPrefix(ref, artifactRef); ok {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		} else if p, ok := strings.CutPrefix(ref, fileRef); ok {
			out.Files = append(out.Files, LinkFile{Path: p, Ref: ref, Title: cmp.Or(title, path.Base(p))})
		} else if u, err := neturl.Parse(ref); err == nil && u.Host != "" && !l.shown(out, ref) {
			x := LinkURL{URL: ref, Host: u.Host, Title: strings.TrimSuffix(u.Host+u.Path, "/")}
			if m := repoURLRe.FindStringSubmatch(ref); m != nil {
				x.Kind, x.Title = "repo", m[1]
			}
			x.Title = cmp.Or(title, x.Title)
			out.URLs = append(out.URLs, x)
		}
	}
	out.Artifacts = sv.linkedArtifacts(l, slices.DeleteFunc(ids, func(id string) bool { return slices.Contains(l.hidden, artifactRef+id) }))
	return hide(out, l.hidden)
}

// shown reports whether the link u is in out as a pull request or an issue, or is an issue taken off by its id.
func (l *live) shown(out SessionLinks, u string) bool {
	id := ""
	if m := linearURLRe.FindStringSubmatch(u); m != nil {
		id = strings.ToUpper(m[1])
	}
	return slices.ContainsFunc(out.PRs, func(p ghx.PRLink) bool { return p.URL == u }) ||
		slices.ContainsFunc(out.Issues, func(i LinkIssue) bool { return i.URL == u || i.ID == id }) ||
		id != "" && slices.Contains(l.hidden, id)
}

// lastLinks is what was last read of the session's links.
func (l *live) lastLinks(id string) SessionLinks {
	if l.links != nil {
		return *l.links
	}
	return SessionLinks{Session: id, PRs: []ghx.PRLink{}, Issues: []LinkIssue{}}
}

// setLinksLocked keeps out, with what is the session's own, and pushes it when it changed.
func (sv *Server) setLinksLocked(id string, l *live, out SessionLinks) bool {
	out = sv.withOwnLocked(l, out)
	if l.links != nil && sameLinks(out, *l.links) {
		l.links.Checked = out.Checked
		return false
	}
	if _, err := sv.appendLocked(KindSessionLinks, id, out); err != nil {
		sv.log("links: " + err.Error())
	}
	l.links = &out
	return true
}
