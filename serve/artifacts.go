// artifacts.go: the files the agents made, for the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/trash"
)

// Artifact is a file an agent made, as the app lists it: where it was
// made and whether it is still there as it was (artifact.Present,
// Changed, Missing).
type Artifact struct {
	artifact.Artifact
	// ConversationTitle is the title of the conversation it was made in
	// (its Scope), "" without one.
	ConversationTitle string `json:"conversation_title,omitzero"`
	State             string `json:"state"`
	// Version is the file as it is now (artifact.VersionOf): a view reads
	// the file again when it changes.
	Version string `json:"version,omitzero"`
}

// Artifacts is a list of them, and whether this computer opens them
// (Config.Open): on one's own, the app opens a file and shows its
// folder; in a container it downloads it instead.
type Artifacts struct {
	Open      bool       `json:"open"`
	Artifacts []Artifact `json:"artifacts"`
}

// maxShown bounds a file the app shows or downloads.
const maxShown = 256 << 20

// pageCSP is a page's when the app shows it: a sandbox of no origin,
// running its own scripts and styles but reaching nothing, not even this
// server.
const (
	pageCSP = "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; media-src data: blob:; font-src data:"
	svgCSP  = "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:"
)

// ListArtifacts lists the artifacts of a conversation, every one's for
// "", the latest first.
func (s *Server) ListArtifacts(ctx context.Context, conversation string) (Artifacts, error) {
	out := Artifacts{Open: s.cfg.Open != nil, Artifacts: []Artifact{}}
	if s.cfg.Artifacts == nil {
		return out, nil
	}
	list, err := s.cfg.Artifacts.List(ctx, conversation)
	if err != nil {
		return out, err
	}
	titles := map[string]string{}
	if convs, err := s.Conversations(ctx); err == nil {
		for _, c := range convs {
			titles[c.ID] = c.Title
		}
	}
	for _, a := range list {
		out.Artifacts = append(out.Artifacts, Artifact{Artifact: a, ConversationTitle: titles[a.Scope], State: artifact.StateOf(a), Version: artifact.VersionOf(a)})
	}
	return out, nil
}

func (s *Server) allArtifacts(w http.ResponseWriter, r *http.Request) {
	list, err := s.ListArtifacts(r.Context(), "")
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	respond(w, http.StatusOK, list)
}

func (s *Server) conversationArtifacts(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.cfg.Store != nil && !s.exists(r.Context(), id) {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "no conversation "+id))
		return
	}
	list, err := s.ListArtifacts(r.Context(), id)
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	respond(w, http.StatusOK, list)
}

// anchored is the artifact the path names.
func (s *Server) anchored(w http.ResponseWriter, r *http.Request) (artifact.Artifact, bool) {
	if s.cfg.Artifacts == nil {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "the server keeps no artifacts"))
		return artifact.Artifact{}, false
	}
	a, err := s.cfg.Artifacts.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		failure(w, artifactStatus(err), err)
		return artifact.Artifact{}, false
	}
	return a, true
}

// artifactContent answers the file's bytes, never as a page of this
// origin: an image or a PDF as itself, a page (?view) in a sandbox of no
// origin, other text as plain text, anything else (or ?download) as a
// download.
func (s *Server) artifactContent(w http.ResponseWriter, r *http.Request) {
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	if artifact.Played(a.Kind) && (artifact.Inline(a.MediaType) || r.URL.Query().Has("download")) {
		s.playArtifact(w, r, a)
		return
	}
	data, changed, err := artifact.Read(a, maxShown)
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	h := w.Header()
	if changed {
		h.Set("X-Artifact-Changed", "1")
	}
	contentHeaders(h, a, r.URL.Query())
	data = s.withAssets(a, data, r.URL.Query())
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data) // #nosec G705 -- never a page of this origin: a sandbox CSP of no origin, nosniff
}

// playArtifact sends a video or a sound in the ranges the player asks,
// read from the file as it goes, never whole: a seek reads only its
// part. No modification time: the file may be rewritten in place, and a
// range of the old must not join one of the new.
func (s *Server) playArtifact(w http.ResponseWriter, r *http.Request, a artifact.Artifact) {
	f, changed, err := artifact.Open(a)
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	defer func() { _ = f.Close() }()
	h := w.Header()
	if changed {
		h.Set("X-Artifact-Changed", "1")
	}
	contentHeaders(h, a, r.URL.Query())
	http.ServeContent(w, r, "", time.Time{}, f)
}

