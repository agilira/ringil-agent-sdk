// bashshow.go: the new files a bash command makes, shown in the chat
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"io/fs"
	"mime"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

const (
	// maxListed bounds a work folder's listing, folders and links
	// counted: past it the folder is too big to look in, for the run.
	maxListed = 5000
	// maxListDepth bounds how deep the listing goes.
	maxListDepth = 6
	// maxNewAtOnce: a command that makes more new files (a build, an
	// install, a clone, an archive unpacked) shows none.
	maxNewAtOnce = 20
	// maxShownAtOnce bounds the files one command shows.
	maxShownAtOnce = 10
)

// unlistedDirs are folders never listed: a repository's, Ringil's, what
// tools install.
var unlistedDirs = map[string]bool{".git": true, ".ringil": true, "node_modules": true, "__pycache__": true, "vendor": true}

// shownKinds are the kinds of artifact a command's new file is shown as:
// documents, pages, images and media; never code nor an unknown file.
var shownKinds = map[string]bool{
	artifact.Markdown: true, artifact.HTML: true, artifact.SVG: true, artifact.Mermaid: true, artifact.PDF: true,
	artifact.Text: true, artifact.Email: true, artifact.Image: true, artifact.Video: true, artifact.Audio: true,
	artifact.Office: true,
}

// windows are the work folders' locks: one command's listings at a time
// in a folder, so a worker's files are never taken for another's.
var windows sync.Map

// bashShowing is bash, the new files its command makes in dir kept as
// artifacts and named in its answer, as write_file's are.
type bashShowing struct {
	agent.Tool
	c   *cli
	dir string
	big *atomic.Bool // dir was past maxListed: not looked in again this run
}

// bashWhole is bash, that takes no workbook nor PDF apart: there are tools for
// them.
type bashWhole struct {
	agent.Tool
	c *cli
	// drew is the last run stopped from drawing a PDF
	drew *firstOf
}

// keepsWhole has bash among tools do so.
func (c *cli) keepsWhole(tools []agent.Tool) []agent.Tool {
	out := slices.Clone(tools)
	for i, t := range out {
		if t.Spec().Name == "bash" {
			out[i] = bashWhole{Tool: t, c: c, drew: new(firstOf)}
		}
	}
	return out
}

func (s bashWhole) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	if takesBookApart(input) {
		return agent.ToolOutput{}, agent.ToolError(ErrBookApart, "Not run: a workbook is not opened as an archive. read_document shows all it has, days and percentages as the user sees them, and edit_sheet changes it; write_sheet makes one. If they cannot do what the user asked, say so.")
	}
	if takesPDFApart(input) {
		return agent.ToolOutput{}, agent.ToolError(ErrPDFApart, "Not run, and no other command on a PDF will be. Call edit_pdf now: from is the PDF, path a new name, and changes what to do, such as [{\"action\":\"lighten\"}] to make it weigh less, or rotate, remove, write, fill. To read it, its bookmarks or its form, call read_document. A PDF closed with a password, or damaged, is not opened in other ways: the user gives a good copy.")
	}
	if name := s.c.shutPDF(commandOf(input)); name != "" {
		return agent.ToolOutput{}, agent.ToolError(ErrPDFApart, "Not run: "+name+" cannot be opened, and is not to be looked into or repaired. Answer the user now: say that it is damaged or closed, and ask for a good copy.")
	}
	if s.c.settledPDF(agent.RootRunID(ctx), commandOf(input)) {
		return agent.ToolOutput{}, agent.ToolError(ErrPDFApart, "Not run: edit_pdf said why that PDF is not made lighter, and that is the answer. Give it to the user now, in your own words, with what they can do.")
	}
	if drawsPDF(input) && s.drew.first(agent.RunID(ctx)) {
		return agent.ToolOutput{}, agent.ToolError(ErrPDFApart, "Not run: to look at a PDF there is view_media, and the pages edit_pdf changed were shown to you already: do not look at them again, answer the user. Only if the user asked for pictures of the pages as files, run it again.")
	}
	return s.Tool.Call(ctx, input)
}

// firstOf tells the first time something is done in a run.
type firstOf struct {
	mu   sync.Mutex
	seen bool
	run  string
}

func (f *firstOf) first(run string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.seen && f.run == run {
		return false
	}
	f.seen, f.run = true, run
	return true
}

