// stamp.go: one drawing laid on many pages
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"context"
	"fmt"
	"maps"

	"github.com/klippa-app/go-pdfium/requests"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// stamp is a drawing that goes on many pages: a PDF of its own, of one page
// that size. It is in the PDF once, and laid on the pages when the engine is
// done: the engine goes through the whole file for each page it draws on, a
// second for each page of an article, and keeps a photo as many times as it is
// seen (31/12).
type stamp struct {
	data       []byte
	wide, high float64
}

// laid is a stamp on a page, m being its place there.
type laid struct {
	*stamp
	m matrix
}

// many: what goes on so many pages is a stamp. What its author protected is
// left to the engine, that keeps it so.
func (s *session) many(pages int) (bool, error) {
	closed, err := s.protected()
	return pages > 1 && !closed, err
}

// stamped is what do draws, in a space of that size.
func (s *session) stamped(wide, high float64, do func(*pen) error) (*stamp, error) {
	doc, err := s.in.FPDF_CreateNewDocument(&requests.FPDF_CreateNewDocument{})
	if err != nil {
		return nil, err
	}
	defer func() {
		if !s.stopped.Load() {
			_, _ = s.in.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
		}
	}()
	made, err := s.in.FPDFPage_New(&requests.FPDFPage_New{Document: doc.Document, Width: wide, Height: high})
	if err != nil {
		return nil, err
	}
	_, _ = s.in.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: made.Page})
	on := &session{ctx: s.ctx, in: s.in, doc: doc.Document, stopped: s.stopped, count: 1, marks: make([]bool, 1)}
	if err := on.draw(1, do); err != nil {
		return nil, err
	}
	out := &bounded{}
	_, err = s.in.FPDF_SaveAsCopy(&requests.FPDF_SaveAsCopy{Document: doc.Document, FileWriter: out, Flags: requests.SaveFlagNoIncremental})
	return &stamp{out.Bytes(), wide, high}, err
}

// stamp has the stamp t on page n, m saying where it goes as the page is seen.
func (p *pen) stamp(t *stamp, n int, m matrix) {
	if p.s.laid == nil {
		p.s.laid = make([][]laid, p.s.count)
	}
	p.s.laid[n-1] = append(p.s.laid[n-1], laid{t, m.then(p.view.up.back())})
}

// fill is the place of a stamp that fills b.
func (t *stamp) fill(b box) matrix {
	return matrix{A: float32(b.wide() / t.wide), D: float32(b.high() / t.high), E: float32(b.x0), F: float32(b.y0)}
}

// press lays the stamps on the pages of f.
func press(ctx context.Context, f *model.Context, pages [][]laid) error {
	made := map[*stamp]*types.IndirectRef{}
	before, err := f.StreamDictIndRef([]byte("q\n"))
	if err != nil {
		return err
	}
	for i, all := range pages {
		if len(all) == 0 {
			continue
		}
		for _, l := range all {
			if made[l.stamp] != nil {
				continue
			}
			if made[l.stamp], err = l.into(ctx, f); err != nil {
				return err
			}
		}
		if err := pressed(ctx, f, i+1, *before, all, made); err != nil {
			return err
		}
	}
	return nil
}

// pressed lays all on page n.
func pressed(ctx context.Context, f *model.Context, n int, before types.IndirectRef, all []laid, made map[*stamp]*types.IndirectRef) error {
	page, _, up, err := f.PageDict(ctx, n, false)
	if err != nil {
		return err
	}
	if page["Resources"] == nil {
		page["Resources"] = up.Resources
	}
	after := "\nQ\n"
	for _, l := range all {
		name, err := named(f, page, *made[l.stamp])
		if err != nil {
			return err
		}
		// no part of what the page says, for who hears it read
		after += fmt.Sprintf("/Artifact BMC q %f %f %f %f %f %f cm /%s Do Q EMC\n", l.m.A, l.m.B, l.m.C, l.m.D, l.m.E, l.m.F, name)
	}
	end, err := f.StreamDictIndRef([]byte(after))
	if err != nil {
		return err
	}
	return wrap(f, page, before, *end)
}

