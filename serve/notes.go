// notes.go: the notes on the pages of a PDF, read and written from the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/revision"
)

// Notes is how the host reads and writes the notes on PDFs: the server keeps no
// reader of its own.
type Notes struct {
	// Read gives the notes of a PDF, as the app gets them, and why it takes no
	// others: signed, locked, password, broken, too_large; "" when it does.
	Read func(ctx context.Context, data []byte) (notes any, why string, err error)
	// Write is the PDF with change, as the app sends it, made: all of it, or an
	// error, with why when it is the PDF that takes none.
	Write func(ctx context.Context, data []byte, change json.RawMessage) (now []byte, why string, err error)
	// Copy gives write the place of the copy of a, a file the person sent in a
	// chat of project ("" none): the one there is, or a new one, that goes again
	// when write fails. It returns the copy as it is kept, the one there was
	// also when write fails. Nil, none is made.
	Copy func(ctx context.Context, a artifact.Artifact, project string, write func(path string) error) (artifact.Artifact, error)
}

// notesAnswer is what the app gets of a PDF's notes.
type notesAnswer struct {
	Version  string `json:"version"`
	Artifact string `json:"artifact,omitempty"` // the one written, in the answer to a change
	Can      *bool  `json:"can,omitempty"`
	Why      string `json:"why"`
	Notes    any    `json:"notes"`
}

// notedPDF is the PDF the path names, one sent too: its notes go in its copy.
func (s *Server) notedPDF(w http.ResponseWriter, r *http.Request) (artifact.Artifact, bool) {
	if s.cfg.Artifacts == nil || s.cfg.Notes == nil {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "this server reads no notes"))
		return artifact.Artifact{}, false
	}
	a, err := s.cfg.Artifacts.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		failure(w, artifactStatus(err), err)
		return a, false
	}
	if a.Kind != artifact.PDF {
		failure(w, http.StatusBadRequest, fail(ErrInput, "only a PDF has notes"))
		return a, false
	}
	return a, true
}

// pdfNotes answers the notes of a PDF, and whether it takes others.
func (s *Server) pdfNotes(w http.ResponseWriter, r *http.Request) {
	a, ok := s.notedPDF(w, r)
	if !ok {
		return
	}
	data, _, err := artifact.Read(a, maxShown)
	if errors.HasCode(err, artifact.ErrInput) {
		can := false
		respond(w, http.StatusOK, notesAnswer{Can: &can, Why: "too_large", Notes: []any{}})
		return
	}
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	notes, why, err := s.cfg.Notes.Read(r.Context(), data)
	if err != nil {
		failure(w, status(err), err)
		return
	}
	can := why == ""
	w.Header().Set("Cache-Control", "no-store")
	respond(w, http.StatusOK, notesAnswer{Version: viewTag(data), Can: &can, Why: why, Notes: notes})
}

// changeNotes adds, changes and takes off notes, all or none, over the version
// the app read (If-Match).
func (s *Server) changeNotes(w http.ResponseWriter, r *http.Request) {
	a, ok := s.notedPDF(w, r)
	if !ok {
		return
	}
	read, change, ok := notesChange(w, r)
	if !ok {
		return
	}
	release, ok := s.holdPDF(a.Path)
	if !ok {
		beingWritten(w)
		return
	}
	defer release()
	was, _, err := artifact.Read(a, maxShown)
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	if v := viewTag(was); v != read {
		changedMeanwhile(w, v)
		return
	}
	// begun, it goes on to its end (bounded): the app that left finds all of it or nothing
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), maxNotesWrite)
	defer cancel()
	now, notes, why, err := s.noted(ctx, was, change)
	if err != nil {
		refuseNotes(w, why, err)
		return
	}
	if a, err = s.keepNotes(ctx, a, was, now); err != nil {
		notKept(w, a, err)
		return
	}
	s.previews.again()
	respond(w, http.StatusOK, notesAnswer{Version: viewTag(now), Artifact: a.ID, Notes: notes})
}

// noted is the PDF was with the change made, and its notes: read before it is
// kept, as once written nothing is left to fail.
func (s *Server) noted(ctx context.Context, was []byte, change json.RawMessage) (now []byte, notes any, why string, err error) {
	if now, why, err = s.cfg.Notes.Write(ctx, was, change); err != nil {
		return nil, nil, why, err
	}
	notes, why, err = s.cfg.Notes.Read(ctx, now)
	if err == nil && why != "" {
		err = fail(ErrUnreadable, "the PDF with its notes cannot be read")
	}
	return now, notes, why, err
}

