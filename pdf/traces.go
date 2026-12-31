// traces.go: the bookmarks and descriptions of pages removed
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// maxStructure bounds how deep the pieces of a document's structure are in
// one another.
const maxStructure = 500

// traces takes out what is left of the pages removed.
func (t *tidying) traces(root types.Dict) error {
	if err := t.outlines(root); err != nil {
		return err
	}
	tree, err := t.f.DereferenceDict(root["StructTreeRoot"])
	if err != nil || tree == nil {
		return err
	}
	kids, _, err := t.parts(tree["K"], nil, 0)
	tree["K"] = kids
	return err
}

// outlines keeps the bookmarks that lead to a page there is, and those
// above them.
func (t *tidying) outlines(root types.Dict) error {
	top, err := t.f.DereferenceDict(root["Outlines"])
	if err != nil || top == nil {
		return err
	}
	n, err := t.marks(top, 0)
	if err == nil && n == 0 {
		root.Delete("Outlines")
	}
	return err
}

// marks keeps, of the bookmarks right under up, those to keep, and says how
// many they are.
func (t *tidying) marks(up types.Dict, depth int) (int, error) {
	var kept []types.Dict
	var refs []types.Object
	for o := up["First"]; o != nil; {
		mark, err := t.f.DereferenceDict(o)
		if err != nil {
			return 0, err
		}
		if mark == nil {
			break
		}
		if err := t.step(depth, maxDepth); err != nil {
			return 0, err
		}
		under, err := t.marks(mark, depth+1)
		if err != nil {
			return 0, err
		}
		next := mark["Next"]
		if under > 0 || t.leads(mark) {
			kept, refs = append(kept, mark), append(refs, o)
		} else {
			clear(mark)
		}
		o = next
	}
	chain(up, kept, refs)
	return len(kept), nil
}

// chain ties marks, that refs refer to, one to the next under up. They are
// shown closed: how many were open is no longer so.
func chain(up types.Dict, marks []types.Dict, refs []types.Object) {
	for _, k := range []string{"First", "Last", "Count"} {
		up.Delete(k)
	}
	if len(marks) == 0 {
		return
	}
	up["First"], up["Last"] = refs[0], refs[len(refs)-1]
	up["Count"] = types.Integer(-len(marks))
	if up["Title"] == nil { // the top of them all is always open
		up["Count"] = types.Integer(len(marks))
	}
	for i, m := range marks {
		m.Delete("Prev")
		m.Delete("Next")
		if i > 0 {
			m["Prev"] = refs[i-1]
		}
		if i < len(marks)-1 {
			m["Next"] = refs[i+1]
		}
	}
}

// leads: the bookmark goes to a page there is, or out of the document.
func (t *tidying) leads(mark types.Dict) bool {
	to := mark["Dest"]
	if to == nil {
		act, err := t.f.DereferenceDict(mark["A"])
		if err != nil || act == nil {
			return false
		}
		if kind, _ := act["S"].(types.Name); kind != "GoTo" {
			return true
		}
		to = act["D"]
	}
	at, err := t.target(to)
	return err == nil && len(at) > 0 && t.pages[number(at[0])]
}

// target is the place that to, itself or by a name, stands for.
func (t *tidying) target(to types.Object) (types.Array, error) {
	to, err := t.f.Dereference(to)
	if err != nil {
		return nil, err
	}
	switch v := to.(type) {
	case types.Name:
		root, err := t.f.Catalog()
		if err != nil {
			return nil, err
		}
		names, err := t.f.DereferenceDict(root["Dests"])
		if err != nil {
			return nil, err
		}
		to, err = t.f.Dereference(names[v.Value()])
		if err != nil {
			return nil, err
		}
	case types.StringLiteral, types.HexLiteral:
		if to, err = t.named(v); err != nil {
			return nil, err
		}
	}
	if d, ok := to.(types.Dict); ok {
		return t.f.DereferenceArray(d["D"])
	}
	at, _ := to.(types.Array)
	return at, nil
}

