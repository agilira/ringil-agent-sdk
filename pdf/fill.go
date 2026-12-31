// fill.go: a PDF's form filled in
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/responses"
	"golang.org/x/text/encoding/charmap"
)

// asked is a Value while the form is gone through.
type asked struct {
	Value
	found, done bool
	most        int      // the characters its field takes, 0 for any
	options     []string // the buttons of a choice, seen so far
	choice      bool     // several boxes have its name: one of them is meant
}

// shorten is said of a text too long for its place.
const shorten = "Words may be said shorter; a number, a code or a name never is: leave its place empty, and ask the user."

// fill writes the fields, and the blanks of a form with none. Each is read
// back at once: a text cut to the field's length, or a choice not taken, is
// an error, never a file.
func (s *session) fill(c Change) error {
	values := c.Fields
	if len(values) == 0 {
		return errors.New(ErrInput, "Say the fields to fill in, each with its value.")
	}
	todo := make([]*asked, len(values))
	for i, v := range values {
		if slices.ContainsFunc(values[:i], func(x Value) bool { return x.Name == v.Name }) {
			return errors.New(ErrInput, strconv.Quote(v.Name)+" is given twice.")
		}
		todo[i] = &asked{Value: v}
	}
	if err := s.choices(todo); err != nil {
		return err
	}
	names, err := s.fillFields(todo)
	if err != nil {
		return err
	}
	blanks := make([]Value, 0, len(todo))
	todo = slices.DeleteFunc(todo, func(a *asked) bool {
		if _, _, ok := blankNumber(a.Name); a.found || !ok {
			return false
		}
		blanks = append(blanks, a.Value)
		return true
	})
	if err := missed(todo, names); err != nil {
		return err
	}
	s.noteFull(todo)
	return s.fillBlanks(blanks)
}

// choices finds which of todo are boxes of one name that stand for
// different things.
func (s *session) choices(todo []*asked) error {
	f, err := s.form(false)
	if err != nil {
		return err
	}
	for _, a := range todo {
		a.choice = slices.ContainsFunc(f.Fields, func(x Field) bool { return x.Name == a.Name && x.Kind == Choice })
	}
	return nil
}

// noteFull has the numbers that fill their places to the last character
// checked against what the user gave: a model cut an EIN to make it fit
// (31/12).
func (s *session) noteFull(todo []*asked) {
	var full []string
	for _, a := range todo {
		if n := len([]rune(a.Value.Value)); a.most > 1 && n == a.most && strings.ContainsAny(a.Value.Value, "0123456789") {
			full = append(full, strconv.Quote(a.Value.Value))
		}
	}
	if len(full) > 0 {
		s.notes = append(s.notes, "Filled to the last character: "+strings.Join(full, ", ")+". Count what the user gave: if it was longer, this is a number cut, and wrong. Make the PDF again with those fields left empty, and ask the user.")
	}
}

// fillFields writes those of todo that are fields, and gives the names of
// all there are.
func (s *session) fillFields(todo []*asked) ([]string, error) {
	var names, sums []string
	kind, err := s.in.FPDF_GetFormType(&requests.FPDF_GetFormType{Document: s.doc})
	if err != nil || kind.FormType == enums.FPDF_FORMTYPE_NONE {
		return nil, err
	}
	err = s.widgets(func(w widget) error {
		f := w.read()
		if f.Kind == "" {
			return nil
		}
		names = append(names, f.Name)
		at := slices.IndexFunc(todo, func(a *asked) bool { return a.Name == f.Name })
		if at < 0 {
			if f.Computed {
				sums = append(sums, f.Name)
			}
			return nil
		}
		todo[at].most = f.Most
		todo[at].options = append(todo[at].options, f.Options...)
		return w.fill(todo[at], f)
	})
	if sums = unique(sums); len(sums) > 0 && len(names) > len(sums) {
		s.notes = append(s.notes, "Acrobat works out by itself these fields, that were not filled in here: "+strings.Join(sums[:min(12, len(sums))], ", ")+". Work them out and write them too, unless they do not count.")
	}
	return names, err
}

