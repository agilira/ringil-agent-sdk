// organized.go: what organize_files does, followed by the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"io/fs"
	"path/filepath"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/delegate"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/revision"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

const (
	organizeTool   = "organize_files"
	editImagesTool = "edit_images"
)

// organizedPaths are the paths a call of organize_files or edit_images names, and those of
// them something new goes to.
func organizedPaths(input json.RawMessage) (all, to []string) {
	var in struct {
		Changes []struct {
			Do   string `json:"do"`
			Path string `json:"path"`
			To   string `json:"to"`
		} `json:"changes"`
	}
	_ = json.Unmarshal(input, &in)
	for _, c := range in.Changes {
		all = append(all, c.Path)
		if c.To != "" {
			all, to = append(all, c.To), append(to, c.To)
		}
		if c.Do == files.DoFolder {
			to = append(to, c.Path)
		}
	}
	return all, to
}

// organizing guards those two as the tools that write one file are, for
// each path it names: no other project's unasked, nothing loose in the
// works' folder.
type organizing struct {
	agent.Tool
	c *cli
}

func (o organizing) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	all, to := organizedPaths(input)
	for _, p := range all {
		if err := o.c.mayWriteIn(ctx, p); err != nil {
			return agent.ToolOutput{}, err
		}
	}
	if o.c.shop != nil {
		_, worker := delegate.Current(ctx)
		for _, p := range to {
			if _, loose := o.c.shop.folderOf(p); loose && !o.c.shop.has(p) {
				return agent.ToolOutput{}, o.c.shop.refuseLoose(worker)
			}
		}
	}
	return o.Tool.Call(ctx, input)
}

// organized has what the app keeps of the files follow what organize_files
// did (files.Config.Organized): the chats' files, the works, the projects'
// history, the copies of what was sent. It says how many of those shown moved.
func (c *cli) organized(ctx context.Context, done []files.Organized) string {
	for _, d := range done {
		c.markOrganized(d)
		if d.To != "" {
			c.madeHere(d.To)
		}
		if d.Do == files.DoCopy && c.sent != nil && c.sent.itemOf(d.From) == d.From {
			c.sent.madeOf(ctx, d.From, d.To)
			c.sent.keep(ctx, d.To)
		}
	}
	moved, shown := c.whereMoved(ctx, done)
	if len(moved) == 0 || !c.follow(context.WithoutCancel(ctx), moved, stylesTaken(done)) || shown == 0 { // the files are moved already
		return ""
	}
	return movedLine(shown)
}

// whereMoved are the files of the chats and the folders of the works that done
// moved, each new path by its old, and how many are shown in a chat.
func (c *cli) whereMoved(ctx context.Context, done []files.Organized) (moved map[string]string, shown int) {
	store, err := c.artifacts()
	if err != nil {
		return nil, 0
	}
	ctx = context.WithoutCancel(ctx)
	rows, err := store.List(ctx, "")
	if err != nil {
		return nil, 0
	}
	works, err := store.Works(ctx)
	if err != nil {
		return nil, 0
	}
	moved = map[string]string{}
	for dir := range works.Folders() {
		if to := goneTo(dir, done); to != dir {
			moved[dir] = to
		}
	}
	for _, a := range rows {
		if to := goneTo(a.Path, done); to != a.Path && moved[a.Path] == "" {
			moved[a.Path] = to
			shown++
		}
	}
	pagesMoved(rows, done, moved)
	return moved, shown
}

// pagesMoved has in moved the pages that the PDFs of rows were printed from:
// one of the user's is in no chat.
func pagesMoved(rows []artifact.Artifact, done []files.Organized, moved map[string]string) {
	for _, a := range rows {
		if to := goneTo(a.PrintedFrom, done); a.PrintedFrom != "" && to != a.PrintedFrom {
			moved[a.PrintedFrom] = to
		}
	}
}

// goneTo is where path is after done, in its order.
func goneTo(path string, done []files.Organized) string {
	for _, d := range done {
		if d.Do != files.DoMove || !dirs.Within(path, d.From) {
			continue
		}
		if rel, err := filepath.Rel(d.From, path); err == nil {
			path = filepath.Join(d.To, rel)
		}
	}
	return path
}

// stylesTaken are the documents whose style done moved by itself: it is
// where it was put.
func stylesTaken(done []files.Organized) map[string]bool {
	out := map[string]bool{}
	for _, d := range done {
		if d.Do != files.DoMove && d.Do != files.DoTrash {
			continue
		}
		if doc := revision.DocumentOf(d.From); doc != "" && doc != d.From {
			out[doc] = true
		}
	}
	return out
}

// markOrganized marks each file of a change for the project's history, where
// it was and where it is.
func (c *cli) markOrganized(d files.Organized) {
	if c.projectWork == nil {
		return
	}
	c.projectWork.mark(d.From)
	if d.To == "" {
		return
	}
	n := 0
	_ = filepath.WalkDir(d.To, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // what cannot be read is not kept in the history
		}
		if n++; n > maxListed {
			return fs.SkipAll
		}
		if e.IsDir() {
			return nil
		}
		c.projectWork.mark(p)
		if rel, err := filepath.Rel(d.To, p); err == nil && d.Do == files.DoMove && rel != "." {
			c.projectWork.mark(filepath.Join(d.From, rel))
		}
		return nil
	})
}

// toTrash moves a file to the computer's trash for organize_files; nil on a
// server, that has none.
func (c *cli) toTrash() func(string) error {
	if c.trash == nil {
		return nil
	}
	return func(path string) error { return c.trash(pathsec.Real(path)) }
}
