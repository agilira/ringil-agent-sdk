// document.go: a document's text written from the app, and its steps
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"net/http"
	"path/filepath"
	"time"
	"unicode/utf8"

	goerrors "github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/revision"
)

// etag is a document's version as an HTTP entity tag: its text's
// digest (revision.Version), so that a save is over the very text read.
func etag(text string) string { return `"` + revision.Version(text) + `"` }

// document is the artifact the path names when it is a document this
// server writes: a markdown file, there as it was added (never through
// a link), with steps kept.
func (s *Server) document(w http.ResponseWriter, r *http.Request) (artifact.Artifact, bool) {
	if s.cfg.Revisions == nil {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "this server writes no documents"))
		return artifact.Artifact{}, false
	}
	a, ok := s.anchored(w, r)
	if !ok {
		return a, false
	}
	if a.Kind != artifact.Markdown {
		failure(w, http.StatusBadRequest, fail(ErrInput, "only a document's text is written here"))
		return a, false
	}
	if artifact.StateOf(a) == artifact.Missing {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "the document is not there"))
		return a, false
	}
	return a, true
}

// writeDocument saves a document's text from the app (its autosave):
// only over the version the app read (If-Match), so that what the agent
// or another program wrote meanwhile is never overwritten (409, with the
// version now); the save is a step of the person's.
func (s *Server) writeDocument(w http.ResponseWriter, r *http.Request) {
	a, ok := s.document(w, r)
	if !ok {
		return
	}
	read := r.Header.Get("If-Match")
	if read == "" {
		failure(w, http.StatusPreconditionRequired, fail(ErrInput, "say the version written over (If-Match)"))
		return
	}
	text, ok := documentText(w, r)
	if !ok {
		return
	}
	release, ok := s.holdDocument(w, a)
	if !ok {
		return
	}
	defer release()
	before, err := revision.Read(a.Path)
	if err != nil {
		failure(w, revisionStatus(err), err)
		return
	}
	if now := etag(before[filepath.Base(a.Path)]); read != now {
		respond(w, http.StatusConflict, conflict{errorInfo(fail(ErrBusy, "the document changed since it was read")), now})
		return
	}
	after := maps.Clone(before)
	after[filepath.Base(a.Path)] = text
	s.writeStep(w, r, a, revision.Author{By: revision.Person}, before, after)
}

// holdDocument holds the document a against another write (a save, a
// step walked, a rename): as it is still, at its place; renamed or
// deleted while this waited, it is gone (404: the app reads it again by
// its new ID; audit 19/12, a save after a rename failed as the disk's).
func (s *Server) holdDocument(w http.ResponseWriter, a artifact.Artifact) (func(), bool) {
	release := s.cfg.Revisions.Hold(revision.KeyOf(a.Path))
	if now, err := s.cfg.Artifacts.Get(context.Background(), a.ID); err != nil || now.Path != a.Path {
		release()
		failure(w, http.StatusNotFound, fail(ErrNotFound, "the document was moved or deleted meanwhile: read it again"))
		return nil, false
	}
	return release, true
}

// conflict answers a save over a version gone: the error and the version now.
type conflict struct {
	Error   *ErrorInfo `json:"error"`
	Version string     `json:"version"`
}

// documentText reads the body: UTF-8 text of at most revision.MaxText bytes.
func documentText(w http.ResponseWriter, r *http.Request) (string, bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, revision.MaxText))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		failure(w, http.StatusRequestEntityTooLarge, fail(ErrInput, "the document is too large"))
		return "", false
	case err != nil || !utf8.Valid(data):
		failure(w, http.StatusBadRequest, fail(ErrInput, "the document is not UTF-8 text"))
		return "", false
	}
	return string(data), true
}

// writeStep writes after over the document, keeps the step, and answers
// the version written.
func (s *Server) writeStep(w http.ResponseWriter, r *http.Request, a artifact.Artifact, by revision.Author, before, after revision.Files) {
	if s.applyStep(w, r, a, by, before, after) {
		respond(w, http.StatusOK, written{etag(after[filepath.Base(a.Path)])})
	}
}

// written answers a write: the version written.
type written struct {
	Version string `json:"version"`
}

// applyStep writes after over the document and keeps the step; false,
// the failure answered.
func (s *Server) applyStep(w http.ResponseWriter, r *http.Request, a artifact.Artifact, by revision.Author, before, after revision.Files) bool {
	if err := revision.Apply(a.Path, after); err != nil {
		failure(w, revisionStatus(err), err)
		return false
	}
	s.edited(r.Context(), a, after[filepath.Base(a.Path)])
	if err := s.cfg.Revisions.Record(revision.KeyOf(a.Path), by, before, after); err != nil {
		failure(w, revisionStatus(err), err)
		return false
	}
	return true
}

// edited says the document's text is now text: Ringil wrote it, so it is
// not "changed" (13/12), in any chat that shows it.
func (s *Server) edited(ctx context.Context, a artifact.Artifact, text string) {
	s.rewritten(ctx, a, []byte(text))
}

// rewritten is edited for a file of any kind, now of data.
func (s *Server) rewritten(ctx context.Context, a artifact.Artifact, data []byte) {
	bg := context.WithoutCancel(ctx)
	size, sum := int64(len(data)), sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	s.sameFile(bg, a, func(x artifact.Artifact) { _, _ = s.cfg.Artifacts.Edited(bg, x.ID, size, digest) })
	_, _ = s.cfg.Artifacts.Edited(bg, a.ID, size, digest)
}

