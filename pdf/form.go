// form.go: a PDF's form read
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"context"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

// Kinds of field.
const (
	Text   = "text"
	Box    = "box"    // yes or no
	Choice = "choice" // one of its options
)

// Field is one of a form.
type Field struct {
	Name    string
	Label   string // what it is, as its author says it; often ""
	Near    string // the words printed by it, when it has no label
	Kind    string
	Page    int
	Value   string
	Options []string
	Most    int // the characters it takes at most; 0 for any
	// Fixed: only shown, not to be written.
	Fixed bool
	// Computed: a script of the form's works it out in Acrobat; here it is
	// written as the others.
	Computed bool
	on       string // what a box stands for
}

// Form is what there is to fill in.
type Form struct {
	Fields []Field
	// Dynamic: a form of Adobe's own kind (XFA), that no other program
	// shows nor fills in.
	Dynamic bool
}

// ReadForm is the form of the PDF r, empty for none.
func ReadForm(ctx context.Context, r io.ReaderAt, size int64) (Form, error) {
	return with(ctx, r, size, func(s *session) (Form, error) { return s.form(true) })
}

// form is the form there is, empty for none; near, with the words by its
// fields, that take time.
func (s *session) form(near bool) (Form, error) {
	kind, err := s.in.FPDF_GetFormType(&requests.FPDF_GetFormType{Document: s.doc})
	if err != nil || kind.FormType == enums.FPDF_FORMTYPE_NONE {
		return Form{}, err
	}
	var f Form
	var views views
	err = s.widgets(func(w widget) error {
		x := w.read()
		if near && x.Label == "" && x.Kind != "" {
			x.Near = views.near(w)
		}
		f.add(x)
		return nil
	})
	for i := range f.Fields {
		f.Fields[i].on = "" // only to tell boxes of one name apart
	}
	f.Dynamic = len(f.Fields) == 0 && kind.FormType == enums.FPDF_FORMTYPE_XFA_FULL
	return f, err
}

// views is the page last looked at, for the words by its fields.
type views struct {
	page int
	seen *layout // nil when it could not be read
}

// near is what is printed by w; of a button of a choice, with what it stands
// for.
func (v *views) near(w widget) string {
	if v.page != w.n {
		v.page, v.seen = w.n, nil
		l, err := w.s.viewOf(w.page, w.n)
		if err == nil && w.s.glyphsOf(w.page, l) == nil {
			v.seen = l
		}
	}
	r, err := w.s.in.FPDFAnnot_GetRect(&requests.FPDFAnnot_GetRect{Annotation: w.note})
	if v.seen == nil || err != nil {
		return ""
	}
	b := box{float64(r.Rect.Left), float64(r.Rect.Bottom), float64(r.Rect.Right), float64(r.Rect.Top)}.through(v.seen.up)
	button := w.kind == enums.FPDF_FORMFIELD_TYPE_RADIOBUTTON
	said := v.seen.near(b, button || w.kind == enums.FPDF_FORMFIELD_TYPE_CHECKBOX)
	if button && said != "" {
		return w.export() + " = " + said
	}
	return said
}

// add adds a field; the buttons of one choice are one field, and a field
// seen in several places is said once.
func (f *Form) add(x Field) {
	if x.Kind == "" || x.Name == "" {
		return
	}
	at := slices.IndexFunc(f.Fields, func(y Field) bool { return y.Name == x.Name })
	if at < 0 {
		f.Fields = append(f.Fields, x)
		return
	}
	f.Fields[at].join(x)
}

// join adds what another place of the same field says.
func (y *Field) join(x Field) {
	y.alike(&x)
	for _, o := range x.Options {
		if !slices.Contains(y.Options, o) {
			y.Options = append(y.Options, o)
		}
	}
	if y.Value == "" {
		y.Value = x.Value
	}
	if x.Kind == Choice && x.Near != "" && len(y.Near) < 1000 && !strings.Contains(y.Near, x.Near) {
		y.Near = strings.TrimPrefix(y.Near+"; "+x.Near, "; ")
	}
}

// alike makes boxes of one name that stand for different things, M or F, one
// choice.
func (y *Field) alike(x *Field) {
	if y.Kind == Box && x.Kind == Box && x.on != y.on {
		y.choice()
	}
	if y.Kind == Choice && x.Kind == Box {
		x.choice()
	}
}

// choice makes of a box one of those of a choice.
func (y *Field) choice() {
	y.Kind, y.Options = Choice, []string{y.on}
	if y.Value != "" {
		y.Value = y.on
	}
	if y.Near != "" {
		y.Near = y.on + " = " + y.Near
	}
}

// widget is a place on a page where a field is written.
type widget struct {
	s    *session
	form references.FPDF_FORMHANDLE
	page requests.Page
	n    int // its page, from 1
	note references.FPDF_ANNOTATION
	kind enums.FPDF_FORMFIELD_TYPE
}

