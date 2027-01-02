// works.go: a work of a folder, the one an agent writes its files in
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agilira/go-errors"
)

// Works implements Store: the index as it is, read without the lock
// (snapshot), copied (the reads keep it).
func (l *Local) Works(ctx context.Context) (Works, error) {
	idx, err := l.snapshot(ctx)
	if err != nil {
		return Works{}, err
	}
	folders := make(map[string]string, len(idx.Works))
	maps.Copy(folders, idx.Works)
	sets := make([]Set, len(idx.Sets))
	for i, s := range idx.Sets {
		sets[i] = Set{ID: s.ID, Title: s.Title, Paths: slices.Clone(s.Paths)}
	}
	works := NewWorks(folders, sets, cloneOrders(idx.Orders))
	works.begun = maps.Clone(idx.Begun)
	return works, nil
}

// StartWork implements Store: the title as an artifact's (cleanTitle), the
// scope it is begun in ctx's (WithScope).
func (l *Local) StartWork(ctx context.Context, dir, title string) error {
	title = cleanTitle(title)
	if title == "" || !filepath.IsAbs(dir) {
		return errors.New(ErrInput, "a work needs a title and an absolute folder")
	}
	return l.locked(ctx, func(idx *index) (bool, error) {
		if idx.Works == nil {
			idx.Works = map[string]string{}
		}
		idx.Works[filepath.Clean(dir)] = title
		if scope, ok := ScopeOf(ctx); ok && scope != "" {
			if idx.Begun == nil {
				idx.Begun = map[string]string{}
			}
			idx.Begun[filepath.Clean(dir)] = scope
		}
		return true, nil
	})
}

// RenameWork implements Store: the title as an artifact's (cleanTitle); a
// work no artifact is in is none, one moved meanwhile (its ID is its
// folder's) too: the app reads the works again.
func (l *Local) RenameWork(ctx context.Context, id, title string) error {
	title = cleanTitle(title)
	if title == "" {
		return errors.New(ErrInput, "a title is needed").WithUserMessage("A title is needed.")
	}
	return l.locked(ctx, func(idx *index) (bool, error) {
		if at := slices.IndexFunc(idx.Sets, func(s Set) bool { return s.ID == id }); at >= 0 {
			idx.Sets[at].Title = title
			return true, nil
		}
		for dir := range idx.Works {
			if FolderID(dir) == id && idx.holdsFiles(dir) {
				idx.Works[dir] = title
				return true, nil
			}
		}
		return false, errors.New(ErrNotFound, "no such work").WithUserMessage("The artifact is no longer there.")
	})
}

// ForgetWork implements Store: the work id, a folder's title or a set,
// is gone when no file of it is listed; one already gone is nothing to
// do. One whose files are listed (an agent wrote one meanwhile: audit
// 18/12; a tab deleted, not its last: T2) stays.
func (l *Local) ForgetWork(ctx context.Context, id string) error {
	return l.locked(ctx, func(idx *index) (bool, error) {
		if idx.holds(id) {
			return false, nil
		}
		n := len(idx.Sets)
		idx.Sets = slices.DeleteFunc(idx.Sets, func(s Set) bool { return s.ID == id })
		changed := len(idx.Sets) != n
		for dir := range idx.Works {
			if FolderID(dir) == id {
				delete(idx.Works, dir)
				delete(idx.Details, dir)
				delete(idx.Begun, dir)
				changed = true
			}
		}
		return changed, nil
	})
}

// holdsFiles: a written file of the work in dir is listed (holds).
func (idx *index) holdsFiles(dir string) bool { return idx.holds(FolderID(dir)) }

// holds: a written file of the work id is listed, its own by Of (a set's
// file in a folder is the set's, a work's in a folder of another that
// work's: audit 18/12; a picture is the gallery's).
func (idx *index) holds(id string) bool {
	works := NewWorks(idx.Works, idx.Sets, idx.Orders)
	return slices.ContainsFunc(idx.Artifacts, func(a Artifact) bool {
		w, ok := works.Of(a.Path)
		return ok && w.ID == id && Written(a)
	})
}