// Call runs the command, and shows what it made.
func (s bashShowing) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	if s.big.Load() {
		return s.Tool.Call(ctx, input)
	}
	show := s.c.mayShow(ctx)
	unlock := lockWindow(s.dir)
	defer unlock()
	excluded := files.Excluder(s.c.excluded())
	before, ok := listFiles(s.dir, excluded)
	if !ok {
		s.big.Store(true)
		return s.Tool.Call(ctx, input)
	}
	written, books := s.c.writtenAt(before), booksIn(before)
	shown := shownSet{}
	if show {
		shown = s.c.shownFiles(ctx, s.dir, before)
	}
	out, err := s.Tool.Call(ctx, input)
	if err != nil {
		return out, err
	}
	after, ok := listFiles(s.dir, excluded)
	if !ok {
		s.big.Store(true)
		return out, nil
	}
	toCalculate := s.took(input, booksWritten(books, after))
	s.c.sent.byCommand(ctx, commandOf(input), s.took(input, freshFiles(before, after)))
	if !show {
		out.Content += calculated(ctx, toCalculate, books)
		return out, nil
	}
	if n := s.c.followMoves(ctx, shown, before, after, func(p string) bool { return len(s.took(input, []string{p})) == 1 }); n > 0 {
		out.Content += movedLine(n)
	}
	made, changed := s.took(input, newFiles(before, after)), s.took(input, rewrittenFiles(written, s.c.writtenAt(after)))
	out.Content += calculated(ctx, toCalculate, books) // before they are shown
	out.Content += s.c.showNew(ctx, made) + s.c.showChanged(ctx, changed)
	return out, nil
}

// took are those of paths that are the command's, not of a chat working at
// the same time.
func (s bashShowing) took(input json.RawMessage, paths []string) []string {
	command := commandOf(input)
	return slices.DeleteFunc(paths, func(p string) bool { return !s.c.tookPart(p, command) })
}

// commandOf is the command of a call of bash.
func commandOf(input json.RawMessage) string {
	var in struct {
		Command string `json:"command"`
	}
	_ = json.Unmarshal(input, &in)
	return in.Command
}

