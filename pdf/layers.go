// layers.go: the layers of PDFs put together
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"slices"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// layers adds those of source, whose objects are now in to, to those of dest:
// pdfcpu leaves them out, and one its author hid was seen (audit 31/12).
func layers(to *model.Context, source, dest types.Dict) error {
	b, err := layersOf(to, source)
	if err != nil || b == nil {
		return err
	}
	a, err := layersOf(to, dest)
	if err != nil {
		return err
	}
	if a == nil {
		a = &layered{shown: types.Dict{}}
	}
	for _, k := range []string{"Order", "RBGroups", "AS", "Locked"} {
		x, err := to.DereferenceArray(a.shown[k])
		if err != nil {
			return err
		}
		y, err := to.DereferenceArray(b.shown[k])
		if err != nil {
			return err
		}
		if all := slices.Concat(x, y); len(all) > 0 {
			a.shown[k] = all
		}
	}
	a.shown["OFF"] = slices.Concat(a.hidden, b.hidden)
	a.shown.Delete("BaseState")
	a.shown.Delete("ON")
	dest["OCProperties"] = types.Dict{"OCGs": slices.Concat(a.all, b.all), "D": a.shown}
	return nil
}

// layered are the layers of a PDF, those hidden, and how it shows them.
type layered struct {
	all, hidden types.Array
	shown       types.Dict
}

// layersOf are those of the PDF of root, nil for none.
func layersOf(f *model.Context, root types.Dict) (*layered, error) {
	d, err := f.DereferenceDict(root["OCProperties"])
	if err != nil || d == nil {
		return nil, err
	}
	l := &layered{}
	if l.all, err = f.DereferenceArray(d["OCGs"]); err != nil {
		return nil, err
	}
	if l.shown, err = f.DereferenceDict(d["D"]); err != nil {
		return nil, err
	}
	if l.shown == nil {
		l.shown = types.Dict{}
	}
	if l.hidden, err = f.DereferenceArray(l.shown["OFF"]); err != nil {
		return nil, err
	}
	base, err := f.Dereference(l.shown["BaseState"])
	if err != nil || base != types.Name("OFF") {
		return l, err
	}
	on, err := f.DereferenceArray(l.shown["ON"]) // all are hidden but these
	l.hidden = slices.DeleteFunc(slices.Clone(l.all), func(o types.Object) bool {
		return slices.ContainsFunc(on, func(x types.Object) bool { return number(x) == number(o) })
	})
	return l, err
}