// Step is one step of a document, as the app lists them.
type Step struct {
	By  string    `json:"by"`
	Run string    `json:"run,omitempty"`
	At  time.Time `json:"at"`
}

// documentSteps lists a document's steps, the one it is at, and whether
// Back and Forward have one to go to.
func (s *Server) documentSteps(w http.ResponseWriter, r *http.Request) {
	a, ok := s.document(w, r)
	if !ok {
		return
	}
	steps, at, err := s.cfg.Revisions.Steps(revision.KeyOf(a.Path))
	if err != nil {
		failure(w, revisionStatus(err), err)
		return
	}
	out := make([]Step, len(steps))
	for i, st := range steps {
		out[i] = Step{By: st.By, Run: st.Run, At: st.At}
	}
	back, forward, err := s.cfg.Revisions.Reach(revision.KeyOf(a.Path))
	if err != nil {
		failure(w, revisionStatus(err), err)
		return
	}
	respond(w, http.StatusOK, struct {
		At    int    `json:"at"`
		Steps []Step `json:"steps"`
		// Back, Forward: a step there that changes the document (the
		// bar's Undo and Redo)
		Back    bool `json:"back"`
		Forward bool `json:"forward"`
	}{at, out, back, forward})
}

// documentBack and documentForward walk the steps: the files of the step
// gone to are written over the document. Files changed since the last
// step (another program) are a step first, never lost.
func (s *Server) documentBack(w http.ResponseWriter, r *http.Request) {
	s.walkDocument(w, r, s.cfg.Revisions.Back)
}

func (s *Server) documentForward(w http.ResponseWriter, r *http.Request) {
	s.walkDocument(w, r, s.cfg.Revisions.Forward)
}

func (s *Server) walkDocument(w http.ResponseWriter, r *http.Request, walk func(string, func(revision.Step) error) (revision.Step, error)) {
	a, ok := s.document(w, r)
	if !ok {
		return
	}
	release, ok := s.holdDocument(w, a)
	if !ok {
		return
	}
	defer release()
	if err := s.keepOutside(a); err != nil {
		failure(w, revisionStatus(err), err)
		return
	}
	step, err := walk(revision.KeyOf(a.Path), func(st revision.Step) error {
		return revision.Apply(a.Path, st.Files)
	})
	if err != nil {
		failure(w, revisionStatus(err), err)
		return
	}
	s.edited(r.Context(), a, step.Files[filepath.Base(a.Path)])
	_, at, _ := s.cfg.Revisions.Steps(revision.KeyOf(a.Path))
	respond(w, http.StatusOK, struct {
		Version string `json:"version"`
		At      int    `json:"at"`
		By      string `json:"by"`
	}{etag(step.Files[filepath.Base(a.Path)]), at, step.By})
}

// keepOutside makes the files as they are a step when they are not as
// the step it is at left them.
func (s *Server) keepOutside(a artifact.Artifact) error {
	now, err := revision.Read(a.Path)
	if err != nil {
		return err
	}
	steps, at, err := s.cfg.Revisions.Steps(revision.KeyOf(a.Path))
	if err != nil {
		return err
	}
	if at >= 0 && at < len(steps) && maps.Equal(steps[at].Files, now) {
		return nil
	}
	return s.cfg.Revisions.Record(revision.KeyOf(a.Path), revision.Author{By: revision.Outside}, nil, now)
}

func revisionStatus(err error) int {
	switch {
	case goerrors.HasCode(err, revision.ErrNone):
		return http.StatusConflict
	case goerrors.HasCode(err, revision.ErrInput):
		return http.StatusBadRequest
	}
	return status(err)
}

// checkOpen: what a run is told open is an artifact this server keeps,
// there, of any kind; its tabs a few IDs (the host tells the ones it
// finds, S3).
func (s *Server) checkOpen(o Open) error {
	switch {
	case o.Artifact == "" && (o.Canvas || len(o.Tabs) > 0):
		return fail(ErrInput, "tabs or a Canvas open with no artifact shown")
	case o.Artifact == "":
		return nil
	case len(o.Tabs) > maxOpenTabs:
		return fail(ErrInput, "too many tabs open")
	case s.cfg.Artifacts == nil:
		return fail(ErrInput, "this server keeps no artifacts")
	}
	a, err := s.cfg.Artifacts.Get(context.Background(), o.Artifact)
	if err != nil || artifact.StateOf(a) == artifact.Missing {
		return fail(ErrInput, "no such artifact open")
	}
	return s.checkTabs(a, o.Tabs)
}

// checkTabs: the tabs open beside a are of its scope (one not kept is
// left to the host, which skips it).
func (s *Server) checkTabs(a artifact.Artifact, tabs []string) error {
	for _, id := range tabs {
		if id == "" || id == a.ID {
			continue
		}
		t, err := s.cfg.Artifacts.Get(context.Background(), id)
		if err == nil && t.Scope != a.Scope {
			return fail(ErrInput, "open tab belongs to another scope")
		}
	}
	return nil
}

// forgetRevisions drops a deleted document's step book so deleted
// documents do not leave orphan history behind.
func (s *Server) forgetRevisions(a artifact.Artifact) {
	if s.cfg.Revisions != nil && a.Kind == artifact.Markdown {
		_ = s.cfg.Revisions.Forget(revision.KeyOf(a.Path))
	}
}