// missed is an error for the first field not written.
func missed(todo []*asked, names []string) error {
	for _, a := range todo {
		switch {
		case !a.found && len(names) == 0:
			return errors.New(ErrInput, strconv.Quote(a.Name)+" is no blank of this PDF, which has no fields to fill in: give the number of a blank, such as 1.5, as read.")
		case !a.found:
			return errors.New(ErrInput, "There is no field "+strconv.Quote(a.Name)+". The nearest names: "+strings.Join(nearest(a.Name, names), ", ")+".")
		case !a.done:
			return errors.New(ErrInput, strconv.Quote(a.Value.Value)+" is not a choice of "+strconv.Quote(a.Name)+": "+strings.Join(unique(a.options), ", ")+".")
		}
	}
	return nil
}

// unique keeps each string once, in its first order.
func unique(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// nearest are the names most like name, five at most.
func nearest(name string, names []string) []string {
	names = unique(names)
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return strings.ContainsRune(" ._-[]", r) })
	score := func(n string) int {
		hits := 0
		for _, w := range words {
			if strings.Contains(strings.ToLower(n), w) {
				hits++
			}
		}
		return hits
	}
	slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(score(b), score(a)) })
	out := names[:min(5, len(names))]
	for i, n := range out {
		out[i] = strconv.Quote(n)
	}
	return out
}

// fill writes a in the place w of its field f.
func (w widget) fill(a *asked, f Field) error {
	a.found = true
	if f.Fixed {
		return errors.New(ErrInput, strconv.Quote(a.Name)+" is only shown: it cannot be written.")
	}
	w.s.marks[w.n-1] = true
	switch w.kind {
	case enums.FPDF_FORMFIELD_TYPE_CHECKBOX:
		if !a.choice {
			return w.tick(a)
		}
		return w.pick(a)
	case enums.FPDF_FORMFIELD_TYPE_RADIOBUTTON:
		return w.pick(a)
	case enums.FPDF_FORMFIELD_TYPE_TEXTFIELD:
		return w.write(a)
	}
	return w.choose(a, f)
}

// pick presses the button w, when it is the one asked for.
func (w widget) pick(a *asked) error {
	if w.kind == enums.FPDF_FORMFIELD_TYPE_CHECKBOX {
		a.options = append(a.options, w.export())
	}
	if a.done || w.export() != a.Value.Value {
		return nil
	}
	a.done = true
	return w.press(a, true)
}

// tick sets a box as asked.
func (w widget) tick(a *asked) error {
	yes := strings.EqualFold(a.Value.Value, "yes")
	if !yes && !strings.EqualFold(a.Value.Value, "no") {
		return errors.New(ErrInput, strconv.Quote(a.Name)+" is a box: its value is yes or no.")
	}
	a.done = true
	return w.press(a, yes)
}

// press presses a button until it is on, or off, as wanted.
func (w widget) press(a *asked, on bool) error {
	if w.checked() == on {
		return nil
	}
	if err := w.focus(); err != nil {
		return err
	}
	_, _ = w.s.in.FORM_OnChar(&requests.FORM_OnChar{FormHandle: w.form, Page: w.page, NChar: ' '})
	w.leave()
	if w.checked() != on {
		return errors.New(ErrInput, strconv.Quote(a.Name)+" does not take "+strconv.Quote(a.Value.Value)+".")
	}
	return nil
}

// focus goes in the field; nothing is kept until leave.
func (w widget) focus() error {
	_, err := w.s.in.FORM_SetFocusedAnnot(&requests.FORM_SetFocusedAnnot{FormHandle: w.form, Annotation: w.note})
	return err
}

// leave has what was written kept. It answers with an error where no field
// was left, as when the field left itself.
func (w widget) leave() {
	_, _ = w.s.in.FORM_ForceToKillFocus(&requests.FORM_ForceToKillFocus{FormHandle: w.form})
}

// write writes a text, all of it or an error.
func (w widget) write(a *asked) error {
	again := a.done
	a.done = true
	want := newlines.Replace(a.Value.Value)
	if again && w.value() == want {
		return w.fits(a.Name, want) // written in another place of the field: here there may be less room
	}
	if err := unseen(a.Name, want); err != nil || w.value() == want {
		return err
	}
	if err := w.focus(); err != nil {
		return err
	}
	if err := w.replace(want); err != nil {
		return err
	}
	w.leave()
	if w.value() == want {
		return w.fits(a.Name, want)
	}
	return cut(a.Name, want, w.value())
}