// notesChange is the change asked, and the version it is made over.
func notesChange(w http.ResponseWriter, r *http.Request) (over string, change json.RawMessage, ok bool) {
	if over = r.Header.Get("If-Match"); over == "" {
		failure(w, http.StatusPreconditionRequired, fail(ErrInput, "say the version written over (If-Match)"))
		return "", nil, false
	}
	ok = readJSONLimit(w, r, &change, maxNotesBody)
	return over, change, ok
}

// maxNotesBody bounds a change: what is drawn by hand is long.
const maxNotesBody = 8 << 20

// maxNotesWrite bounds a detached notes write once started.
const maxNotesWrite = 2 * time.Minute

// errWriting: another writes the file now.
const errWriting errors.ErrorCode = "SERVE_WRITING"

func beingWritten(w http.ResponseWriter) {
	failure(w, http.StatusLocked, fail(ErrBusy, "the PDF is being written: try again in a moment"))
}

// notKept answers that the PDF a was not written: for a file sent, a is the copy
// it had already, changed since, that the app goes on to.
func notKept(w http.ResponseWriter, a artifact.Artifact, err error) {
	switch {
	case errors.HasCode(err, errWriting):
		beingWritten(w)
	case errors.HasCode(err, ErrBusy):
		data, _, _ := artifact.Read(a, maxShown)
		respond(w, http.StatusConflict, struct {
			conflict
			Artifact string `json:"artifact"`
		}{conflict{errorInfo(err), viewTag(data)}, a.ID})
	default:
		failure(w, artifactStatus(err), err)
	}
}

func changedMeanwhile(w http.ResponseWriter, now string) {
	respond(w, http.StatusConflict, conflict{errorInfo(fail(ErrBusy, "the PDF changed since it was read")), now})
}

// refuseNotes answers a change not made: why, when it is for what the PDF is.
func refuseNotes(w http.ResponseWriter, why string, err error) {
	if why == "" {
		failure(w, status(err), err)
		return
	}
	respond(w, http.StatusUnprocessableEntity, struct {
		Error *ErrorInfo `json:"error"`
		Why   string     `json:"why"`
	}{errorInfo(fail(ErrInput, "no notes can be put on this PDF")), why})
}

// holdPDF keeps others off the file at path, the agent's edit_pdf too; false
// when one is writing it.
func (s *Server) holdPDF(path string) (func(), bool) {
	path = pathsec.Real(path)
	if s.cfg.Revisions == nil {
		return s.turns.TryHold(revision.KeyOf(path))
	}
	return s.cfg.Revisions.TryHold(revision.KeyOf(path))
}

// keepNotes writes now over the file of a, or of its copy when a was sent, and
// returns the one written.
func (s *Server) keepNotes(ctx context.Context, a artifact.Artifact, was, now []byte) (artifact.Artifact, error) {
	if !a.Sent {
		if err := writeOver(a.Path, was, now); err != nil {
			return a, err
		}
		s.rewritten(ctx, a, now)
		return a, nil
	}
	if s.cfg.Notes.Copy == nil {
		return a, fail(ErrInput, "a file sent stays as it was sent")
	}
	project, err := s.projectOf(ctx, a.Scope, "")
	if err != nil {
		return a, err
	}
	return s.cfg.Notes.Copy(ctx, a, project, func(path string) error {
		release, ok := s.holdPDF(path)
		if !ok {
			return fail(errWriting, "the PDF is being written")
		}
		defer release()
		return writeOver(path, was, now)
	})
}

// writeOver writes now at path, whole or not at all, where was still is.
func writeOver(path string, was, now []byte) error {
	there, _, err := artifact.Read(artifact.Artifact{Path: path}, maxShown)
	if err != nil {
		return err
	}
	if viewTag(there) != viewTag(was) {
		return fail(ErrBusy, "the PDF changed since it was read")
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return errors.Wrap(err, artifact.ErrIO, "cannot open the folder")
	}
	defer func() { _ = root.Close() }()
	info, err := root.Lstat(filepath.Base(path))
	if err != nil || !info.Mode().IsRegular() {
		if err != nil {
			return errors.Wrap(err, artifact.ErrIO, "cannot write the PDF")
		}
		return errors.New(artifact.ErrIO, "cannot write the PDF")
	}
	if err := atomicfile.WriteMode(root, filepath.Base(path), now, info.Mode().Perm()); err != nil {
		return errors.Wrap(err, artifact.ErrIO, "cannot write the PDF")
	}
	return nil
}