// wrap puts before and after what page draws two pieces more.
func wrap(f *model.Context, page types.Dict, before, after types.IndirectRef) error {
	was, err := f.Dereference(page["Contents"])
	if err != nil {
		return err
	}
	all, many := was.(types.Array)
	if !many && was != nil {
		all = types.Array{page["Contents"]}
	}
	out := append(types.Array{before}, all...)
	page["Contents"] = append(out, after)
	return nil
}

// named gives x a name on the page, and says it. What the page draws with may
// be shared with others: it gets its own.
func named(f *model.Context, page types.Dict, x types.IndirectRef) (string, error) {
	with, err := f.DereferenceDict(page["Resources"])
	if err != nil {
		return "", err
	}
	things, err := f.DereferenceDict(with["XObject"])
	if err != nil {
		return "", err
	}
	own, all := types.Dict{}, types.Dict{}
	maps.Copy(own, with)
	maps.Copy(all, things)
	name := "Stamp0"
	for i := 1; all[name] != nil; i++ {
		name = fmt.Sprintf("Stamp%d", i)
	}
	all[name] = x
	own["XObject"], page["Resources"] = all, own
	return name, nil
}

// into puts the drawing in f.
func (t *stamp) into(ctx context.Context, f *model.Context) (*types.IndirectRef, error) {
	conf, err := api.LoadConfiguration(api.ConfigurationOptions{Mode: api.ConfigurationModeStateless})
	if err != nil {
		return nil, err
	}
	from, err := api.ReadContext(ctx, bytes.NewReader(t.data), conf)
	if err != nil {
		return nil, err
	}
	if err := from.EnsurePageCount(); err != nil {
		return nil, err
	}
	page, _, _, err := from.PageDict(ctx, 1, false)
	if err != nil {
		return nil, err
	}
	content, err := from.PageContent(page, 1)
	if err != nil {
		return nil, err
	}
	c := &copying{from: from, to: f, made: map[int]types.IndirectRef{}}
	with, err := c.copy(page["Resources"], 0)
	if err != nil {
		return nil, err
	}
	x, err := f.NewStreamDictForBuf(content)
	if err != nil {
		return nil, err
	}
	x.InsertName("Type", "XObject")
	x.InsertName("Subtype", "Form")
	x.Insert("Resources", with)
	w, h := t.wide/10, t.high/10 // a letter may go a little out of its line
	x.Insert("BBox", types.NewNumberArray(-w, -h, t.wide+w, t.high+h))
	if err := x.Encode(); err != nil {
		return nil, err
	}
	return f.IndRefForNewObject(*x)
}

// copying puts pieces of a PDF in another.
type copying struct {
	from, to *model.Context
	made     map[int]types.IndirectRef // by their numbers in from
}

func (c *copying) copy(o types.Object, depth int) (types.Object, error) {
	if depth > maxDepth {
		return nil, errCircle
	}
	switch o := o.(type) {
	case types.IndirectRef:
		return c.follow(o, depth)
	case types.Dict:
		return c.dict(o, depth)
	case types.StreamDict:
		d, err := c.dict(o.Dict, depth)
		o.Dict = d
		return o, err
	case types.Array:
		out := make(types.Array, len(o))
		for i, x := range o {
			var err error
			if out[i], err = c.copy(x, depth+1); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	return o, nil
}

func (c *copying) dict(d types.Dict, depth int) (types.Dict, error) {
	out := types.Dict{}
	for k, x := range d {
		var err error
		if out[k], err = c.copy(x, depth+1); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (c *copying) follow(ref types.IndirectRef, depth int) (types.Object, error) {
	if to, ok := c.made[number(ref)]; ok {
		return to, nil
	}
	o, err := c.from.Dereference(ref)
	if err != nil {
		return nil, err
	}
	if o, err = c.copy(o, depth+1); err != nil {
		return nil, err
	}
	to, err := c.to.IndRefForNewObject(o)
	if err != nil {
		return nil, err
	}
	c.made[number(ref)] = *to
	return *to, nil
}