// named is what the document's table of names has for name. It is read here:
// pdfcpu 0.16 reads it only as it checks a whole file, and asked for it
// otherwise writes it empty (30/12).
func (t *tidying) named(name types.Object) (types.Object, error) {
	if t.names == nil {
		t.names = map[string]types.Object{}
		root, err := t.f.Catalog()
		if err != nil {
			return nil, err
		}
		tables, err := t.f.DereferenceDict(root["Names"])
		if err != nil {
			return nil, err
		}
		if err := t.table(tables["Dests"], 0); err != nil {
			return nil, err
		}
	}
	key, err := t.f.DestName(name)
	if err != nil {
		return nil, err
	}
	return t.f.Dereference(t.names[key])
}

// table reads the names at o, and in those under it.
func (t *tidying) table(o types.Object, depth int) error {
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
	pairs, err := t.f.DereferenceArray(node["Names"])
	if err != nil {
		return err
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		key, err := t.f.DestName(pairs[i])
		if err != nil {
			return err
		}
		t.names[key] = pairs[i+1]
	}
	return t.under(node, func(k types.Object) error { return t.table(k, depth+1) })
}

// under gives do the tables under node.
func (t *tidying) under(node types.Dict, do func(types.Object) error) error {
	kids, err := t.f.DereferenceArray(node["Kids"])
	if err != nil {
		return err
	}
	for _, k := range kids {
		if err := do(k); err != nil {
			return err
		}
	}
	return nil
}

// life is what a piece of the document's structure stands for.
type life int

const (
	gone  life = iota + 1 // something on a page removed
	bare                  // nothing, as a table's empty cell
	alive                 // something on a page there is
)

// parts are the pieces among kids to keep, and whether any is alive; page
// is that of the piece they are in.
func (t *tidying) parts(kids, page types.Object, depth int) (types.Array, life, error) {
	if err := t.step(depth, maxStructure); err != nil {
		return nil, gone, err
	}
	o, err := t.f.Dereference(kids)
	if err != nil || o == nil {
		return nil, bare, err
	}
	all, many := o.(types.Array)
	if !many {
		all = types.Array{kids}
	}
	out, is := types.Array{}, gone
	for _, k := range all {
		l, err := t.part(k, page, depth)
		if err != nil {
			return nil, gone, err
		}
		if l != gone {
			out = append(out, k)
		}
		if l == alive {
			is = alive
		}
	}
	return out, is, nil
}

// part looks at one piece, once, and empties it when it is gone: the
// document's other tables still refer to it.
func (t *tidying) part(o, page types.Object, depth int) (life, error) {
	n := number(o)
	if l, ok := t.seen[n]; ok && n != 0 {
		return l, nil
	}
	t.seen[n] = gone // for one that has itself in it
	l, err := t.look(o, page, depth)
	t.seen[n] = l
	return l, err
}

func (t *tidying) look(o, page types.Object, depth int) (life, error) {
	v, err := t.f.Dereference(o)
	if err != nil {
		return gone, err
	}
	d, ok := v.(types.Dict)
	if !ok { // the number of a text on the page
		return t.on(page), nil
	}
	if own := d["Pg"]; own != nil {
		page = own
	}
	switch kind, _ := d["Type"].(types.Name); kind {
	case "MCR":
		return t.on(page), nil
	case "OBJR":
		return t.object(d, page)
	}
	return t.element(d, page, depth)
}

func (t *tidying) on(page types.Object) life {
	if t.pages[number(page)] {
		return alive
	}
	return gone
}

// object is a note or a field in the structure.
func (t *tidying) object(d types.Dict, page types.Object) (life, error) {
	thing, err := t.f.Dereference(d["Obj"])
	if err != nil {
		return gone, err
	}
	note, ok := thing.(types.Dict)
	if !ok {
		return t.on(page), nil
	}
	if t.placed[number(d["Obj"])] {
		return alive, nil
	}
	clear(note)
	return gone, nil
}

// element is a paragraph, a table, a cell.
func (t *tidying) element(d types.Dict, page types.Object, depth int) (life, error) {
	kids, is, err := t.parts(d["K"], page, depth+1)
	if err != nil {
		return gone, err
	}
	if is == bare && (d["Pg"] != nil || said(d)) {
		is = t.on(page)
	}
	if is == gone {
		clear(d)
		return gone, nil
	}
	if d["K"] != nil {
		d["K"] = kids
	}
	return is, nil
}

// said: the piece has words of its own.
func said(d types.Dict) bool {
	return d["Alt"] != nil || d["ActualText"] != nil || d["E"] != nil || d["T"] != nil
}
