// bashmoved.go: the files shown in the chat that a bash command moves
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/hex"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/revision"
)

// movedLine tells the agent, and the app, that what was shown followed.
func movedLine(n int) string {
	return "\n" + strconv.Itoa(n) + " shown to the user before moved with it: still shown."
}

// chatFile is a file of the chats', or of a work, before a command.
type chatFile struct {
	path string // as listed
	info fs.FileInfo
	sums []string // its content's, as its artifacts say; none in a work only
	// a document's style beside it, nil for none
	style fs.FileInfo
}

// shownSet are those files, by their listed path, in a folder.
type shownSet struct {
	dir, real string
	files     map[string]*chatFile
	works     map[string]string
}

// at is the real path of the one listed at path.
func (s shownSet) at(path string) string {
	rel, err := filepath.Rel(s.dir, path)
	if err != nil {
		return path
	}
	return filepath.Join(s.real, rel)
}

// shownFiles are the files listed in dir that a chat shows, or a work
// started holds, each told by what it is on the disk: its name may change,
// and its place.
func (c *cli) shownFiles(ctx context.Context, dir string, listed map[string]int64) shownSet {
	s := shownSet{dir: dir, real: pathsec.Real(dir), files: map[string]*chatFile{}}
	store, err := c.artifacts()
	if err != nil {
		return s
	}
	ctx = context.WithoutCancel(ctx)
	rows, err := store.List(ctx, "")
	if err != nil {
		return s
	}
	works, err := store.Works(ctx)
	if err != nil {
		return s
	}
	s.works = works.Folders()
	sums := map[string][]string{}
	for _, a := range rows {
		sums[a.Path] = append(sums[a.Path], a.SHA256)
	}
	for path := range listed {
		real := s.at(path)
		if sums[real] == nil && s.workOf(real) == "" {
			continue
		}
		if f := fileNow(path, sums[real]); f != nil {
			s.files[path] = f
		}
	}
	return s
}

// fileNow is the file listed at path, nil when it is gone.
func fileNow(path string, sums []string) *chatFile {
	f := &chatFile{path: path, info: onDisk(path), sums: sums}
	if f.info == nil {
		return nil
	}
	if revision.DocumentOf(path) == path {
		f.style = onDisk(revision.StyleOf(path))
	}
	return f
}

// onDisk is the file at path as it is now, nil for none.
func onDisk(path string) fs.FileInfo {
	info, err := os.Lstat(path)
	if err != nil {
		return nil
	}
	os.SameFile(info, info) // Windows reads which file it is now, not once it has moved
	return info
}