// cut is the error for a field that holds got of what it was given.
func cut(name, want, got string) error {
	if got != "" && strings.HasPrefix(want, got) {
		return errors.New(ErrInput, strconv.Quote(name)+" takes "+strconv.Itoa(len([]rune(got)))+" characters at most, and "+strconv.Quote(want)+" has "+strconv.Itoa(len([]rune(want)))+". It is never cut, not by you either: leave this field empty, and ask the user.")
	}
	return errors.New(ErrInput, strconv.Quote(name)+" does not take "+strconv.Quote(want)+": it would hold "+strconv.Quote(got)+".")
}

// unseen is an error for letters the engine keeps in a field but does not
// draw: who reads the page would find a hole (audit 31/12).
func unseen(name, text string) error {
	var none []string
	for _, r := range text {
		if _, ok := charmap.Windows1252.EncodeRune(r); !ok && !slices.Contains(none, string(r)) {
			none = append(none, string(r))
		}
	}
	if len(none) == 0 {
		return nil
	}
	return errors.New(ErrInput, "The field "+strconv.Quote(name)+" would not show "+strings.Join(none, " ")+". Leave it empty, and put the text over it with write: in find the words printed by the field, in at the side it is on. Never change the letters of a name.")
}

// fits is an error when the text just written shows only in part: the field
// holds it all, but who reads the page, or prints it, does not see it.
func (w widget) fits(name, text string) error {
	r, err := w.s.in.FPDFAnnot_GetRect(&requests.FPDFAnnot_GetRect{Annotation: w.note})
	if err != nil {
		return err
	}
	seen, err := w.shown()
	if err != nil || len(seen) == 0 {
		return err
	}
	wide, high := float32(r.Rect.Right-r.Rect.Left), float32(r.Rect.Top-r.Rect.Bottom)
	// a field turned on its side is measured as it is written
	if seen.within(wide, high) || seen.within(high, wide) {
		return nil
	}
	return errors.New(ErrInput, strconv.Quote(text)+" does not fit in "+strconv.Quote(name)+": it would be seen cut. About "+strconv.Itoa(seen.room(wide, high, len([]rune(text))))+" characters do. "+shorten)
}

// lines are where the lines of a field's text are, from its corner.
type lines []responses.FPDFPageObj_GetBounds

// shown are the lines of the field's text.
func (w widget) shown() (lines, error) {
	n, err := w.s.in.FPDFAnnot_GetObjectCount(&requests.FPDFAnnot_GetObjectCount{Annotation: w.note})
	if err != nil {
		return nil, err
	}
	var out lines
	for i := range n.Count {
		o, err := w.s.in.FPDFAnnot_GetObject(&requests.FPDFAnnot_GetObject{Annotation: w.note, Index: i})
		if err != nil {
			return nil, err
		}
		is, err := w.s.in.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: o.PageObject})
		if err != nil {
			return nil, err
		}
		if is.Type != enums.FPDF_PAGEOBJ_TEXT {
			continue
		}
		if b, err := w.s.in.FPDFPageObj_GetBounds(&requests.FPDFPageObj_GetBounds{PageObject: o.PageObject}); err == nil { // a line of spaces has none
			out = append(out, *b)
		}
	}
	return out, nil
}

// within: the lines are in a field of that size, but for a hair.
func (l lines) within(wide, high float32) bool {
	const hair = 1.5
	return !slices.ContainsFunc(l, func(b responses.FPDFPageObj_GetBounds) bool {
		return b.Left < -hair || b.Bottom < -hair || b.Right > wide+hair || b.Top > high+hair
	})
}

// room is about how many of the chars characters fit.
func (l lines) room(wide, high float32, chars int) int {
	part := float32(1)
	for _, b := range l {
		part = min(part, wide/(b.Right-b.Left))
	}
	if part == 1 { // too many lines
		in := 0
		for _, b := range l {
			if b.Bottom >= 0 && b.Top <= high {
				in++
			}
		}
		part = float32(in) / float32(len(l))
	}
	return int(part * float32(chars) * 0.95)
}

// replace puts text in the place of all the field in focus holds.
func (w widget) replace(text string) error {
	if _, err := w.s.in.FORM_SelectAllText(&requests.FORM_SelectAllText{FormHandle: w.form, Page: w.page}); err != nil {
		return err
	}
	_, err := w.s.in.FORM_ReplaceSelection(&requests.FORM_ReplaceSelection{FormHandle: w.form, Page: w.page, Text: text})
	return err
}

