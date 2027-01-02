// printpage.go: the agent makes PDFs of the pages it writes
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"path/filepath"
	"slices"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/camera"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// pagePrinter prints pages for edit_pdf, with the window's browser; nil where
// there is none.
func (c *cli) pagePrinter() func(context.Context, string, []byte) (files.Printed, error) {
	if c.press == nil {
		return nil
	}
	return func(ctx context.Context, path string, data []byte) (files.Printed, error) {
		kind, _ := artifact.KindOf(path, "")
		if kind == artifact.Office {
			if err := c.drawable(filepath.Base(path), kind, len(data)); err != nil {
				return files.Printed{}, stderrors.New(plainly(err))
			}
		}
		file := c.toDraw(ctx, path, kind, data)
		out, err := camera.Print(ctx, c.press, c.officeFolder, file)
		if err != nil {
			return files.Printed{}, stderrors.New(plainly(err))
		}
		return files.Printed{PDF: out.PDF, Said: out.Said() + wrongFonts(file)}, nil
	}
}

// plainly is what err says, without its code.
func plainly(err error) string {
	if e, ok := stderrors.AsType[*errors.Error](err); ok {
		return e.Message
	}
	return err.Error()
}

// printedFrom is the page that the PDF at real was printed from, as the
// artifacts say; none of a page that this chat may not see.
func (c *cli) printedFrom(ctx context.Context, real string) (page string, reworked bool) {
	store, err := c.artifacts()
	if err != nil {
		return "", false
	}
	all, err := store.List(ctx, "")
	if err != nil {
		return "", false
	}
	at := slices.IndexFunc(all, func(a artifact.Artifact) bool { return a.Path == real && a.PrintedFrom != "" })
	if at < 0 || c.closed(all[at].PrintedFrom) != nil {
		return "", false
	}
	return all[at].PrintedFrom, all[at].Reworked
}

// keepOrigin has the artifacts remember the page that the PDF at path, just made
// by input, was printed from; was, from what its one PDF was, before.
func (c *cli) keepOrigin(ctx context.Context, input json.RawMessage, path, was string) {
	store, err := c.artifacts()
	if err != nil {
		return
	}
	page, reworked := was, true
	if one, changed := c.onlyFrom(input); one != "" && files.Prints(one) {
		page, reworked = one, changed
	}
	if err := store.Printed(context.WithoutCancel(ctx), pathsec.Real(path), page, reworked); err != nil && c.log != nil {
		c.log.Warn("the page of a PDF is not remembered", "error", err.Error())
	}
}

// originOf is the page that the one PDF input starts from was printed from.
func (c *cli) originOf(ctx context.Context, input json.RawMessage) string {
	one, _ := c.onlyFrom(input)
	if one == "" {
		return ""
	}
	page, _ := c.printedFrom(ctx, one)
	return page
}

// onlyFrom is the one file, whole, that edit_pdf's input starts from, where it
// is, "" for more or for a part; changed, with changes to make on it.
func (c *cli) onlyFrom(input json.RawMessage) (path string, changed bool) {
	var in struct {
		From []struct {
			Path  string `json:"path"`
			Pages string `json:"pages"`
		} `json:"from"`
		Changes []json.RawMessage `json:"changes"`
	}
	if json.Unmarshal(input, &in) != nil || len(in.From) != 1 || in.From[0].Pages != "" {
		return "", false
	}
	return pathsec.Real(c.absPath(in.From[0].Path)), len(in.Changes) > 0
}

// forWork: path is in the folder for what is not a result, of where the run
// works: a step of the agent's, not shown to the user (1/1/2027).
func (c *cli) forWork(path string) bool {
	start := c.startedIn()
	if start == "" {
		return false
	}
	rel, err := filepath.Rel(pathsec.Real(start), pathsec.Real(path))
	return err == nil && inWork(rel)
}

// printsAgain: from is the page that the PDF at at was printed from.
func (c *cli) printsAgain(from []string, at string) bool {
	if len(from) != 1 || !files.Prints(from[0]) {
		return false
	}
	page, reworked := c.printedFrom(context.Background(), at)
	return page == from[0] && !reworked
}