// MoveWork implements Store: to is absolute; a folder no artifact is in
// is none. An artifact's ID is its place's: a moved one has a new one.
func (l *Local) MoveWork(ctx context.Context, from, to string) (map[string]string, error) {
	if !filepath.IsAbs(to) || !filepath.IsAbs(from) {
		return nil, errors.New(ErrInput, "a work moves between absolute folders")
	}
	from, to = filepath.Clean(from), filepath.Clean(to)
	ids := map[string]string{}
	err := l.locked(ctx, func(idx *index) (bool, error) {
		for i, a := range idx.Artifacts {
			if p, ok := under(a.Path, from, to); ok {
				// its ID is its place's (idOf): a new place, a new ID; the
				// place it had is kept, its chat says it by that
				idx.Artifacts[i].Before = keptBefore(a.Before, a.Path)
				idx.Artifacts[i].Path, idx.Artifacts[i].ID = p, idOf(a.Scope, p)
				ids[a.ID] = idx.Artifacts[i].ID
			}
		}
		if len(ids) == 0 {
			return false, errors.New(ErrNotFound, "no such work").WithUserMessage("The artifact is no longer there.")
		}
		idx.movePages(func(path string) string {
			p, ok := under(path, from, to)
			if !ok {
				return path
			}
			return p
		})
		idx.Works = moveWorkTitles(idx.Works, from, to)
		idx.Begun = moveWorkTitles(idx.Begun, from, to)
		idx.moveSetPaths(from, to)
		idx.moveOrders(from, to)
		idx.moveDetails(from, to)
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// moveSetPaths: a set's file in folder from, moved to to, is there in its
// set (made before the folder's work: Of keeps it the set's).
func (idx *index) moveSetPaths(from, to string) {
	for i := range idx.Sets {
		for j, p := range idx.Sets[i].Paths {
			if moved, ok := under(p, from, to); ok {
				idx.Sets[i].Paths[j] = moved
			}
		}
	}
}

func moveWorkTitles(works map[string]string, from, to string) map[string]string {
	if len(works) == 0 {
		return works
	}
	next := make(map[string]string, len(works))
	for dir, title := range works {
		if p, ok := under(dir, from, to); ok {
			dir = p
		}
		next[dir] = title
	}
	return next
}

// keptBefore is before with path last, the oldest dropped past maxBefore.
func keptBefore(before []string, path string) []string {
	out := append(slices.Clone(before), path)
	if over := len(out) - maxBefore; over > 0 {
		out = out[over:]
	}
	return out
}

// under is path at its place under to when it is from or in it.
func under(path, from, to string) (string, bool) {
	rel, err := filepath.Rel(from, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return filepath.Join(to, rel), true
}

// keepWorks drops the works no artifact is in any longer whose folder is
// gone too: one started, its files not written yet, stays. A set keeps
// a file while a written artifact is at its path, in any chat's (audit
// 18/12: a picture's row at its path kept a set no list showed); one
// with none left is gone.
func (idx *index) keepWorks() {
	listed := make(map[string]bool, len(idx.Artifacts))
	for _, a := range idx.Artifacts {
		if Written(a) {
			listed[a.Path] = true
		}
	}
	for i := range idx.Sets {
		idx.Sets[i].Paths = slices.DeleteFunc(idx.Sets[i].Paths, func(p string) bool { return !listed[p] })
	}
	idx.Sets = slices.DeleteFunc(idx.Sets, func(s Set) bool { return len(s.Paths) == 0 })
	for dir := range idx.Works {
		if idx.holdsFiles(dir) {
			continue
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			delete(idx.Works, dir)
		}
	}
	maps.DeleteFunc(idx.Begun, func(dir, _ string) bool { return idx.Works[dir] == "" })
	idx.keepOrders(listed)
	idx.keepDetails(listed)
}

// readWorks are the works' titles the index has: ones it cannot read are
// none, never the artifacts with them.
func readWorks(raw json.RawMessage) map[string]string {
	var works map[string]string
	if len(raw) == 0 || json.Unmarshal(raw, &works) != nil {
		return nil
	}
	for dir, title := range works {
		if t := cleanTitle(title); t == "" || t != title || !filepath.IsAbs(dir) {
			delete(works, dir)
		}
	}
	return works
}
