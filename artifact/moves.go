// moves.go: files moved outside the app, all at once
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"slices"

	"github.com/agilira/go-errors"
)

// Move is one file, or one folder, that went From a path To another.
type Move struct{ From, To string }

// InOrder are moved (each new path by its old), as moves done one after
// the other: never to a place another has still to leave. Those that go
// round (two files that swap) pass by a place that is no file's.
func InOrder(moved map[string]string) []Move {
	left := make(map[string]string, len(moved))
	from := make([]string, 0, len(moved))
	for f, t := range moved {
		if f != t {
			left[f] = t
			from = append(from, f)
		}
	}
	slices.Sort(from)
	var out, last []Move
	var put func(f string, going map[string]bool)
	put = func(f string, going map[string]bool) {
		to, ok := left[f]
		if !ok {
			return
		}
		if going[f] { // round: f steps aside, and goes to its place at the end
			aside := f + ".moving"
			out, last = append(out, Move{f, aside}), append(last, Move{aside, to})
			delete(left, f)
			return
		}
		going[f] = true
		put(to, going)
		if _, still := left[f]; still {
			out = append(out, Move{f, to})
			delete(left, f)
		}
	}
	for _, f := range from {
		put(f, map[string]bool{})
	}
	return append(out, last...)
}

// MoveFiles implements Store: under one lock, all or none.
func (l *Local) MoveFiles(ctx context.Context, moved map[string]string) (map[string]string, error) {
	seen := make(map[string]bool, len(moved))
	for from, to := range moved {
		if !cleanPath(from) || !cleanPath(to) {
			return nil, errors.New(ErrInput, "files move between clean absolute paths")
		}
		if from != to {
			if seen[to] {
				return nil, errors.New(ErrInput, "two files cannot move to the same path")
			}
			seen[to] = true
		}
	}
	var ids map[string]string
	err := l.locked(ctx, func(idx *index) (bool, error) {
		ids = idx.moveFiles(moved)
		return len(moved) > 0, nil
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// places are where files and folders are now, and which had a file
// written over.
type places struct {
	moved map[string]string
	taken map[string]bool
}

func placesOf(moved map[string]string) places {
	p := places{moved: moved, taken: make(map[string]bool, len(moved))}
	for _, to := range moved {
		p.taken[to] = true
	}
	return p
}

// over: what was at path is no more, another went there.
func (p places) over(path string) bool {
	_, went := p.moved[path]
	return p.taken[path] && !went
}

func (p places) now(path string) string {
	if to, ok := p.moved[path]; ok {
		return to
	}
	return path
}

func (p places) all(paths []string) []string {
	var out []string
	for _, path := range paths {
		if !p.over(path) {
			out = append(out, p.now(path))
		}
	}
	return out
}

// rekeyed is m, known by its files' and its folders' places, with what
// moved over another in its stead.
func rekeyed[V any](m map[string]V, p places) map[string]V {
	if len(m) == 0 {
		return m
	}
	out := make(map[string]V, len(m))
	for key, v := range m {
		if !p.over(key) {
			out[p.now(key)] = v
		}
	}
	for key, v := range m { // what was written over, by one m does not know
		if _, has := out[key]; !has && p.over(key) {
			out[key] = v
		}
	}
	return out
}

func (idx *index) moveFiles(moved map[string]string) map[string]string {
	p, ids := placesOf(moved), map[string]string{}
	coming := map[string]bool{} // the rows' new IDs
	for _, a := range idx.Artifacts {
		if to, ok := moved[a.Path]; ok {
			ids[a.ID] = idOf(a.Scope, to)
			coming[ids[a.ID]] = true
		}
	}
	// a chat's own row of a file written over by one it shows is that one's
	idx.Artifacts = slices.DeleteFunc(idx.Artifacts, func(a Artifact) bool { return p.over(a.Path) && coming[a.ID] })
	for i, a := range idx.Artifacts {
		if to, ok := moved[a.Path]; ok {
			idx.Artifacts[i].Before = keptBefore(a.Before, a.Path)
			idx.Artifacts[i].Path, idx.Artifacts[i].ID = to, ids[a.ID]
		}
	}
	idx.movePages(p.now)
	idx.Works, idx.Begun = rekeyed(idx.Works, p), rekeyed(idx.Begun, p)
	for i := range idx.Sets {
		idx.Sets[i].Paths = p.all(idx.Sets[i].Paths)
	}
	idx.Orders = rekeyed(idx.Orders, p)
	for dir, paths := range idx.Orders {
		idx.Orders[dir] = p.all(paths)
	}
	idx.followDetails(p)
	return ids
}

// followDetails has what a person said of works follow their files.
func (idx *index) followDetails(p places) {
	idx.Details = rekeyed(idx.Details, p)
	order := InOrder(p.moved)
	for key, d := range idx.Details {
		for _, m := range order {
			d.Context, _ = Follow(d.Context, m.From, m.To)
		}
		idx.Details[key] = d
	}
}