// widgets gives do every place of the form, page after page.
func (s *session) widgets(do func(widget) error) (err error) {
	var now references.FPDF_PAGE
	form, err := s.in.FPDFDOC_InitFormFillEnvironment(&requests.FPDFDOC_InitFormFillEnvironment{Document: s.doc, FormFillInfo: quiet(&now)})
	if err != nil {
		return err
	}
	defer s.after(&err, func() error {
		_, err := s.in.FPDFDOC_ExitFormFillEnvironment(&requests.FPDFDOC_ExitFormFillEnvironment{FormHandle: form.FormHandle})
		return err
	})
	for n := 1; n <= s.count; n++ {
		if err = s.widgetsOf(form.FormHandle, n, &now, do); err != nil {
			return err
		}
	}
	return nil
}

// after closes something, unless the engine was stopped; its error is told
// where there was none before.
func (s *session) after(err *error, closes func() error) {
	if s.stopped.Load() {
		return
	}
	if e := closes(); *err == nil {
		*err = e
	}
}

// widgetsOf gives do the places on page n.
func (s *session) widgetsOf(form references.FPDF_FORMHANDLE, n int, now *references.FPDF_PAGE, do func(widget) error) (err error) {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	got, err := s.in.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: s.doc, Index: n - 1})
	if err != nil {
		return err
	}
	defer s.after(&err, func() error {
		_, err := s.in.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: got.Page})
		return err
	})
	*now = got.Page
	page := requests.Page{ByReference: &got.Page}
	if _, err := s.in.FORM_OnAfterLoadPage(&requests.FORM_OnAfterLoadPage{Page: page, FormHandle: form}); err != nil {
		return err
	}
	defer s.after(&err, func() error {
		_, err := s.in.FORM_OnBeforeClosePage(&requests.FORM_OnBeforeClosePage{Page: page, FormHandle: form})
		return err
	})
	return s.widgetsAt(widget{s: s, form: form, page: page, n: n}, do)
}

// widgetsAt gives do the places on w's page, open.
func (s *session) widgetsAt(w widget, do func(widget) error) error {
	count, err := s.in.FPDFPage_GetAnnotCount(&requests.FPDFPage_GetAnnotCount{Page: w.page})
	if err != nil {
		return err
	}
	for i := range count.Count {
		if err := s.widgetAt(w, i, do); err != nil {
			return err
		}
	}
	return nil
}

// widgetAt gives do the i-th note of w's page, when it is a field's place.
func (s *session) widgetAt(w widget, i int, do func(widget) error) error {
	got, err := s.in.FPDFPage_GetAnnot(&requests.FPDFPage_GetAnnot{Page: w.page, Index: i})
	if err != nil {
		return nil // a damaged one: the others are still read
	}
	w.note = got.Annotation
	defer func() { _, _ = s.in.FPDFPage_CloseAnnot(&requests.FPDFPage_CloseAnnot{Annotation: w.note}) }()
	is, err := s.in.FPDFAnnot_GetSubtype(&requests.FPDFAnnot_GetSubtype{Annotation: w.note})
	if err != nil || is.Subtype != enums.FPDF_ANNOT_SUBTYPE_WIDGET {
		return nil
	}
	kind, err := s.in.FPDFAnnot_GetFormFieldType(&requests.FPDFAnnot_GetFormFieldType{FormHandle: w.form, Annotation: w.note})
	if err != nil {
		return nil
	}
	w.kind = kind.FormFieldType
	return do(w)
}

// quiet answers the engine's calls for a form no one looks at. Each is
// given: one left out, the engine calls all the same and breaks (30/12).
func quiet(now *references.FPDF_PAGE) structs.FPDF_FORMFILLINFO {
	timers := 0
	return structs.FPDF_FORMFILLINFO{
		FFI_Invalidate:         func(references.FPDF_PAGE, float64, float64, float64, float64) {},
		FFI_OutputSelectedRect: func(references.FPDF_PAGE, float64, float64, float64, float64) {},
		FFI_SetCursor:          func(enums.FXCT) {},
		FFI_SetTimer:           func(int, func(int)) int { timers++; return timers },
		FFI_KillTimer:          func(int) {},
		FFI_GetLocalTime: func() structs.FPDF_SYSTEMTIME {
			t := time.Now()
			return structs.FPDF_SYSTEMTIME{Year: uint16(t.Year()), Month: uint16(t.Month()), DayOfWeek: uint16(t.Weekday()), Day: uint16(t.Day()), Hour: uint16(t.Hour()), Minute: uint16(t.Minute()), Second: uint16(t.Second())} // #nosec G115 -- a date's parts
		},
		FFI_OnChange:           func() {},
		FFI_GetPage:            func(references.FPDF_DOCUMENT, int) *references.FPDF_PAGE { return now },
		FFI_GetCurrentPage:     func(references.FPDF_DOCUMENT) *references.FPDF_PAGE { return now },
		FFI_GetRotation:        func(references.FPDF_PAGE) enums.FPDF_PAGE_ROTATION { return 0 },
		FFI_ExecuteNamedAction: func(string) {},
		FFI_SetTextFieldFocus:  func(string, bool) {},
	}
}

