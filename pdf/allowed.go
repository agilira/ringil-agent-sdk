// allowed.go: the PDFs that are not to be changed, and what is said of others
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"compress/zlib"
	stderrors "errors"
	"io"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// allowed refuses what the author of the PDF locked, and what would undo a
// digital signature unless the user said so.
func (s *session) allowed(changes []Change, o Options) error {
	if err := s.permitted(changes); err != nil {
		return err
	}
	if err := s.shown(); err != nil {
		return err
	}
	signed, err := s.signed()
	if err != nil || !signed {
		return err
	}
	if !o.Unsign {
		return errors.New(ErrSigned, "This PDF is digitally signed: any change makes the signature no longer valid. Tell the user, and change it only if they say so.")
	}
	s.notes = append(s.notes, "The digital signature is no longer valid in this copy; it is in the one the user has.")
	return nil
}

// permitted refuses what the author of the PDF locked.
func (s *session) permitted(changes []Change) error {
	may, err := s.in.FPDF_GetDocPermissions(&requests.FPDF_GetDocPermissions{Document: s.doc})
	if err != nil {
		return err
	}
	notes := may.ModifyContents || may.AddOrModifyTextAnnotations
	can := map[string]bool{
		"fill":      notes || may.FillInInteractiveFormFields || may.FillInExistingInteractiveFormFields,
		"write":     may.ModifyContents,
		"picture":   may.ModifyContents,
		"watermark": may.ModifyContents,
		"highlight": notes,
		"comment":   notes,
	}
	for _, c := range changes {
		ok, known := can[c.Action]
		if !known { // the pages
			ok = may.ModifyContents || may.AssembleDocument
		}
		if !ok {
			return errors.New(ErrLocked, "Whoever made this PDF locked it against this change. Tell the user: they can ask for an unlocked one.")
		}
	}
	return nil
}

// shown refuses a form of Adobe's own kind (XFA): its pages say only that
// another program is needed, and what was filled in would be lost. Of a file
// the engine had to mend the user is told.
func (s *session) shown() error {
	f, err := s.form(false)
	if err != nil {
		return err
	}
	if f.Dynamic {
		return errors.New(ErrLocked, "This PDF is a form of a kind that only Adobe's own programs show and change: changed here, what is in it would be lost. Nothing was written. Tell the user: they can open it there and print it as a PDF, and that one can be changed.")
	}
	ok, err := s.in.FPDF_DocumentHasValidCrossReferenceTable(&requests.FPDF_DocumentHasValidCrossReferenceTable{Document: s.doc})
	if err == nil && !ok.DocumentHasValidCrossReferenceTable || s.spoiled() {
		s.notes = append(s.notes, "The PDF given is damaged: it was mended as well as it could be, and something may be missing from it already. Tell the user.")
	}
	return nil
}

// parsed is the PDF as pdfcpu reads it, nil when it does not.
func (s *session) parsed() *model.Context {
	if s.read {
		return s.file
	}
	s.read = true
	conf, err := api.LoadConfiguration(api.ConfigurationOptions{Mode: api.ConfigurationModeStateless})
	if err != nil {
		return nil
	}
	conf.PreserveInfoDict = true // written by levelled: who made it, and when, stay
	if f, err := api.ReadContext(s.ctx, s.given, conf); err == nil {
		s.file = f
	}
	return s.file
}

// signed: someone signed the PDF; a field yet to be signed is no signature,
// nor are the rights Adobe signs in a form it lets Reader save. The engine
// counts only the fields that are under no other (audit 31/12).
func (s *session) signed() (bool, error) {
	kind, err := s.in.FPDF_GetFormType(&requests.FPDF_GetFormType{Document: s.doc})
	if err != nil || kind.FormType == enums.FPDF_FORMTYPE_NONE {
		return false, err
	}
	f := s.parsed()
	if f == nil {
		n, err := s.in.FPDF_GetSignatureCount(&requests.FPDF_GetSignatureCount{Document: s.doc})
		return err == nil && n.Count > 0, err
	}
	root, err := f.Catalog()
	if err != nil {
		return false, nil
	}
	form, err := f.DereferenceDict(root["AcroForm"])
	if err != nil {
		return false, nil
	}
	return (&tidying{ctx: s.ctx, f: f}).signed(form["Fields"], false, 0)
}

// signed: one of the fields at o is signed, or one under them; sig says that
// they are of signatures.
func (t *tidying) signed(o types.Object, sig bool, depth int) (bool, error) {
	if err := t.step(depth, maxDepth); err != nil {
		return false, err
	}
	all, _ := t.f.DereferenceArray(o) // no list of fields: none that is signed
	for _, o := range all {
		field, err := t.f.DereferenceDict(o)
		if err != nil {
			continue
		}
		its := sig // a field that is not there has nothing, below
		if kind := field.NameEntry("FT"); kind != nil {
			its = *kind == "Sig"
		}
		if its && t.valued(field) {
			return true, nil
		}
		if under, err := t.signed(field["Kids"], its, depth+1); err != nil || under {
			return under, err
		}
	}
	return false, nil
}

// valued: the field of a signature holds one.
func (t *tidying) valued(field types.Dict) bool {
	value, err := t.f.DereferenceDict(field["V"])
	return err == nil && value["Contents"] != nil
}

// spoiled: a packed piece of the PDF is not as it was packed. The engine
// leaves it out, and says nothing.
func (s *session) spoiled() bool {
	f := s.parsed()
	if f == nil {
		return false // closed, or made in a way not read: not known
	}
	left := int64(maxOut)
	for _, e := range f.Table {
		if e == nil || e.Free || left <= 0 {
			continue
		}
		n, whole := unpacked(e.Object, left)
		if left -= n; !whole {
			return true
		}
	}
	return false
}

// unpacked is how much the packed piece o holds, up to most, and whether it is
// whole; one that only ends early is, as every reader takes it.
func unpacked(o types.Object, most int64) (int64, bool) {
	d, ok := o.(types.StreamDict)
	if !ok || len(d.FilterPipeline) != 1 || d.FilterPipeline[0].Name != "FlateDecode" {
		return 0, true
	}
	z, err := zlib.NewReader(bytes.NewReader(d.Raw))
	var n int64
	if err == nil {
		defer func() { _ = z.Close() }()
		n, err = io.Copy(io.Discard, io.LimitReader(z, most))
	}
	return n, err == nil || stderrors.Is(err, io.ErrUnexpectedEOF) || stderrors.Is(err, io.EOF)
}