// choose takes one of a list's options.
func (w widget) choose(a *asked, f Field) error {
	at := slices.Index(f.Options, a.Value.Value)
	if at < 0 {
		return errors.New(ErrInput, strconv.Quote(a.Value.Value)+" is not a choice of "+strconv.Quote(a.Name)+": "+strings.Join(f.Options[:min(30, len(f.Options))], ", ")+".")
	}
	a.done = true
	if err := w.focus(); err != nil {
		return err
	}
	if err := w.take(at); err != nil {
		return err
	}
	w.leave()
	if w.chosen(f.Options) != a.Value.Value {
		return errors.New(ErrInput, strconv.Quote(a.Name)+" does not take "+strconv.Quote(a.Value.Value)+".")
	}
	return nil
}

// The keys that go through a list.
const (
	keyHome = enums.FWL_VKEY_Home
	keyDown = enums.FWL_VKEY_Down
)

// take takes one option alone. In a list that may hold many the keys do
// it: go-pdfium 1.22 takes an option also when told to leave it (30/12).
func (w widget) take(option int) error {
	if w.kind != enums.FPDF_FORMFIELD_TYPE_LISTBOX {
		_, err := w.s.in.FORM_SetIndexSelected(&requests.FORM_SetIndexSelected{FormHandle: w.form, Page: w.page, Index: option, Selected: true})
		return err
	}
	// a key not taken answers with an error, as Home on the first option:
	// what is taken in the end is looked at by choose
	_, _ = w.s.in.FORM_OnKeyDown(&requests.FORM_OnKeyDown{FormHandle: w.form, Page: w.page, NKeyCode: keyHome})
	for range option {
		_, _ = w.s.in.FORM_OnKeyDown(&requests.FORM_OnKeyDown{FormHandle: w.form, Page: w.page, NKeyCode: keyDown})
	}
	return nil
}

// offFields is an error for a text of that size to be written on a field of
// the form: a model wrote over those of a W-9 (31/12). One whose letters a
// field does not show may.
func (s *session) offFields(spots []spot, text string, wide, high float64) error {
	if unseen("", text) != nil {
		return nil
	}
	fields, err := s.formFields()
	if err != nil {
		return err
	}
	for _, at := range spots {
		if len(fields[at.page]) == 0 {
			continue
		}
		if err := s.offField(at, wide, high); err != nil {
			return err
		}
	}
	return nil
}

func (s *session) offField(at spot, wide, high float64) error {
	return s.open(at.page, func(page requests.Page) error {
		view, err := s.viewOf(page, at.page)
		if err != nil {
			return err
		}
		tries := []string{at.at}
		if at.at == "beside" {
			tries = sides
		}
		var first error
		for _, at.at = range tries {
			b, err := at.lay(view, wide, high)
			if err == nil {
				name := s.fieldAt(at.page, b, view)
				if name == "" {
					return nil
				}
				err = errors.New(ErrInput, "There is a field of the form there, on page "+strconv.Itoa(at.page)+", "+strconv.Quote(name)+": write in it with fill. Read the PDF with read_document and form true for the names of all.")
			}
			first = cmp.Or(first, err)
		}
		return first
	})
}

// sides are those of a thing where another may go, the best first.
var sides = []string{"right", "left", "below", "above"}

// fieldAt is the name of the field that b covers on page n, "" for none.
func (s *session) fieldAt(n int, b box, view *layout) string {
	for _, f := range s.fields[n] {
		if b.wider(-1).touches(f.box.through(view.up)) {
			return cmp.Or(f.name, "?")
		}
	}
	return ""
}

// placed is where a field is.
type placed struct {
	name string
	box
}

// formFields are those that can be written in, by page.
func (s *session) formFields() (map[int][]placed, error) {
	if s.fields != nil {
		return s.fields, nil
	}
	out := map[int][]placed{}
	kind, err := s.in.FPDF_GetFormType(&requests.FPDF_GetFormType{Document: s.doc})
	if err != nil || kind.FormType == enums.FPDF_FORMTYPE_NONE {
		s.fields = out
		return out, err
	}
	err = s.widgets(func(w widget) error {
		f := w.read()
		if f.Kind == "" || f.Fixed {
			return nil
		}
		r, err := s.in.FPDFAnnot_GetRect(&requests.FPDFAnnot_GetRect{Annotation: w.note})
		if err == nil {
			out[w.n] = append(out[w.n], placed{f.Name, box{float64(r.Rect.Left), float64(r.Rect.Bottom), float64(r.Rect.Right), float64(r.Rect.Top)}})
		}
		return err
	})
	s.fields = out
	return out, err
}
