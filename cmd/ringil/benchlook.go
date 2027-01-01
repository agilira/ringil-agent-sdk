// benchlook.go: what commands made aside, looked at by the tools that read
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/pathsec"
)

// benchLook is a tool that reads a file by its path: one that is not in the
// user's folder, and is on the bench, is read there. A page drawn to check the
// work was made aside, and view_media did not find it: a model tried ten times
// (31/12).
type benchLook struct {
	agent.Tool
	c      *cli
	writes bool
}

// looksOnBench gives the tools that read a file the bench too.
func (c *cli) looksOnBench(tools []agent.Tool) []agent.Tool {
	out := slices.Clone(tools)
	for i, t := range out {
		switch t.Spec().Name {
		case "read_file", "read_document", viewMediaTool:
			out[i] = benchLook{Tool: t, c: c}
		}
	}
	return out
}

// worksOnBench gives the tools that write a text the bench's folder for what is
// no result: written in the user's, it stayed there.
func (c *cli) worksOnBench(tools []agent.Tool) []agent.Tool {
	out := slices.Clone(tools)
	for i, t := range out {
		switch t.Spec().Name {
		case "write_file", "edit_file":
			out[i] = benchLook{Tool: t, c: c, writes: true}
		case writeSheetTool:
			out[i] = benchRows{Tool: t, c: c}
		}
	}
	return out
}

// scrapAt is where on the bench goes a file the model writes at path, in the
// folder for what is no result; "" for any other, or with no bench at work.
func (c *cli) scrapAt(ctx context.Context, path string) string {
	start := pathsec.Real(c.terminalStart())
	rel, err := filepath.Rel(filepath.Join(start, workDir), pathsec.Real(c.absPath(path)))
	if err != nil || !filepath.IsLocal(rel) || rel == "." || exists(filepath.Join(start, workDir)) || !c.worksAside(ctx) {
		return ""
	}
	b, err := c.terminal.benchOf(ctx, c)
	if err != nil {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.root == nil || b.root.MkdirAll(filepath.Join(workDir, filepath.Dir(rel)), 0o700) != nil {
		return ""
	}
	return filepath.Join(b.dir, workDir, rel)
}

// worksAside: the terminal is open on the bench, or was: what is written for it
// after its end is no result either.
func (c *cli) worksAside(ctx context.Context) bool {
	if c.terminal == nil {
		return false
	}
	o := c.terminal.view(ctx, c)
	return o.over || o.open() && !o.inFolder()
}

func (b benchLook) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	var in map[string]json.RawMessage
	var path string
	if json.Unmarshal(input, &in) != nil || json.Unmarshal(in["path"], &path) != nil {
		return b.Tool.Call(ctx, input)
	}
	find := b.c.asideAt
	if b.writes {
		find = b.c.scrapAt
	}
	at := find(ctx, path)
	if at == "" {
		return b.Tool.Call(ctx, input)
	}
	in["path"], _ = json.Marshal(at)
	moved, err := json.Marshal(in)
	if err != nil {
		return b.Tool.Call(ctx, input)
	}
	out, err := b.Tool.Call(ctx, moved)
	out.Content = replacePath(out.Content, b.c.benchDir(ctx), pathsec.Real(b.c.terminalStart()))
	return out, err
}

// benchRows is write_sheet, that takes rows from the files of the bench too:
// what Python worked out goes in a workbook by our own library.
type benchRows struct {
	agent.Tool
	c *cli
}

const writeSheetTool = "write_sheet"

func (b benchRows) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	var in map[string]json.RawMessage
	var sheets []map[string]json.RawMessage
	if json.Unmarshal(input, &in) != nil || json.Unmarshal(in["sheets"], &sheets) != nil {
		return b.Tool.Call(ctx, input)
	}
	for _, s := range sheets {
		var path string
		if json.Unmarshal(s["rows_from"], &path) != nil {
			continue
		}
		if at := b.c.workedAt(ctx, path); at != "" {
			s["rows_from"], _ = json.Marshal(at)
		}
	}
	in["sheets"], _ = json.Marshal(sheets)
	moved, err := json.Marshal(in)
	if err != nil {
		return b.Tool.Call(ctx, input)
	}
	out, err := b.Tool.Call(ctx, moved)
	out.Content = replacePath(out.Content, b.c.benchDir(ctx), pathsec.Real(b.c.terminalStart()))
	return out, err
}

// workedAt is asideAt for what commands worked out: what they wrote under the
// name of a file of the user's, that stays as it was, is theirs.
func (c *cli) workedAt(ctx context.Context, path string) string {
	if at := c.asideAt(ctx, path); at != "" || c.terminal == nil {
		return at
	}
	at := pathsec.Real(c.absPath(path))
	rel, err := filepath.Rel(pathsec.Real(c.terminalStart()), at)
	b := c.terminal.view(ctx, c).bench
	if err != nil || b == nil || !filepath.IsLocal(rel) {
		return ""
	}
	b.mu.Lock()
	made := b.at[rel]
	b.mu.Unlock()
	if made == "" || made == at {
		return ""
	}
	return b.fileAt(rel)
}

// asideAt is where on the bench the file is that the model calls path; "" when
// the user's folder has one, or the bench none.
func (c *cli) asideAt(ctx context.Context, path string) string {
	if c.terminal == nil || path == "" {
		return ""
	}
	at := c.absPath(path)
	rel, err := filepath.Rel(pathsec.Real(c.terminalStart()), pathsec.Real(at))
	if err != nil || !filepath.IsLocal(rel) || exists(at) {
		return ""
	}
	if b := c.terminal.view(ctx, c).bench; b != nil {
		return b.fileAt(rel)
	}
	return ""
}

// fileAt is where the bench has the file rel, "" for none.
func (b *bench) fileAt(rel string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.root == nil {
		return ""
	}
	if info, err := b.root.Lstat(rel); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return filepath.Join(b.dir, rel)
}

// benchDir is the bench of the request; "" for none yet.
func (c *cli) benchDir(ctx context.Context) string {
	if c.terminal == nil {
		return ""
	}
	if o := c.terminal.view(ctx, c); o.bench != nil {
		return o.bench.dir
	}
	return ""
}

// isBench: dir is of the request's bench: Ringil's own copies, no one is asked.
func (c *cli) isBench(ctx context.Context, dir string) bool {
	bench := c.benchDir(ctx)
	return bench != "" && dirs.Within(pathsec.Real(dir), bench)
}
