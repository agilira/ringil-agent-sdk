// docsteps.go: the agent's writes over a document, steps of its turn
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/docstyle"
	"github.com/agilira/ringil-agent-sdk/fonts"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/revision"
)

// revisions is the shelf of the documents' steps, one for the process
// (forRun shares it, and revision.Open gives one per folder): the app's
// saves (serve) and the agent's writes take turns on it.
func (c *cli) revisions() (*revision.Shelf, error) {
	c.revisionsOnce.Do(func() {
		if c.revisionShelf != nil {
			return // the server's, given to the run (forRun)
		}
		base, err := c.configDir()
		if err != nil {
			c.revisionsErr = errors.Wrap(err, clierr.Usage, "no user config directory")
			return
		}
		c.revisionShelf, c.revisionsErr = revision.Open(filepath.Join(base, "ringil", "revisions"))
	})
	return c.revisionShelf, c.revisionsErr
}

// appRevisions is the shelf for serve: none (documents read only) when it
// cannot be opened, said in the log.
func (c *cli) appRevisions() *revision.Shelf {
	shelf, err := c.revisions()
	if err != nil {
		if c.log != nil {
			c.log.Warn("documents are read only", "error", err.Error())
		}
		return nil
	}
	return shelf
}

// asStep runs an agent's write of path: over a document (its text or its
// style) it waits for the app's save in progress, and the document as it
// leaves it is a step of the agent's turn (its run).
func (c *cli) asStep(ctx context.Context, path string, write func() (agent.ToolOutput, error)) (agent.ToolOutput, error) {
	doc := realDocument(revision.DocumentOf(path))
	shelf, err := c.revisions()
	if doc == "" || err != nil || !c.mayShow(ctx) {
		return write()
	}
	key := revision.KeyOf(doc)
	release := shelf.Hold(key)
	defer release()
	before, _ := revision.Read(doc) // nil: not there yet
	out, err := write()
	if err != nil {
		return out, err
	}
	if after, err := revision.Read(doc); err == nil && !maps.Equal(before, after) {
		by := revision.Author{By: revision.Agent, Run: agent.RunID(ctx)}
		if err := shelf.Record(key, by, before, after); err != nil && c.log != nil {
			c.log.Warn("the agent's step was not kept", "error", err.Error())
		}
	}
	return withStyleProblems(out, path), nil
}

// withStyleProblems adds to the agent's output the problems of the style
// it wrote (docstyle.Parse): the app lays the document out with the
// default until they are mended.
func withStyleProblems(out agent.ToolOutput, path string) agent.ToolOutput {
	if !strings.HasSuffix(path, ".style.json") {
		return out
	}
	f, err := os.Open(path) // #nosec G304 -- the path the agent just wrote, in its work
	if err != nil {
		return out
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, revision.MaxText+1))
	if err != nil || len(data) > revision.MaxText {
		return out // never read whole: the app refuses it too
	}
	if _, ps := docstyle.Parse(data); len(ps) > 0 {
		lines := make([]string, len(ps))
		for i, p := range ps {
			lines[i] = "- " + p.String()
		}
		out.Content += "\n\nThe style has problems, so the document is laid out with the default until they are fixed:\n" + strings.Join(lines, "\n")
	}
	return out
}

// realDocument is doc with its folder's links resolved, even when new
// directories along it are not yet on disk.
func realDocument(doc string) string {
	if doc == "" {
		return ""
	}
	return pathsec.Real(doc)
}

// appFonts keeps the Google Fonts' families the documents take, in the
// user's cache folder: fetched once, read from there after (18/12).
// Nil when there is no such folder: the picker lists the computer's.
func (c *cli) appFonts() *fonts.Cache {
	dir, err := os.UserCacheDir()
	if err != nil {
		if c.log != nil {
			c.log.Warn("Google Fonts are not offered", "error", err.Error())
		}
		return nil
	}
	return &fonts.Cache{Dir: filepath.Join(dir, "ringil", "fonts")}
}
