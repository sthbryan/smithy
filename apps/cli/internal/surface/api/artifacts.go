package api

import "time"

// Artifact is a page an agent made and smithy keeps: a report, a mockup, a small app. Path is where
// the daemon serves it, relative to its own address; whoever has it can open the page.
type Artifact struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Agent   string    `json:"agent,omitempty"`
	Session string    `json:"session,omitempty"`
	Folder  string    `json:"folder,omitempty"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
	Bytes   int64     `json:"bytes"`
	Path    string    `json:"path"`
}

// ArtifactList is GET /v1/artifacts, the last changed first. On is the setting artifacts.enabled: off,
// nothing is served or published and what was saved stays.
type ArtifactList struct {
	On        bool       `json:"on"`
	Artifacts []Artifact `json:"artifacts"`
}