// workOf is the folder of the started work real is in, "" for none.
func (s shownSet) workOf(real string) string {
	for dir := filepath.Dir(real); len(s.works) > 0; dir = filepath.Dir(dir) {
		if _, ok := s.works[dir]; ok {
			return dir
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	return ""
}

// followMoves has the artifacts of the files a command moved follow them,
// and takes those out of after: they are no new files. An agent moved ten
// images beside its page: the chat showed ten broken ones, and the ten
// again (27/12). It says how many of those shown followed.
func (c *cli) followMoves(ctx context.Context, shown shownSet, before, after map[string]int64, took func(string) bool) int {
	m := newMoves(shown, before, after)
	if len(m.lost) == 0 {
		return 0
	}
	m.byFile()
	m.byContent()
	m.byName()
	moved, n := map[string]string{}, 0
	for from, to := range m.to {
		if !took(to) {
			continue
		}
		moved[shown.at(from)] = shown.at(to)
		if shown.files[from].sums != nil {
			n++
			delete(after, to)
			c.projectWork.mark(to)
			c.madeHere(to)
		}
	}
	if len(moved) == 0 {
		return 0
	}
	for from, to := range shown.worksMoved(moved, before) {
		moved[from] = to
	}
	if !c.follow(context.WithoutCancel(ctx), moved, shown.stylesGone()) { // the files are moved already
		return 0
	}
	m.edited = slices.DeleteFunc(m.edited, func(to string) bool { return !took(to) })
	for _, to := range m.edited {
		c.followFile(context.WithoutCancel(ctx), to)
	}
	return n
}

// moves finds where the files a command took from their place went.
type moves struct {
	shown  shownSet
	before map[string]int64
	after  map[string]int64
	lost   []*chatFile
	to     map[string]string // each new listed path by its old
	used   map[string]bool
	edited []string // those moved and changed at once
}

func newMoves(shown shownSet, before, after map[string]int64) *moves {
	m := &moves{shown: shown, before: before, after: after, to: map[string]string{}, used: map[string]bool{}}
	for _, f := range shown.files {
		if now, err := os.Lstat(f.path); err != nil || !os.SameFile(f.info, now) {
			m.lost = append(m.lost, f)
		}
	}
	slices.SortFunc(m.lost, func(a, b *chatFile) int { return strings.Compare(a.path, b.path) })
	return m
}

func (m *moves) put(from, to string) { m.to[from], m.used[to] = to, true }

// stamp is what a file keeps where it is moved.
type stamp struct{ size, time int64 }

func stampOf(i fs.FileInfo) stamp { return stamp{i.Size(), i.ModTime().UnixNano()} }

// byFile: the same file on the disk, at another place, not written since (a
// disk gives a file deleted's number to the next one made).
func (m *moves) byFile() {
	type found struct {
		path string
		info fs.FileInfo
	}
	want := map[stamp][]found{}
	for _, f := range m.lost {
		want[stampOf(f.info)] = nil
	}
	for path := range m.after {
		info, err := os.Lstat(path)
		if err != nil {
			continue
		}
		if at, ok := want[stampOf(info)]; ok {
			want[stampOf(info)] = append(at, found{path, info})
		}
	}
	for _, f := range m.lost {
		for _, g := range want[stampOf(f.info)] {
			if !m.used[g.path] && os.SameFile(f.info, g.info) {
				m.put(f.path, g.path)
				break
			}
		}
	}
	m.dropKept()
}

// dropKept: a file whose place has a new one (sed -i.bak, a page kept as
// old.html and written again) is that new one; its copy is no move of it.
// Not so when what is there was moved there too: two that swap.
func (m *moves) dropKept() {
	for again := true; again; {
		again = false
		for from, to := range m.to {
			if there(from) && !m.used[from] {
				delete(m.to, from)
				delete(m.used, to)
				again = true
			}
		}
	}
}

// free are the new files nothing went to yet, and left the lost ones still
// to find, their places empty.
func (m *moves) free() (free []string, left []*chatFile) {
	for path := range m.after {
		if _, old := m.before[path]; !old && !m.used[path] {
			free = append(free, path)
		}
	}
	slices.Sort(free)
	for _, f := range m.lost {
		if m.to[f.path] == "" && f.sums != nil && !there(f.path) {
			left = append(left, f)
		}
	}
	return free, left
}

// byContent: copied and deleted, or moved to another disk; of two alike,
// the one of its name.
func (m *moves) byContent() {
	free, left := m.free()
	if len(left) == 0 {
		return
	}
	bySum := map[string][]string{}
	for _, path := range free {
		if slices.ContainsFunc(left, func(f *chatFile) bool { return f.info.Size() == m.after[path] }) {
			sum := hex.EncodeToString([]byte(fileSum(path)))
			bySum[sum] = append(bySum[sum], path)
		}
	}
	for _, named := range []bool{true, false} {
		for _, f := range left {
			for _, sum := range f.sums {
				m.takeOne(f.path, bySum[sum], named)
			}
		}
	}
}

func (m *moves) takeOne(from string, paths []string, named bool) {
	for _, to := range paths {
		if m.to[from] == "" && !m.used[to] && (!named || filepath.Base(from) == filepath.Base(to)) {
			m.put(from, to)
		}
	}
}

// byName: moved and changed in one command; only when one alone of its
// name is gone, and one alone is new.
func (m *moves) byName() {
	free, left := m.free()
	gone, fresh := map[string][]string{}, map[string][]string{}
	for _, f := range left {
		gone[filepath.Base(f.path)] = append(gone[filepath.Base(f.path)], f.path)
	}
	for _, path := range free {
		fresh[filepath.Base(path)] = append(fresh[filepath.Base(path)], path)
	}
	for name, from := range gone {
		if to := fresh[name]; len(from) == 1 && len(to) == 1 {
			m.put(from[0], to[0])
			m.edited = append(m.edited, to[0])
		}
	}
}

// worksMoved are the started works' folders gone whole to a new one: each
// file of theirs that moved is at its place in it.
func (s shownSet) worksMoved(moved map[string]string, before map[string]int64) map[string]string {
	to := map[string]string{}
	for from, at := range moved {
		for dir := s.workOf(from); dir != ""; dir = s.workOf(dir) {
			next := folderOfMove(dir, from, at)
			if was, seen := to[dir]; seen && was != next {
				next = "" // its files went to different places
			}
			to[dir] = next
		}
	}
	works := map[string]int{} // that went to a folder: two put together are neither
	for _, next := range to {
		works[next]++
	}
	maps.DeleteFunc(to, func(dir, next string) bool {
		return next == "" || works[next] > 1 || there(dir) || s.wasThere(next, before)
	})
	return to
}

// stylesGone are the documents, by their real path, whose place another
// took and whose style there is no more the one they had: the command moved
// it, or wrote it.
func (s shownSet) stylesGone() map[string]bool {
	gone := map[string]bool{}
	for path, f := range s.files {
		if revision.DocumentOf(path) != path || !there(path) {
			continue
		}
		now := onDisk(revision.StyleOf(path))
		if f.style == nil || now == nil || !os.SameFile(f.style, now) || stampOf(f.style) != stampOf(now) {
			gone[s.at(path)] = true
		}
	}
	return gone
}

// folderOfMove is where dir went, as from, a file in it, is now at; "" when
// the file has not kept its place in it.
func folderOfMove(dir, from, at string) string {
	rel, _ := filepath.Rel(dir, from)
	if next, whole := strings.CutSuffix(at, string(filepath.Separator)+rel); whole {
		return next
	}
	return ""
}

// wasThere: the real folder dir had a file before the command.
func (s shownSet) wasThere(dir string, before map[string]int64) bool {
	for path := range before {
		if rel, err := filepath.Rel(dir, s.at(path)); err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

// follow puts the artifacts of moved at their new places, and what names
// them: the gallery, the projects, a document's style and its steps, the
// images counted.
func (c *cli) follow(ctx context.Context, moved map[string]string, stylesGone map[string]bool) bool {
	store, err := c.artifacts()
	if err != nil {
		return false
	}
	ids, err := store.MoveFiles(ctx, moved)
	if err != nil {
		if c.log != nil {
			c.log.Warn("artifacts not moved with their files", "error", err.Error())
		}
		return false
	}
	if gal, err := c.appGallery(); err == nil {
		_ = gal.Repoint(ctx, ids) // an item not followed keeps its copy
	}
	c.spare.follow(moved)
	if to, ok := moved[c.startedIn()]; ok {
		_ = c.ws.SetStart(to) // refused where no start is set: relative paths start as before
	}
	order := artifact.InOrder(moved)
	c.projectsFollowAll(order)
	c.documentsFollow(order, stylesGone)
	return true
}

func (c *cli) startedIn() string {
	if c.ws == nil {
		return ""
	}
	return c.ws.Start()
}

// documentsFollow has the style and the steps of the documents moved
// follow them, but for the styles the command moved itself; what stays
// behind only loses its Back.
func (c *cli) documentsFollow(order []artifact.Move, stylesGone map[string]bool) {
	for _, m := range order {
		doc := strings.TrimSuffix(m.From, ".moving")
		if revision.DocumentOf(doc) != doc {
			continue
		}
		if from, to := revision.StyleOf(m.From), revision.StyleOf(m.To); !stylesGone[doc] && there(from) && !there(to) {
			_ = os.Rename(from, to) // #nosec G703 -- beside its document, its name ours
		}
		if shelf := c.appRevisions(); shelf != nil {
			_ = shelf.MoveDocument(m.From, m.To)
		}
	}
}