func (w widget) name() string {
	r, err := w.s.in.FPDFAnnot_GetFormFieldName(&requests.FPDFAnnot_GetFormFieldName{FormHandle: w.form, Annotation: w.note})
	if err != nil {
		return ""
	}
	return r.FormFieldName
}

func (w widget) value() string {
	r, err := w.s.in.FPDFAnnot_GetFormFieldValue(&requests.FPDFAnnot_GetFormFieldValue{FormHandle: w.form, Annotation: w.note})
	if err != nil {
		return ""
	}
	return newlines.Replace(r.FormFieldValue)
}

var newlines = strings.NewReplacer("\r\n", "\n", "\r", "\n")

func (w widget) checked() bool {
	r, err := w.s.in.FPDFAnnot_IsChecked(&requests.FPDFAnnot_IsChecked{FormHandle: w.form, Annotation: w.note})
	return err == nil && r.IsChecked
}

// export is what a button of a choice stands for.
func (w widget) export() string {
	r, err := w.s.in.FPDFAnnot_GetFormFieldExportValue(&requests.FPDFAnnot_GetFormFieldExportValue{FormHandle: w.form, Annotation: w.note})
	if err != nil {
		return ""
	}
	return r.Value
}

func (w widget) fixed() bool {
	r, err := w.s.in.FPDFAnnot_GetFormFieldFlags(&requests.FPDFAnnot_GetFormFieldFlags{FormHandle: w.form, Annotation: w.note})
	return err == nil && r.Flags&enums.FPDF_FORMFLAG_READONLY != 0
}

func (w widget) options() []string {
	c, err := w.s.in.FPDFAnnot_GetOptionCount(&requests.FPDFAnnot_GetOptionCount{FormHandle: w.form, Annotation: w.note})
	if err != nil {
		return nil
	}
	var out []string
	for i := range c.OptionCount {
		l, err := w.s.in.FPDFAnnot_GetOptionLabel(&requests.FPDFAnnot_GetOptionLabel{FormHandle: w.form, Annotation: w.note, Index: i})
		if err != nil {
			return nil // their places would no longer be told apart
		}
		out = append(out, l.OptionLabel)
	}
	return out
}

// chosen are the options taken, as they are shown: the value kept in the
// file is often a code of its own. A list one writes in may hold none.
func (w widget) chosen(options []string) string {
	var out []string
	for i, o := range options {
		if w.takes(i) {
			out = append(out, o)
		}
	}
	if len(out) == 0 {
		return w.value()
	}
	return strings.Join(out, ", ")
}

func (w widget) takes(option int) bool {
	r, err := w.s.in.FPDFAnnot_IsOptionSelected(&requests.FPDFAnnot_IsOptionSelected{FormHandle: w.form, Annotation: w.note, Index: option})
	return err == nil && r.IsOptionSelected
}

// most is how many characters a text takes at most, when it is said.
func (w widget) most() int {
	r, err := w.s.in.FPDFAnnot_GetNumberValue(&requests.FPDFAnnot_GetNumberValue{Annotation: w.note, Key: "MaxLen"})
	if err != nil {
		return 0
	}
	return max(int(r.Value), 0)
}

// read is the field at w; of no Kind for what is not written in: a button
// that does something, a signature.
func (w widget) read() Field {
	f := Field{Name: w.name(), Page: w.n, Fixed: w.fixed()}
	if l, err := w.s.in.FPDFAnnot_GetFormFieldAlternateName(&requests.FPDFAnnot_GetFormFieldAlternateName{FormHandle: w.form, Annotation: w.note}); err == nil {
		f.Label = l.FormFieldAlternateName
	}
	if js, err := w.s.in.FPDFAnnot_GetFormAdditionalActionJavaScript(&requests.FPDFAnnot_GetFormAdditionalActionJavaScript{FormHandle: w.form, Annotation: w.note, Event: enums.FPDF_ANNOT_AACTION_CALCULATE}); err == nil {
		f.Computed = js.FormAdditionalActionJavaScript != ""
	}
	switch w.kind {
	case enums.FPDF_FORMFIELD_TYPE_TEXTFIELD:
		f.Kind, f.Value, f.Most = Text, w.value(), w.most()
	case enums.FPDF_FORMFIELD_TYPE_CHECKBOX:
		f.Kind, f.on = Box, w.export()
		if w.checked() {
			f.Value = "yes"
		}
	case enums.FPDF_FORMFIELD_TYPE_RADIOBUTTON:
		f.Kind, f.Options = Choice, []string{w.export()}
		if w.checked() {
			f.Value = w.export()
		}
	case enums.FPDF_FORMFIELD_TYPE_COMBOBOX, enums.FPDF_FORMFIELD_TYPE_LISTBOX:
		f.Kind, f.Options = Choice, w.options()
		f.Value = w.chosen(f.Options)
	}
	return f
}

// Fields says how many fields to fill in the PDF r has.
func Fields(ctx context.Context, r io.ReaderAt, size int64) (int, error) {
	return with(ctx, r, size, func(s *session) (int, error) {
		f, err := s.form(false)
		return len(f.Fields), err
	})
}
