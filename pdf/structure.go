// structure.go: what PDFs tell who does not see them, put together
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"context"
	"maps"
	"slices"

	"github.com/agilira/go-errors"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// structured readies from, that pdfcpu is about to put after to, and gives
// what ties their structures once it has. pdfcpu 0.16 leaves that of from
// out, and its pages point to pieces of the other's (30/12): a screen
// reader would read one document for the other.
func structured(ctx context.Context, from, to *model.Context) (func() error, error) {
	source, err := from.Catalog()
	if err != nil {
		return nil, err
	}
	dest, err := to.Catalog()
	if err != nil {
		return nil, err
	}
	base, err := flat(ctx, to, dest, 0)
	if err != nil {
		return nil, err
	}
	if _, err := flat(ctx, from, source, base); err != nil {
		return nil, err
	}
	shift(from, base, source["StructTreeRoot"] != nil)
	return func() error {
		if err := layers(to, source, dest); err != nil {
			return err
		}
		return tie(to, source, dest)
	}, nil
}

// flat makes the table that goes from a page to its pieces a list, each of
// its numbers more by base, and gives the first number free after them.
func flat(ctx context.Context, f *model.Context, root types.Dict, base int) (int, error) {
	tree, err := f.DereferenceDict(root["StructTreeRoot"])
	if err != nil || tree == nil {
		return base, err
	}
	t := &tidying{ctx: ctx, f: f}
	all := map[int]types.Object{}
	if err := t.numbers(tree["ParentTree"], all, 0); err != nil {
		return 0, err
	}
	list, next := types.Array{}, base
	for _, n := range slices.Sorted(maps.Keys(all)) {
		list = append(list, types.Integer(n+base), all[n])
		next = n + base + 1
	}
	tree["ParentTree"] = types.Dict{"Nums": list}
	tree["ParentTreeNextKey"] = types.Integer(next)
	return next, nil
}

// numbers reads the table of numbers at o, and those under it.
func (t *tidying) numbers(o types.Object, all map[int]types.Object, depth int) error {
	if err := t.step(depth, maxDepth); err != nil {
		return err
	}
	node, err := t.f.DereferenceDict(o)
	if err != nil {
		return err
	}
	if node == nil {
		return nil
	}
	pairs, err := t.f.DereferenceArray(node["Nums"])
	if err != nil {
		return err
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		n, ok := pairs[i].(types.Integer)
		if !ok || n < 0 || n > maxSteps {
			return errors.New(ErrInput, "a structure with a wrong number")
		}
		all[n.Value()] = pairs[i+1]
	}
	return t.under(node, func(k types.Object) error { return t.numbers(k, all, depth+1) })
}

// shift has all that points to the table of f point base further; where
// there is no table, nowhere.
func shift(f *model.Context, base int, has bool) {
	for _, e := range f.Table {
		if e == nil || e.Free {
			continue
		}
		switch o := e.Object.(type) {
		case types.Dict:
			shiftIn(o, base, has)
			if notes, ok := o["Annots"].(types.Array); ok {
				shiftAll(notes, base, has)
			}
		case types.StreamDict:
			shiftIn(o.Dict, base, has)
		case types.Array: // the notes of a page, written in their list
			shiftAll(o, base, has)
		}
	}
}

func shiftAll(notes types.Array, base int, has bool) {
	for _, n := range notes {
		if d, ok := n.(types.Dict); ok {
			shiftIn(d, base, has)
		}
	}
}

func shiftIn(d types.Dict, base int, has bool) {
	for _, k := range []string{"StructParents", "StructParent"} {
		n, ok := d[k].(types.Integer)
		switch {
		case ok && has:
			d[k] = n + types.Integer(base)
		case ok:
			d.Delete(k)
		}
	}
}

// tie puts the structure of source, whose objects are now in to, after that
// of dest.
func tie(to *model.Context, source, dest types.Dict) error {
	if source["StructTreeRoot"] == nil {
		return nil
	}
	if dest["StructTreeRoot"] == nil {
		dest["StructTreeRoot"], dest["MarkInfo"] = source["StructTreeRoot"], types.Dict{"Marked": types.Boolean(true)}
		return nil
	}
	return fuse(to, source, dest)
}

// fuse makes one structure of the two that source and dest have.
func fuse(to *model.Context, source, dest types.Dict) error {
	a, err := to.DereferenceDict(dest["StructTreeRoot"])
	if err != nil {
		return err
	}
	b, err := to.DereferenceDict(source["StructTreeRoot"])
	if err != nil {
		return err
	}
	if a == nil || b == nil {
		return nil
	}
	kids, err := both(to, a["K"], b["K"], dest["StructTreeRoot"])
	if err != nil {
		return err
	}
	a["K"] = kids
	first, err := leading(to, a)
	if err != nil {
		return err
	}
	second, err := leading(to, b)
	if err != nil {
		return err
	}
	a["ParentTree"] = types.Dict{"Nums": slices.Concat(first, second)}
	a["ParentTreeNextKey"] = b["ParentTreeNextKey"]
	if err := roles(to, a, b, "RoleMap"); err != nil {
		return err
	}
	return roles(to, a, b, "ClassMap")
}

// leading is the list, from a page to its pieces, of the structure tree.
func leading(to *model.Context, tree types.Dict) (types.Array, error) {
	table, err := to.DereferenceDict(tree["ParentTree"])
	if err != nil {
		return nil, err
	}
	return to.DereferenceArray(table["Nums"])
}

// both are the pieces a and b, those of b now under top.
func both(to *model.Context, a, b, top types.Object) (types.Array, error) {
	var out types.Array
	for i, o := range []types.Object{a, b} {
		v, err := to.Dereference(o)
		if err != nil {
			return nil, err
		}
		all, many := v.(types.Array)
		if !many && v != nil {
			all = types.Array{o}
		}
		for _, k := range all {
			if d, err := to.DereferenceDict(k); err == nil && d != nil && i == 1 {
				d["P"] = top
			}
			out = append(out, k)
		}
	}
	return out, nil
}

// roles adds to the table k of a what only that of b has.
func roles(to *model.Context, a, b types.Dict, k string) error {
	more, err := to.DereferenceDict(b[k])
	if err != nil || more == nil {
		return err
	}
	has, err := to.DereferenceDict(a[k])
	if err != nil {
		return err
	}
	if has == nil {
		a[k] = b[k]
		return nil
	}
	for name, v := range more {
		if has[name] == nil {
			has[name] = v
		}
	}
	return nil
}
