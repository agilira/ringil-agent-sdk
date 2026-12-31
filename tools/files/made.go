// made.go: the files a run made, still as it left them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/pdf"
)

// madeFile is a file a run made: it may go on working on it in its place,
// where another's gets a second one beside it. Without, a document corrected
// four times left four files in the user's folder (31/12).
type madeFile struct {
	run  string
	info os.FileInfo
	pdf  bool // by edit_pdf
}

// madeNow records the file at real as the run of ctx leaves it.
func (w *workspace) madeNow(ctx context.Context, real string) {
	info, err := os.Lstat(real)
	if err != nil {
		return
	}
	os.SameFile(info, info) // Windows reads which file it is now, not once it has changed
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.made == nil {
		w.made = map[string]madeFile{}
	}
	w.made[real] = madeFile{run: agent.RootRunID(ctx), info: info}
}

// MadeHere implements [Workspace].
func (w *workspace) MadeHere(ctx context.Context, real string) bool {
	w.mu.Lock()
	m, ok := w.made[real]
	w.mu.Unlock()
	if !ok || m.run != agent.RootRunID(ctx) {
		return false
	}
	now, err := os.Lstat(real)
	return err == nil && asLeft(now, m.info)
}

// TakeBack implements [Workspace].
func (w *workspace) TakeBack(ctx context.Context, real string) bool {
	if !w.MadeHere(ctx, real) || os.Remove(real) != nil {
		return false
	}
	w.rebase(real, "")
	return true
}

// tookStep takes away the PDF that in was made from at real, when it was only a
// step to it: made by edit_pdf in this run, changed further whole, and not one
// the user named. Pages taken out first, and the logo put after, left two PDFs
// where one was asked for (31/12). It is what to tell the model, "" for none.
func (w *workspace) tookStep(ctx context.Context, in editPDFIn, real string) string {
	w.mu.Lock()
	if m, ok := w.made[real]; ok {
		m.pdf = true
		w.made[real] = m
	}
	w.mu.Unlock()
	if !in.whole() {
		return "" // a part of it: both may be wanted
	}
	step, name := w.stepOf(in.From[0].Path), filepath.Base(in.From[0].Path)
	if step == "" || step == real || named(agent.UserSaid(ctx), name) || !w.TakeBack(ctx, step) {
		return ""
	}
	if w.organized != nil {
		w.organized(ctx, []Organized{{Do: DoMove, From: step, To: real}}) // shown as this one, from now on
	}
	return "\n" + quoteName(name) + ", which it was made from, was a step to it, and was taken away: one file is left to the user. Only if they asked for that one too, make it again."
}

// whole: all the pages of one PDF go into the new one.
func (in editPDFIn) whole() bool {
	return len(in.From) == 1 && in.From[0].Pages == "" &&
		!slices.ContainsFunc(in.Changes, func(c pdf.Change) bool { return c.Action == "keep" || c.Action == "remove" })
}

// stepOf is the real path of the file at path, if edit_pdf made it; else "".
func (w *workspace) stepOf(path string) string {
	if !filepath.IsAbs(path) {
		path = filepath.Join(w.first(), path)
	}
	real := pathsec.Real(path)
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.made[real].pdf {
		return ""
	}
	return real
}

// named: said has the name of a file, with its ending or without.
func named(said []string, name string) bool {
	name = strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
	return slices.ContainsFunc(said, func(s string) bool { return strings.Contains(strings.ToLower(s), name) })
}
