// works.go: a work, the folder an agent writes its files in, one artifact
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agilira/go-errors"
)

// WorkOf is the folder of the work path is in, "" for none: the work's
// own folder or one above it, a file in a folder of the work's
// (css/style.css) its file too (16/12: a page's style and script in
// folders of their own were each an artifact).
func WorkOf[V any](path string, works map[string]V) string {
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if _, ok := works[dir]; ok {
			return dir
		}
		if filepath.Dir(dir) == dir {
			return ""
		}
	}
}

// inside: path is in dir, at any depth.
func inside(path, dir string) bool {
	_, ok := under(path, dir, dir)
	return ok && path != dir
}

// Works implements Store.
func (l *Local) Works(ctx context.Context) (map[string]string, error) {
	out := map[string]string{}
	err := l.locked(ctx, func(idx *index) (bool, error) {
		for dir, title := range idx.Works {
			out[dir] = title
		}
		return false, nil
	})
	return out, err
}

// StartWork implements Store: the title as an artifact's (cleanTitle).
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
		return true, nil
	})
}

// RenameWork implements Store: the title as an artifact's (cleanTitle); a
// work no artifact is in is none.
func (l *Local) RenameWork(ctx context.Context, dir, title string) error {
	title = cleanTitle(title)
	if title == "" {
		return errors.New(ErrInput, "a title is needed").WithUserMessage("A title is needed.")
	}
	return l.locked(ctx, func(idx *index) (bool, error) {
		if !slices.ContainsFunc(idx.Artifacts, func(a Artifact) bool { return inside(a.Path, dir) }) {
			return false, errors.New(ErrNotFound, "no such work").WithUserMessage("The artifact is no longer there.")
		}
		if idx.Works == nil {
			idx.Works = map[string]string{}
		}
		idx.Works[dir] = title
		return true, nil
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
		idx.Works = moveWorkTitles(idx.Works, from, to)
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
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
// gone too: one started, its files not written yet, stays.
func (idx *index) keepWorks() {
	for dir := range idx.Works {
		if slices.ContainsFunc(idx.Artifacts, func(a Artifact) bool { return inside(a.Path, dir) }) {
			continue
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			delete(idx.Works, dir)
		}
	}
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
