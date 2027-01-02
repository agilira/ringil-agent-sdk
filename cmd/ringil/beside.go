// beside.go: a PDF made from one of the user's is put next to it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/delegate"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/pathsec"
)

// A PDF made from one the user has in a folder of theirs goes in that folder,
// where they look for it (Antonio, 31/12: the lighter copy of a leaflet went in
// a folder of Ringil's, and nobody said so). By code, before the call is
// approved: the person says yes to where the file really goes. A path the
// agent gives outside Ringil's folder is one the user named, and stays.

type beforeTool = func(context.Context, agent.ToolCall, agent.ToolSpec) (agent.ToolCall, error)

// besideTheirs turns edit_pdf's path to the folder of the user's PDF.
func (c *cli) besideTheirs(next beforeTool) beforeTool {
	return func(ctx context.Context, call agent.ToolCall, spec agent.ToolSpec) (agent.ToolCall, error) {
		if call.Name == "edit_pdf" {
			call.Input = c.toTheirs(ctx, c.fromMade(call.Input))
		}
		return next(ctx, call, spec)
	}
}

func (c *cli) toTheirs(ctx context.Context, input json.RawMessage) json.RawMessage {
	path, dir := c.theirs(input)
	if dir == "" {
		return input
	}
	if at := c.untilded(path); at != path {
		path, input = at, withPath(input, at)
	}
	if !dirs.Within(pathsec.Real(c.absPath(path)), c.shop.root) || c.modeNow(ctx) == agent.ModePlan || !takesFiles(dir) {
		return input
	}
	if filepath.IsAbs(path) || !filepath.IsLocal(path) {
		path = filepath.Base(path)
	}
	return withPath(input, c.notOver(input, filepath.Join(dir, path)))
}

// untilded is path with the home it starts from, when that is said "~".
func (c *cli) untilded(path string) string {
	rest, ok := strings.CutPrefix(filepath.ToSlash(path), "~/")
	if !ok || c.home == nil {
		return path
	}
	home, err := c.home()
	if err != nil || home == "" {
		return path
	}
	return filepath.Join(home, rest)
}

// placedPDFs are the PDFs a run put beside the user's: where they are, by
// the user's PDFs each comes from, and what each was given for the name the
// agent asked, when that was taken.
type placedPDFs struct {
	mu    sync.Mutex
	made  map[string]string
	given map[[2]string]string // by the name, and what it was made from
}

func (p *placedPDFs) keep(at string, from []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.made == nil {
		p.made = map[string]string{}
	}
	if p.made[at] == "" {
		p.made[at] = p.origin(from)
	}
}

// origin is the user's PDFs that from come from, also through others of the run,
// in any order. mu is held.
func (p *placedPDFs) origin(from []string) string {
	var out []string
	for _, f := range from {
		out = append(out, strings.Split(cmp.Or(p.made[f], f), "\x00")...)
	}
	slices.Sort(out)
	return strings.Join(slices.Compact(out), "\x00")
}

// called is the one of that name alone, "" for none or several.
func (p *placedPDFs) called(name string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	found := ""
	for at := range p.made {
		if filepath.Base(at) == name {
			if found != "" {
				return ""
			}
			found = at
		}
	}
	return found
}

// fromMade is input with the PDFs of this run that it starts from by their
// names alone as they are: the agent looks for them where it works.
func (c *cli) fromMade(input json.RawMessage) json.RawMessage {
	var in map[string]json.RawMessage
	var from []map[string]json.RawMessage
	if !c.movable() || json.Unmarshal(input, &in) != nil || json.Unmarshal(in["from"], &from) != nil {
		return input
	}
	turned := false
	for _, f := range from {
		if at := c.madeOf(f["path"]); at != "" {
			f["path"], _ = json.Marshal(at)
			turned = true
		}
	}
	if !turned {
		return input
	}
	in["from"], _ = json.Marshal(from)
	out, err := json.Marshal(in)
	if err != nil {
		return input
	}
	return out
}

// madeOf is the PDF of this run that path says by its name alone, "" for none.
func (c *cli) madeOf(path json.RawMessage) string {
	var name string
	if json.Unmarshal(path, &name) != nil || name == "" || filepath.Base(name) != name || there(c.absPath(name)) {
		return ""
	}
	return c.shop.pdfs.called(name)
}

// notOver is path, or a free name after it when a file is there that this run
// did not make, or made of another PDF: the agent named a new file, not that.
// Asked again it is the same one, and a PDF of this run is corrected where it is.
func (c *cli) notOver(input json.RawMessage, path string) string {
	from, at := c.fromPaths(input), pathsec.Real(path)
	p := &c.shop.pdfs
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(from) == 0 {
		return path
	}
	origin := p.origin(from)
	if before := p.before(at, origin, from); before != "" {
		return before
	}
	starts := slices.ContainsFunc(from, func(f string) bool { return f == at || sameFile(f, at) })
	if p.goesAt(at, origin, starts) || c.printsAgain(from, at) {
		return path
	}
	free := freeAfter(path)
	if free == "" {
		return path
	}
	if p.given == nil {
		p.given = map[[2]string]string{}
	}
	p.given[[2]string{at, origin}] = free
	return free
}

