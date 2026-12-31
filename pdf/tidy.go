// tidy.go: what a changed form would leave behind, taken out of the file
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"context"
	"slices"

	"github.com/agilira/go-errors"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

const (
	// maxDepth bounds how deep fields, bookmarks and names are in one another.
	maxDepth = 32
	// maxSteps bounds the pieces looked at: one may be told to be in many.
	maxSteps = 2_000_000
)

// tidying is a PDF gone through once the engine has written it.
type tidying struct {
	ctx    context.Context
	f      *model.Context
	pages  map[int]bool            // the numbers of the pages there are
	placed map[int]bool            // and of the notes and fields on them
	seen   map[int]life            // the pieces of its structure already looked at
	names  map[string]types.Object // the places it names, once read
	steps  int
}

// tidied is the PDF data without:
//   - what the pages removed leave behind, when removed says there are some:
//     the engine keeps in the file their fields, with what the user wrote in
//     them, their bookmarks and their descriptions (30/12: a bank account
//     number went with the one page sent);
//   - the copy of the form for Adobe's XFA, that Acrobat would show in the
//     place of what was filled in;
//   - the rights Acrobat gave the file as it was, that it would complain of.
//
// And with the stamps the pages have.
func tidied(ctx context.Context, data []byte, removed bool, stamps [][]laid) ([]byte, error) {
	out, err := tidy(ctx, data, removed, stamps)
	if err != nil && ctx.Err() == nil {
		return nil, errors.Wrap(err, ErrInput, "This PDF is damaged: it cannot be changed without leaving something behind. Nothing was written.")
	}
	return out, err
}

func tidy(ctx context.Context, data []byte, removed bool, stamps [][]laid) ([]byte, error) {
	conf, err := api.LoadConfiguration(api.ConfigurationOptions{Mode: api.ConfigurationModeStateless})
	if err != nil {
		return nil, err
	}
	conf.PreserveInfoDict = true // who made it, and when, stay
	f, err := api.ReadContext(ctx, bytes.NewReader(data), conf)
	if err != nil {
		return nil, err
	}
	root, err := f.Catalog()
	if err != nil {
		return nil, err
	}
	t := &tidying{ctx: ctx, f: f, pages: map[int]bool{}, placed: map[int]bool{}, seen: map[int]life{}}
	if err := t.all(root, removed); err != nil {
		return nil, err
	}
	if stamps != nil {
		if err := press(ctx, f, stamps); err != nil {
			return nil, err
		}
	}
	var out bytes.Buffer
	if err := api.WriteContext(ctx, f, &out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// all tidies the PDF.
func (t *tidying) all(root types.Dict, removed bool) error {
	if err := t.places(); err != nil {
		return err
	}
	if err := t.form(root); err != nil || !removed {
		return err
	}
	return t.traces(root)
}

var errCircle = errors.New(ErrInput, "pieces in a circle")

// step counts a piece looked at, at a depth of most at most.
func (t *tidying) step(depth, most int) error {
	if t.steps++; depth > most || t.steps > maxSteps {
		return errCircle
	}
	return t.ctx.Err()
}

// places finds the pages, and what is on them.
func (t *tidying) places() error {
	if err := t.f.EnsurePageCount(); err != nil {
		return err
	}
	for n := 1; n <= t.f.PageCount; n++ {
		page, ref, _, err := t.f.PageDict(t.ctx, n, false)
		if err != nil {
			return err
		}
		if ref != nil {
			t.pages[ref.ObjectNumber.Value()] = true
		}
		notes, err := t.f.DereferenceArray(page["Annots"])
		if err != nil {
			return err
		}
		for _, o := range notes {
			t.placed[number(o)] = true
		}
	}
	return nil
}

// number is that of the object o refers to, 0 for none.
func number(o types.Object) int {
	if ref, ok := o.(types.IndirectRef); ok {
		return ref.ObjectNumber.Value()
	}
	return 0
}

// form tidies the form there is.
func (t *tidying) form(root types.Dict) error {
	form, err := t.f.DereferenceDict(root["AcroForm"])
	if err != nil || form == nil {
		return err
	}
	root.Delete("Perms")
	root.Delete("NeedsRendering")
	form.Delete("XFA")
	fields, err := t.fields(form["Fields"], 0)
	if err != nil {
		return err
	}
	form["Fields"] = fields
	sums, err := t.f.DereferenceArray(form["CO"])
	if err != nil || sums == nil {
		return err
	}
	form["CO"] = slices.DeleteFunc(slices.Clone(sums), func(o types.Object) bool {
		d, err := t.f.DereferenceDict(o)
		return err != nil || len(d) == 0 // emptied with its page
	})
	return nil
}

// fields are those, with the ones in them, that have a place on a page, or
// never had one; the others are emptied.
func (t *tidying) fields(o types.Object, depth int) (types.Array, error) {
	if err := t.step(depth, maxDepth); err != nil {
		return nil, err
	}
	all, err := t.f.DereferenceArray(o)
	if err != nil {
		return nil, err
	}
	out := types.Array{}
	for _, o := range all {
		stays, err := t.field(o, depth)
		if err != nil {
			return nil, err
		}
		if stays {
			out = append(out, o)
		}
	}
	return out, nil
}

// field: the field o stays.
func (t *tidying) field(o types.Object, depth int) (bool, error) {
	if t.placed[number(o)] && number(o) != 0 {
		return true, nil
	}
	field, err := t.f.DereferenceDict(o)
	if err != nil || field == nil {
		return false, err
	}
	if field["Kids"] == nil && field["Subtype"] == nil {
		return true, nil // seen on no page from the start
	}
	kids, err := t.fields(field["Kids"], depth+1)
	if err != nil {
		return false, err
	}
	if len(kids) == 0 {
		clear(field)
		return false, nil
	}
	field["Kids"] = kids
	return true, nil
}
