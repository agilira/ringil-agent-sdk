// order.go: a work's tabs in the order a person drags them (T3)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"encoding/json"
	"maps"
	"slices"

	"github.com/agilira/go-errors"
)

// Order is the order of the work w's files a person gave (Antonio 19/12:
// tabs are dragged), as paths: a set's, its files; a folder's, the one
// kept for it. A file not in it comes after (the app: as made).
func (w Works) Order(work Work) []string {
	if work.Dir != "" {
		return w.orders[work.Dir]
	}
	if at := slices.IndexFunc(w.sets, func(s Set) bool { return s.ID == work.ID }); at >= 0 {
		return w.sets[at].Paths
	}
	return nil
}

// OrderWork implements Store: paths, files of the work id the index has,
// each once, first in that order; a set's others after as they were.
func (l *Local) OrderWork(ctx context.Context, id string, paths []string) error {
	if len(paths) == 0 || len(paths) > maxSet {
		return errors.New(ErrInput, "an order is of 1 to 100 files")
	}
	return l.locked(ctx, func(idx *index) (bool, error) {
		works := NewWorks(idx.Works, idx.Sets, idx.Orders)
		work, err := idx.orderable(works, id, paths)
		if err != nil {
			return false, err
		}
		if work.Dir == "" {
			at := slices.IndexFunc(idx.Sets, func(s Set) bool { return s.ID == id })
			rest := slices.DeleteFunc(slices.Clone(idx.Sets[at].Paths), func(p string) bool { return slices.Contains(paths, p) })
			idx.Sets[at].Paths = append(slices.Clone(paths), rest...)
			return true, nil
		}
		if idx.Orders == nil {
			idx.Orders = map[string][]string{}
		}
		idx.Orders[work.Dir] = slices.Clone(paths)
		return true, nil
	})
}

// orderable checks paths can order the work id: each clean, once, a
// written file the index has, of that work. It says the work.
func (idx *index) orderable(works Works, id string, paths []string) (Work, error) {
	var work Work
	for i, p := range paths {
		if !cleanPath(p) || slices.Contains(paths[:i], p) {
			return Work{}, errors.New(ErrInput, "an order is of clean paths, each once")
		}
		if !slices.ContainsFunc(idx.Artifacts, func(a Artifact) bool { return a.Path == p && Written(a) }) {
			return Work{}, errors.New(ErrInput, "an order is of the work's files")
		}
		w, ok := works.Of(p)
		if !ok || w.ID != id {
			return Work{}, errors.New(ErrInput, "an order is of one work's files")
		}
		work = w
	}
	return work, nil
}

// moveOrders follows a file or a folder moved from from to to in the
// orders kept (a folder's key too).
func (idx *index) moveOrders(from, to string) {
	if len(idx.Orders) == 0 {
		return
	}
	next := make(map[string][]string, len(idx.Orders))
	for dir, paths := range idx.Orders {
		if p, ok := under(dir, from, to); ok {
			dir = p
		}
		moved := slices.Clone(paths)
		for i, p := range moved {
			if q, ok := under(p, from, to); ok {
				moved[i] = q
			}
		}
		next[dir] = moved
	}
	idx.Orders = next
}

// keepOrders drops from the orders the files no longer listed (listed:
// the written ones' paths), and the orders of works gone.
func (idx *index) keepOrders(listed map[string]bool) {
	for dir, paths := range idx.Orders {
		paths = slices.DeleteFunc(paths, func(p string) bool { return !listed[p] })
		if _, ok := idx.Works[dir]; !ok || len(paths) == 0 {
			delete(idx.Orders, dir)
			continue
		}
		idx.Orders[dir] = paths
	}
	if len(idx.Orders) == 0 {
		idx.Orders = nil
	}
}

// readOrders are the orders the index has: one it cannot read is none,
// its paths clean, each once.
func readOrders(raw json.RawMessage) map[string][]string {
	var read map[string][]string
	if len(raw) == 0 || json.Unmarshal(raw, &read) != nil {
		return nil
	}
	out := map[string][]string{}
	for dir, paths := range read {
		if kept := cleanPaths(paths, map[string]bool{}); cleanPath(dir) && len(kept) > 0 {
			out[dir] = kept
		}
	}
	return out
}

// cloneOrders copies orders (the reads keep theirs).
func cloneOrders(orders map[string][]string) map[string][]string {
	out := make(map[string][]string, len(orders))
	for dir, paths := range maps.All(orders) {
		out[dir] = slices.Clone(paths)
	}
	return out
}