// before is what was given for at before, "" for nothing: of the same PDFs, or
// for the one that is now corrected by the name first asked. mu is held.
func (p *placedPDFs) before(at, origin string, from []string) string {
	if given := p.given[[2]string{at, origin}]; given != "" {
		return given
	}
	if len(from) != 1 {
		return ""
	}
	for asked, given := range p.given {
		if asked[0] == at && pathsec.Real(given) == from[0] {
			return given
		}
	}
	return ""
}

// goesAt: a PDF of that origin may be written at at; starts, it starts from the
// one there. mu is held.
func (p *placedPDFs) goesAt(at, origin string, starts bool) bool {
	if its, made := p.made[at]; made {
		return starts || its == origin
	}
	return !starts && !there(at)
}

// freeAfter is a name after path that no file has, "" for none.
func freeAfter(path string) string {
	ext := filepath.Ext(path)
	for i := 2; i <= maxSame; i++ {
		if free := strings.TrimSuffix(path, ext) + "-" + strconv.Itoa(i) + ext; !there(free) {
			return free
		}
	}
	return ""
}

// fromPaths are the PDFs edit_pdf's input starts from, where they are.
func (c *cli) fromPaths(input json.RawMessage) []string {
	var in struct {
		From []struct {
			Path string `json:"path"`
		} `json:"from"`
	}
	_ = json.Unmarshal(input, &in)
	out := make([]string, len(in.From))
	for i, f := range in.From {
		out[i] = pathsec.Real(c.absPath(f.Path))
	}
	return out
}

func sameFile(a, b string) bool {
	x, errA := os.Stat(a)
	y, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(x, y)
}

func withPath(input json.RawMessage, path string) json.RawMessage {
	var in map[string]json.RawMessage
	if json.Unmarshal(input, &in) != nil {
		return input
	}
	in["path"], _ = json.Marshal(path)
	turned, err := json.Marshal(in)
	if err != nil {
		return input
	}
	return turned
}

// theirs is the path edit_pdf's input writes, and the folder of the user's that
// the first PDF it starts from is in: "" when that is a work, was sent to the
// chat, or is in no folder of theirs.
func (c *cli) theirs(input json.RawMessage) (path, dir string) {
	var in struct {
		Path string `json:"path"`
		From []struct {
			Path string `json:"path"`
		} `json:"from"`
	}
	if !c.movable() || json.Unmarshal(input, &in) != nil || in.Path == "" || len(in.From) == 0 || in.From[0].Path == "" {
		return "", ""
	}
	named := c.absPath(in.From[0].Path)
	from, seen := pathsec.Real(named), pathsec.Real(filepath.Dir(named)) // of a link, where the user sees it
	if !there(from) || c.notTheirs(from, seen) {
		return in.Path, ""
	}
	return in.Path, seen
}

// notTheirs: one of paths is in a folder of Ringil's, was sent to the chat, or
// is of a moment.
func (c *cli) notTheirs(paths ...string) bool {
	ours := slices.Concat([]string{c.shop.root, os.TempDir(), c.inboxRoot}, c.sentFolders(), c.links, c.galleryFiles(), c.ownDirs())
	if c.dataDir != nil {
		if data, err := c.dataDir(); err == nil {
			ours = append(ours, data)
		}
	}
	return slices.ContainsFunc(ours, func(d string) bool {
		return d != "" && slices.ContainsFunc(paths, func(p string) bool { return dirs.Within(p, pathsec.Real(d)) })
	})
}

// takesFiles: a file can be made in dir, tried: a disk may be read-only.
func takesFiles(dir string) bool {
	f, err := os.CreateTemp(dir, ".ringil-*")
	if err != nil {
		return false
	}
	_ = f.Close()
	return os.Remove(f.Name()) == nil
}

// placed wraps edit_pdf: it says where the PDF made from one of the user's is,
// and leaves no work begun for it empty.
type placed struct {
	agent.Tool
	c *cli
}

func (p placed) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	path, dir := p.c.theirs(input) // before: a PDF that was a step to this one is gone after
	from := p.c.fromPaths(input)
	out, err := p.Tool.Call(ctx, input)
	if err != nil || dir == "" {
		return out, err
	}
	at := pathsec.Real(p.c.absPath(path))
	p.c.shop.pdfs.keep(at, from)
	if filepath.Dir(at) != dir {
		out.Content += "\nIt is not in the folder of the user's file: tell them where it is, " + said(at) + "."
	} else {
		out.Content += "\nIt is in the same folder as the user's file: tell them so, with its name."
	}
	if _, worker := delegate.Current(ctx); !worker && !dirs.Within(at, p.c.shop.root) {
		p.c.shop.leave()
	}
	return out, nil
}
