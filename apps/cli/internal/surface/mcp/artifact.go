package mcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/artifact"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// Publisher is the run that publishes: its folder, who it is, and how a path becomes a link ("" while
// no daemon runs).
type Publisher struct {
	Folder, Agent, Session string
	Link                   func(path string) string
	Tell                   func(session string, e api.ArtifactEvent)
}

// ArtifactTool publishes a page for the person to look at. A path is read only under the run's folder
// or the temp folder, so the tool shows nothing the run could not already read.
func ArtifactTool(who func() Publisher) Tool {
	return Tool{Name: "artifact", Description: "Show the person a page: a report, a chart, a mockup or a small app in HTML, served by smithy at a link. Use it when they ask for an artifact, or for a page to look at that is not part of the project. An artifact is this, never an HTML file left in the project. " +
		"Give html (one complete document) or path (an .html file, or a folder with an index.html). Then give them the link. To change it, publish again with its id: the link stays. " +
		"The page runs alone in a sandbox: scripts work and may come from an https CDN, but it has no localStorage or cookies and cannot fetch other sites, so put its data inside. " +
		"Read the skill pages before you write one (smithy skills pages prints its path): how to lay it out, and examples to start from. Without it: the heading says the answer, use only numbers you were given, " +
		"colours for light and dark (color-scheme: light dark), a viewport meta tag and nothing that scrolls sideways at 390 px, system fonts, no text under 13 px.",
		Schema: Object(map[string]any{
			"html":  Str("the whole document"),
			"path":  Str("an .html file or a folder with an index.html, in the working folder or the temp folder"),
			"title": Str("a short name; without it, the page's <title>"),
			"id":    Str("an artifact you published before, to change it"),
		}),
		Call: func(_ context.Context, a Args) (string, error) {
			w := who()
			p := artifact.Page{Agent: w.Agent, Session: w.Session, Folder: w.Folder, Tell: w.Tell}
			var err error
			if p.HTML, err = a.String("html", MaxRequest, false); err != nil {
				return "", err
			}
			for _, f := range []struct {
				to   *string
				name string
				max  int
			}{{&p.Source, "path", 1000}, {&p.Title, "title", 200}, {&p.ID, "id", 64}} {
				if *f.to, err = a.Line(f.name, f.max, false); err != nil {
					return "", err
				}
			}
			if p.Source != "" {
				if p.Source, err = readable(w.Folder, p.Source); err != nil {
					return "", err
				}
			}
			got, skipped, err := artifact.Publish(p)
			if err != nil {
				return "", err
			}
			out := fmt.Sprintf("published %q (id %s)\n", got.Title, got.ID)
			if u := w.Link(got.Path); u != "" {
				out += u + "\n"
			} else {
				out += "saved by smithy, so leave no copy in the project. The person sees it with: smithy artifact open " + got.ID + "\n"
			}
			if len(skipped) > 0 {
				out += fmt.Sprintf("left out %d: %s\n", len(skipped), strings.Join(skipped[:min(len(skipped), 10)], ", "))
			}
			return out, nil
		}}
}

// tempRoots are the folders a run may publish from besides its own.
var tempRoots = func() []string { return []string{os.TempDir(), "/tmp"} }

// readable is p with its links resolved, when it is under folder or a temp folder.
func readable(folder, p string) (string, error) {
	if !filepath.IsAbs(p) {
		p = filepath.Join(folder, p)
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", errors.New("cannot find that path")
	}
	for _, root := range append(tempRoots(), folder) {
		if r, err := filepath.EvalSymlinks(root); err == nil && root != "" {
			if rel, err := filepath.Rel(r, real); err == nil && filepath.IsLocal(rel) {
				return real, nil
			}
		}
	}
	return "", errors.New("path must be in the working folder or the temp folder")
}