// lockWindow takes dir's lock.
func lockWindow(dir string) func() {
	m, _ := windows.LoadOrStore(dir, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// showNew keeps paths as artifacts, those not one already, and answers
// the lines that name them.
func (c *cli) showNew(ctx context.Context, paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	kept := c.keptPaths(ctx)
	var b strings.Builder
	for _, path := range paths {
		c.projectWork.mark(path)
		if real, err := filepath.EvalSymlinks(path); kept[path] || err == nil && kept[real] {
			continue // a background command's, or a worker's, shown already
		}
		if a, ok := c.keepOne(ctx, path, ""); ok {
			b.WriteString("\nShown to the user (")
			b.WriteString(c.shownName(a.Path))
			b.WriteString(").")
		}
	}
	return b.String()
}

// showChanged shows the files there already that a command changed, as
// edit_file's are.
func (c *cli) showChanged(ctx context.Context, paths []string) string {
	said := ""
	for _, path := range paths {
		c.followFile(ctx, path)
		if s := c.shownHere(ctx, path); s != "" {
			said += "\n" + strings.TrimSpace(s)
		}
	}
	return said
}

// writtenAt is when each of the user's files in got was last written.
func (c *cli) writtenAt(got map[string]int64) map[string]time.Time {
	out := map[string]time.Time{}
	for path := range got {
		if !c.isUsersFile(path) {
			continue
		}
		if info, err := os.Lstat(path); err == nil {
			out[path] = info.ModTime()
		}
	}
	return out
}

// rewrittenFiles are the files in before written again in after, by path;
// none when a command writes too many (a build, a checkout).
func rewrittenFiles(before, after map[string]time.Time) []string {
	var out []string
	for path, at := range after {
		if was, ok := before[path]; ok && !was.Equal(at) {
			out = append(out, path)
		}
	}
	if len(out) > maxShownAtOnce {
		return nil
	}
	slices.Sort(out)
	return out
}

// keptPaths are the paths of the conversation's artifacts.
func (c *cli) keptPaths(ctx context.Context) map[string]bool {
	out := map[string]bool{}
	scope, _ := artifact.ScopeOf(ctx)
	store, err := c.artifacts()
	if err != nil {
		return out
	}
	list, err := store.List(ctx, scope)
	if err != nil {
		return out
	}
	for _, a := range list {
		out[a.Path] = true
	}
	return out
}

// listFiles are the regular files under dir (no link), by path, with
// their size; hidden, excluded and installed folders left out. Past
// maxListed entries visited, nothing: false.
func listFiles(dir string, excluded func(string) bool) (map[string]int64, bool) {
	if dir == "" {
		return nil, false
	}
	l := &lister{dir: dir, excluded: excluded, got: map[string]int64{}}
	if err := filepath.WalkDir(dir, l.visit); err != nil || l.full {
		return nil, false
	}
	return l.got, true
}

// lister gathers the files listFiles answers.
type lister struct {
	dir      string
	excluded func(string) bool
	got      map[string]int64
	seen     int
	full     bool
}

// visit takes path in, or leaves it out.
func (l *lister) visit(path string, d fs.DirEntry, err error) error {
	l.seen++
	switch {
	case err != nil:
		return skipEntry(d)
	case path == l.dir:
		return nil
	case l.seen > maxListed:
		l.full = true
		return fs.SkipAll
	case l.unlisted(path, d):
		return skipEntry(d)
	case d.Type().IsRegular():
		if info, err := d.Info(); err == nil {
			l.got[path] = info.Size()
		}
	}
	return nil
}

// unlisted: path is left out of the listing: hidden, installed, excluded
// or too deep a folder.
func (l *lister) unlisted(path string, d fs.DirEntry) bool {
	name := d.Name()
	if strings.HasPrefix(name, ".") || unlistedDirs[name] || l.excluded(path) {
		return true
	}
	rel, _ := filepath.Rel(l.dir, path)
	return d.IsDir() && strings.Count(filepath.ToSlash(rel), "/") >= maxListDepth-1
}

// skipEntry leaves out d: its folder, or itself.
func skipEntry(d fs.DirEntry) error {
	if d != nil && d.IsDir() {
		return fs.SkipDir
	}
	return nil
}

// freshFiles are the files in after and not in before, sorted; none when a
// command makes too many.
func freshFiles(before, after map[string]int64) []string {
	var fresh []string
	for path := range after {
		if _, ok := before[path]; !ok {
			fresh = append(fresh, path)
		}
	}
	if len(fresh) > maxNewAtOnce {
		return nil
	}
	slices.Sort(fresh)
	return fresh
}

// newFiles are the files in after not in before that are shown, by path,
// the first maxShownAtOnce: none when there are more than maxNewAtOnce;
// only documents, pages, images and media; never a copy of a file there
// before (an image copied into a newsletter's folder).
func newFiles(before, after map[string]int64) []string {
	fresh := freshFiles(before, after)
	cp := newCopies(before)
	var shown []string
	for _, path := range fresh {
		if len(shown) == maxShownAtOnce {
			break
		}
		if shownKind(path) && !cp.copyOf(path, after[path]) {
			shown = append(shown, path)
		}
	}
	return shown
}

// shownKind: path's kind, by its name, is one shown.
func shownKind(path string) bool {
	kind, _ := artifact.KindOf(path, mime.TypeByExtension(filepath.Ext(path)))
	return shownKinds[kind]
}

// copies tells a copy of a file there before: by size, then by sum, the
// sums made only for files of a size some new one has.
type copies struct {
	bySize map[int64][]string
	sums   map[int64]map[string]bool
}

func newCopies(before map[string]int64) *copies {
	c := &copies{bySize: map[int64][]string{}, sums: map[int64]map[string]bool{}}
	for path, size := range before {
		c.bySize[size] = append(c.bySize[size], path)
	}
	return c
}

// copyOf: path, of size, holds what a file there before held.
func (c *copies) copyOf(path string, size int64) bool {
	olds := c.bySize[size]
	if len(olds) == 0 {
		return false // nothing of its size: never read
	}
	if c.sums[size] == nil {
		c.sums[size] = map[string]bool{}
		for _, old := range olds {
			if s := fileSum(old); s != "" {
				c.sums[size][s] = true
			}
		}
	}
	sum := fileSum(path)
	return sum != "" && c.sums[size][sum]
}

// fileSum is the sha256 of the file at path, "" when it cannot be read.
func fileSum(path string) string {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return ""
	}
	defer func() { _ = root.Close() }()
	f, err := atomicfile.OpenRegular(root, filepath.Base(path)) // a link or a FIFO put there since: none
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return string(h.Sum(nil))
}
