// printed.go: the page a PDF was printed from
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"

	"github.com/agilira/go-errors"
)

// Printed implements [Store].
func (l *Local) Printed(ctx context.Context, path, from string, reworked bool) error {
	if from != "" && !cleanPath(from) {
		return errors.New(ErrInput, "the page a PDF was printed from is a clean absolute path")
	}
	reworked = reworked && from != ""
	return l.locked(ctx, func(idx *index) (changed bool, err error) {
		for i := range idx.Artifacts {
			a := &idx.Artifacts[i]
			if a.Path == path && (a.PrintedFrom != from || a.Reworked != reworked) {
				a.PrintedFrom, a.Reworked, changed = from, reworked, true
			}
		}
		return changed, nil
	})
}

// movePages has the PDFs say where the pages they were printed from are now.
func (idx *index) movePages(now func(path string) string) {
	for i, a := range idx.Artifacts {
		if a.PrintedFrom != "" {
			idx.Artifacts[i].PrintedFrom = now(a.PrintedFrom)
		}
	}
}
