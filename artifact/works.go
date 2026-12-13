// works.go: a work, the folder an agent writes its files in, one artifact
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"

	"github.com/agilira/go-errors"
)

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

// RenameWork implements Store: the title as an artifact's (cleanTitle); a
// work no artifact is in is none.
func (l *Local) RenameWork(ctx context.Context, dir, title string) error {
	title = cleanTitle(title)
	if title == "" {
		return errors.New(ErrInput, "a title is needed").WithUserMessage("A title is needed.")
	}
	return l.locked(ctx, func(idx *index) (bool, error) {
		if !slices.ContainsFunc(idx.Artifacts, func(a Artifact) bool { return filepath.Dir(a.Path) == dir }) {
			return false, errors.New(ErrNotFound, "no such work").WithUserMessage("The artifact is no longer there.")
		}
		if idx.Works == nil {
			idx.Works = map[string]string{}
		}
		idx.Works[dir] = title
		return true, nil
	})
}

// keepWorks drops the titles of works no artifact is in any longer.
func (idx *index) keepWorks() {
	for dir := range idx.Works {
		if !slices.ContainsFunc(idx.Artifacts, func(a Artifact) bool { return filepath.Dir(a.Path) == dir }) {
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
