// single.go: what a PDF holds many times, held once
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"crypto/sha256"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// single has f hold each font and picture one time: some programs put in the
// same font for each way it is used, more than half of what the PDF weighs
// (31/12). All else may be changed by itself later, and stays.
func (s *session) single(f *model.Context) (map[int]bool, error) {
	gone := map[int]bool{}
	// a picture is the same as another only once what they are seen through is
	for range 2 {
		same, err := s.twins(f, gone)
		if err != nil || len(same) == 0 {
			return gone, err
		}
		if err := s.repoint(f, same); err != nil {
			return nil, err
		}
		for n := range same {
			gone[n] = true
		}
	}
	return gone, nil
}

// repoint has all in f call what is in same by the other.
func (s *session) repoint(f *model.Context, same map[int]types.IndirectRef) error {
	for _, n := range sorted(f) {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		e := f.Table[n]
		if e == nil || e.Free {
			continue
		}
		o, err := f.Dereference(*types.NewIndirectRef(n, generation(e)))
		if err != nil {
			return err
		}
		e.Object = pointed(o, same)
	}
	return nil
}

// twins are the pieces that are the same as one before, with which that is.
func (s *session) twins(f *model.Context, gone map[int]bool) (map[int]types.IndirectRef, error) {
	first, same := map[[sha256.Size]byte]types.IndirectRef{}, map[int]types.IndirectRef{}
	for _, n := range sorted(f) {
		if err := s.ctx.Err(); err != nil {
			return nil, err
		}
		e := f.Table[n]
		d, ok := repeatable(e)
		if !ok || gone[n] {
			continue
		}
		says := d.Dict.Clone().(types.Dict)
		delete(says, "Length") // it may be told elsewhere
		h := sha256.New()
		_, _ = h.Write([]byte(says.PDFString() + "\x00"))
		_, _ = h.Write(d.Raw)
		sum := [sha256.Size]byte(h.Sum(nil))
		if was, ok := first[sum]; ok {
			same[n] = was
		} else {
			first[sum] = *types.NewIndirectRef(n, generation(e))
		}
	}
	return same, nil
}

// repeatable is the font or picture e is, which may be held once for all.
func repeatable(e *model.XRefTableEntry) (types.StreamDict, bool) {
	if e == nil || e.Free {
		return types.StreamDict{}, false
	}
	d, ok := e.Object.(types.StreamDict)
	return d, ok && (d.Image() || fontFile(d.Dict))
}

// fontFile: d says of itself what the letters of a font do.
func fontFile(d types.Dict) bool {
	kind, _ := d["Subtype"].(types.Name)
	return d["Length1"] != nil || kind == "Type1C" || kind == "CIDFontType0C" || kind == "OpenType"
}

func generation(e *model.XRefTableEntry) int {
	if e.Generation == nil {
		return 0
	}
	return *e.Generation
}

// pointed is o with what it calls by a number in same called by the other.
func pointed(o types.Object, same map[int]types.IndirectRef) types.Object {
	switch o := o.(type) {
	case types.IndirectRef:
		if to, ok := same[o.ObjectNumber.Value()]; ok {
			return to
		}
	case types.Array:
		for i := range o {
			o[i] = pointed(o[i], same)
		}
	case types.Dict:
		for k := range o {
			o[k] = pointed(o[k], same)
		}
	case types.StreamDict:
		pointed(o.Dict, same)
	}
	return o
}