// contentHeaders say how the browser takes a's bytes: never from a cache,
// as the file may be rewritten under the same address.
func contentHeaders(h http.Header, a artifact.Artifact, q url.Values) {
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	switch {
	case q.Has("download"):
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", `attachment; filename="`+downloadName(a.Path)+`"`)
	case artifact.Inline(a.MediaType): // an image, a video, a sound or a PDF: they run nothing of this origin
		h.Set("Content-Type", a.MediaType)
		if a.MediaType == "application/pdf" {
			h.Del("Content-Security-Policy") // the browser's viewer does not open in a sandbox; a PDF runs nothing of this origin
		}
	case q.Has("view") && viewHeaders(h, a.Kind):
	case artifact.Textual(a.Kind):
		h.Set("Content-Type", "text/plain; charset=utf-8")
	default:
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", `attachment; filename="`+downloadName(a.Path)+`"`)
	}
}

func viewHeaders(h http.Header, kind string) bool {
	switch kind {
	case artifact.HTML:
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", pageCSP)
		return true
	case artifact.SVG:
		h.Set("Content-Type", "image/svg+xml")
		h.Set("Content-Security-Policy", svgCSP)
		return true
	}
	return false
}

// openArtifact opens the file with the computer's own program, or its
// folder ({"folder": true}): only where the host opens files (Config.Open).
func (s *Server) openArtifact(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Open == nil {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "this server opens no files: download it"))
		return
	}
	var in struct {
		Folder bool `json:"folder"`
	}
	if !readOptionalJSON(w, r, &in, 1<<10) {
		return
	}
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	if artifact.StateOf(a) == artifact.Missing { // gone, or its path now leads elsewhere
		failure(w, http.StatusNotFound, fail(ErrNotFound, "the file is no longer there"))
		return
	}
	if err := s.cfg.Open(a.Path, in.Folder); err != nil {
		failure(w, http.StatusConflict, fail(ErrInput, err.Error()))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// forgetArtifact removes an artifact from the list, and its file with
// Config.Delete: only one still at its very path, a regular file through
// no link; one gone is only forgotten.
func (s *Server) forgetArtifact(w http.ResponseWriter, r *http.Request) {
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	del := s.cfg.Delete
	if r.URL.Query().Get("forever") == "true" && s.cfg.Erase != nil {
		del = s.cfg.Erase
	}
	if del != nil && artifact.StateOf(a) != artifact.Missing {
		if err := del(a.Path); err != nil {
			failure(w, http.StatusConflict, fail(s.deleteCode(err), err.Error()))
			return
		}
	}
	if err := s.cfg.Artifacts.Remove(r.Context(), a.ID); err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteCode is the code of a file's delete that failed: no trash (the
// app asks to delete it for good, when it can), cancelled by the person,
// else a plain failure.
func (s *Server) deleteCode(err error) errors.ErrorCode {
	switch {
	case errors.HasCode(err, trash.ErrNoTrash) && s.cfg.Erase != nil:
		return ErrNoTrash
	case errors.HasCode(err, trash.ErrCancelled):
		return ErrCancelled
	}
	return ErrInput
}

// renameArtifact gives the artifact a new title; its file keeps its name.
func (s *Server) renameArtifact(w http.ResponseWriter, r *http.Request) {
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	var in struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	renamed, err := s.cfg.Artifacts.Rename(r.Context(), a.ID, in.Title)
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	respond(w, http.StatusOK, renamed)
}

// downloadName is the file's name as a header carries it.
func downloadName(path string) string {
	name := path[strings.LastIndexAny(path, `/\`)+1:]
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == '"' || r == '\\' || r > 0x7e {
			return '_'
		}
		return r
	}, name)
}

func artifactStatus(err error) int {
	switch {
	case errors.HasCode(err, artifact.ErrNotFound), errors.HasCode(err, artifact.ErrMissing):
		return http.StatusNotFound
	case errors.HasCode(err, artifact.ErrInput):
		return http.StatusBadRequest
	}
	return status(err)
}
