// pdfnotes.go: the notes the person puts on PDFs from the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	stderrors "errors"
	"slices"
	"strconv"
	"time"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/pdf"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// pdfNotes is serve's Config.Notes.
func (c *cli) pdfNotes(ctx *orpheus.Context) *serve.Notes {
	return &serve.Notes{Read: readNotes, Write: writeNotes,
		Copy: func(run context.Context, a artifact.Artifact, project string, write func(string) error) (artifact.Artifact, error) {
			r := c.forRun()
			defer r.shutdown()
			r.runConversation, r.project = a.Scope, project
			return r.noteCopy(ctx, artifact.WithScope(run, a.Scope), a, write)
		}}
}

func readNotes(ctx context.Context, data []byte) (any, string, error) {
	all, why, err := pdf.Notes(ctx, bytes.NewReader(data), int64(len(data)))
	if all == nil {
		all = []pdf.Note{}
	}
	return all, why, err
}

func writeNotes(ctx context.Context, data []byte, change json.RawMessage) ([]byte, string, error) {
	var c pdf.NotesChange
	dec := json.NewDecoder(bytes.NewReader(change))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, "", badNotes("the body is not one JSON object of the expected fields")
	}
	r, err := pdf.Annotate(ctx, bytes.NewReader(data), int64(len(data)), c)
	if err != nil {
		why := pdf.WhyNot(err, int64(len(data)))
		var said *errors.Error
		if why == "" && stderrors.As(err, &said) {
			err = badNotes(said.Message)
		}
		return nil, why, err
	}
	return files.KeepMade(data, r.Data), "", nil
}

func badNotes(message string) error {
	return errors.New(serve.ErrInput, message).WithUserMessage(message)
}

// noteCopy has write change the copy of a, a PDF the person sent, by the rule
// the agent's changes follow (sentCopies): c is a run's of its own, on the
// chat and the project of a.
func (c *cli) noteCopy(ctx *orpheus.Context, run context.Context, a artifact.Artifact, write func(string) error) (artifact.Artifact, error) {
	if err := c.openForCopy(ctx); err != nil {
		return a, err
	}
	in := c.sentFolders()
	if len(in) == 0 {
		return a, badNotes("this server keeps no files sent")
	}
	s := &sentCopies{c: c, folder: pathsec.Real(in[0]), at: map[string]*sentCopy{}, byPerson: true}
	c.sent = s
	real := pathsec.Real(a.Path)
	item := s.itemOf(real)
	if item == "" {
		return a, badNotes("the file is not where it was sent")
	}
	to, made, err := s.take(run, item, real)
	if err != nil {
		return a, err
	}
	changed := false
	defer func() { s.done(item, made, changed) }()
	if err := write(to); err != nil {
		return c.keptAt(run, to, a), err
	}
	changed = true
	if c.projectWork != nil {
		c.projectWork.mark(to)
	}
	c.followFile(run, to)
	s.keep(run, to)
	kept := c.keptAt(run, to, artifact.Artifact{})
	if kept.ID == "" {
		return a, badNotes("the copy was written, but not kept: " + to)
	}
	return kept, nil
}

// openForCopy gives c the files of its chat, as its agent has them.
func (c *cli) openForCopy(ctx *orpheus.Context) error {
	if err := c.checkRunProject(); err != nil {
		return err
	}
	dirs, err := c.workspaceDirs(ctx)
	if err != nil {
		return err
	}
	c.openShop(ctx, dirs)
	c.ws, err = files.New(files.Config{Dirs: dirs, Kept: c.sentFolders(), Own: c.ownDirs(), Exclude: c.excluded(), Protected: protectedPatterns, Movable: c.movable()})
	if err != nil {
		return err
	}
	c.bindShop(c.ws)
	return nil
}

// keptAt is the chat's artifact at path, or none.
func (c *cli) keptAt(ctx context.Context, path string, none artifact.Artifact) artifact.Artifact {
	scope, _ := artifact.ScopeOf(ctx)
	store, err := c.artifacts()
	if err != nil {
		return none
	}
	all, _ := store.List(ctx, scope)
	if i := slices.IndexFunc(all, func(a artifact.Artifact) bool { return a.Path == path }); i >= 0 {
		return all[i]
	}
	return none
}

// notesLook bounds how long a turn waits to know that an open PDF has notes.
const notesLook = 5 * time.Second

// notesMarked says how many notes the PDF open beside the chat has, "" for none.
func notesMarked(ctx context.Context, a artifact.Artifact) string {
	if a.Kind != artifact.PDF {
		return ""
	}
	f, err := artifact.Open(a)
	if err != nil {
		return ""
	}
	defer closeQuietly(f)
	info, err := f.Stat()
	if err != nil {
		return ""
	}
	ctx, done := context.WithTimeout(ctx, notesLook)
	defer done()
	all, _, err := pdf.Notes(ctx, f, info.Size())
	if ctx.Err() != nil {
		return " Notes may be marked on its pages: read_document says them."
	}
	if err != nil || len(all) == 0 {
		return ""
	}
	n := strconv.Itoa(len(all)) + " notes are marked on its pages (highlights, boxes, comments)"
	if len(all) == 1 {
		n = "One note is marked on its pages"
	}
	return " " + n + ": when the person speaks of what they marked, or noted, read it with read_document, that says each with its page, its words and its comment."
}
