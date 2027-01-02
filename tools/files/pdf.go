// pdf.go: the edit_pdf tool
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"bytes"
	"context"
	"crypto/sha256"
	stderrors "errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/document"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/pdf"
)

type editPDFIn struct {
	From    []pdfFrom    `json:"from" min:"1" max:"50" desc:"What to start from, always: a PDF, or some of its pages, or a page (.html) or a drawing (.svg) to make a PDF of, or many to put together in this order. They stay as they are. To change further a PDF that edit_pdf made, give it here and in path"`
	Path    string       `json:"path" desc:"The .pdf file to write: a new name, or a PDF that edit_pdf made. Absolute, or relative to the first granted directory"`
	Changes []pdf.Change `json:"changes,omitempty" max:"200" desc:"The changes, made in order, all or none. Each counts pages as they are after those before it"`
	Unsign  bool         `json:"unsign,omitempty" desc:"true only when the user said that the digital signature may be lost"`
}

type pdfFrom struct {
	Path  string `json:"path" desc:"Path of the PDF, or of the page to make one of"`
	Pages string `json:"pages,omitempty" desc:"Only these, such as 1,3-5; default all"`
}

// pdfMade ends the PDFs edit_pdf writes, after all they hold, where readers
// look at nothing. Another program that saves the file leaves it no longer at
// the end: from then on the file is the user's, and is not written over.
const pdfMade = "\n% edit_pdf\n"

func (w *workspace) editPDFTool() agent.Tool {
	told := ""
	if w.print != nil {
		told = printTold
	}
	return agent.NewTool("edit_pdf",
		"Make a PDF from others, or change one: fill in forms, write on pages, put on them a logo or the picture of a signature, a watermark, highlight, comment, rotate, move, remove or extract pages, put PDFs together, make one weigh less. To split one, call it for each part: read_document says its bookmarks, with their pages. "+
			told+"The user's PDF is never changed: it goes in from, and path is a new name. "+
			"To fill in a form, read it first with read_document and form true. The pages changed come back as pictures: look at each one before you say it is done. "+
			"What was written on a page cannot be taken off: to correct it, make all the changes again from the first PDF, with the same path. "+
			"It does not rewrite the text of a PDF, nor cover it to write another: for that, offer to make the document again. Do not change a PDF with a script. Granted directories: "+w.dirList()+".",
		w.editPDF, agent.Edits())
}

func (w *workspace) editPDF(ctx context.Context, in editPDFIn) (agent.ToolOutput, error) {
	var none agent.ToolOutput
	if err := in.check(); err != nil {
		return none, err
	}
	t, err := w.target(ctx, in.Path, true)
	if err != nil {
		return none, err
	}
	defer t.close()
	unlock := w.lock(t.real)
	defer unlock()
	was, earlier, err := w.pdfThere(ctx, t, in.Path)
	if err != nil {
		return none, err
	}
	r, l, err := w.newPDF(ctx, in, t.real, was, earlier)
	if err != nil {
		return none, err
	}
	data := append(r.Data, pdfMade...)
	gone, err := w.keepNoted(ctx, t, in, was)
	if err != nil {
		return none, err
	}
	if err := w.replacePDF(ctx, t, in.Path, was, data); err != nil {
		return none, err
	}
	w.copied(t.real, data)
	verb := "Created "
	if t.exists {
		verb = "Wrote "
	}
	out := agent.ToolOutput{Content: verb + w.display(t.real) + ": " + counted(r.Count) + "."}
	for _, n := range append(r.Notes, r.said...) {
		out.Content += "\n" + n
	}
	out.Content += gone + w.tookStep(ctx, in, t.real)
	out, shown := w.withPages(out, data, r.Pages, len(r.said) > 0)
	w.look(t.real, l, data, shown)
	return out, nil
}

// madePDF is a PDF made, and what is told of the pages printed in it.
type madePDF struct {
	pdf.Result
	said []string
}

// newPDF is the PDF asked for, to be written at real, with what the run was
// shown of the one there. One of an earlier work is only changed further.
func (w *workspace) newPDF(ctx context.Context, in editPDFIn, real string, was []byte, earlier bool) (madePDF, looked, error) {
	sources, err := w.pdfSources(ctx, in.From)
	if err != nil {
		return madePDF{}, looked{}, err
	}
	goesOn := slices.ContainsFunc(sources, func(s source) bool { return pathsec.Real(s.Path) == real })
	if earlier && !w.goesOver(ctx, sources, real, goesOn) { // put together with others, or cut, it would be lost too
		return madePDF{}, looked{}, agent.ToolError(ErrInput, w.display(real)+" is there already, from an earlier work: made anew, that would be lost. Give in path a new name, and tell the user which file is the new one.")
	}
	if err := w.notesFirst(ctx, in, real, was); err != nil {
		return madePDF{}, looked{}, err
	}
	l, err := w.again(agent.RunID(ctx), real, !goesOn)
	if err == nil {
		err = w.ready(ctx, in, sources)
	}
	if err != nil {
		return madePDF{}, l, err
	}
	changes, left := asLight(ctx, in.Changes, sources)
	in.Changes = changes
	r, err := makePDF(ctx, sources, in)
	if left && err == nil {
		r.Notes = append(r.Notes, "The limit under was left out: it is not one the user said. If they said one, give that very number.")
	}
	w.learn(ctx, sources, err)
	return madePDF{r, saidOf(sources)}, l, pdfError(err)
}

// whole: sources are one PDF, with all its pages.
func whole(sources []source) bool { return len(sources) == 1 && sources[0].pages == "" }

// learn remembers what err says of sources: that one cannot be opened, or is
// not made lighter.
func (w *workspace) learn(ctx context.Context, sources []source, err error) {
	if errors.HasCode(err, document.ErrFormat) && len(sources) == 1 && !sources[0].printed {
		w.shut(pathsec.Real(sources[0].Path))
	}
	if errors.HasCode(err, pdf.ErrStays) {
		w.settle(agent.RootRunID(ctx), sources)
	}
}

// settle remembers that run was told that the PDFs of sources are not made
// lighter.
func (w *workspace) settle(run string, sources []source) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.settled == nil {
		w.settled = map[string][]string{}
	}
	for _, s := range sources {
		w.settled[run] = append(w.settled[run], filepath.Base(s.Path))
	}
}

func (w *workspace) Settled(run string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.settled[run])
}

func (in editPDFIn) check() error {
	if !isPDF(in.Path) {
		return agent.ToolError(ErrInput, "edit_pdf writes .pdf files.")
	}
	if slices.ContainsFunc(in.From, func(f pdfFrom) bool { return !isPDF(f.Path) && !Prints(f.Path) }) {
		return agent.ToolError(ErrInput, "from takes .pdf files, and what is printed (.html, .svg, .docx, .pptx). To put a picture on a page, use a change of action picture.")
	}
	some := in.some()
	if !some && len(in.Changes) == 0 {
		return agent.ToolError(ErrInput, "That would be the same PDF: give the changes, or the pages to take, or more PDFs.")
	}
	if some && in.numbered() {
		return agent.ToolError(ErrInput, "Blanks are numbered in one whole PDF: fill it in first, and take its pages or put it with others in another call.")
	}
	return nil
}

// some: pages are taken or printed, or PDFs put together.
func (in editPDFIn) some() bool {
	return len(in.From) > 1 || slices.ContainsFunc(in.From, func(f pdfFrom) bool { return f.Pages != "" || Prints(f.Path) })
}

func isPDF(path string) bool { return document.Kind(path) == document.PDF }

// numbered: a change names a blank by its number.
func (in editPDFIn) numbered() bool {
	return slices.ContainsFunc(in.Changes, func(c pdf.Change) bool {
		return c.Blank != "" || slices.ContainsFunc(c.Fields, func(v pdf.Value) bool { return pdf.IsBlank(v.Name) })
	})
}

// source is a PDF to start from, or a page: once printed, its Data is the PDF.
type source struct {
	Content
	pages   string
	printed bool
	said    string // of how it was printed
}

// pdfThere is the PDF at t, nil for none, and whether it is of an earlier
// work; an error when it is not one edit_pdf may write over.
func (w *workspace) pdfThere(ctx context.Context, t *target, path string) (data []byte, earlier bool, err error) {
	if !t.exists {
		return nil, false, nil
	}
	f, err := w.ReadFile(ctx, path, maxSave)
	if err != nil {
		return nil, false, err
	}
	w.mu.Lock()
	sum, copied := w.copies[t.real]
	old, ours := w.found[t.real], w.ours[t.real]
	w.mu.Unlock()
	if copied && sum == sha256.Sum256(f.Data) {
		return f.Data, old, nil
	}
	if ours || bytes.HasSuffix(f.Data, []byte(pdfMade)) {
		w.mu.Lock()
		if w.found == nil {
			w.found = map[string]bool{}
		}
		w.found[t.real] = true
		w.mu.Unlock()
		return f.Data, true, nil
	}
	return nil, false, agent.ToolError(ErrInput, w.display(t.real)+" is the user's: it stays as it is. Give it in from, and in path a new name.")
}

// Ours says that the PDF at path, with no mark of edit_pdf, was made here all
// the same: the copy of one sent, that the person noted first. It is changed as
// one of an earlier work.
func (w *workspace) Ours(path string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ours == nil {
		w.ours = map[string]bool{}
	}
	w.ours[pathsec.Real(path)] = true
}

// copied remembers the file at real as made here, of data: until it is
// closed, this workspace may make it anew.
func (w *workspace) copied(real string, data []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.copies == nil {
		w.copies = map[string][sha256.Size]byte{}
	}
	w.copies[real] = sha256.Sum256(data)
}

// pdfSources are the PDFs to start from.
func (w *workspace) pdfSources(ctx context.Context, from []pdfFrom) ([]source, error) {
	out := make([]source, len(from))
	total := 0
	for i, f := range from {
		c, err := w.ReadFile(ctx, f.Path, maxDocument)
		if err != nil {
			return nil, err
		}
		if total += len(c.Data); total > maxSave {
			return nil, tooLarge()
		}
		out[i] = source{Content: c, pages: f.Pages}
	}
	return out, nil
}

// ready prints the pages among from, and makes the changes ready.
func (w *workspace) ready(ctx context.Context, in editPDFIn, from []source) error {
	if err := w.printAll(ctx, from); err != nil {
		return err
	}
	return w.readyPDF(ctx, in, from)
}

// readyPDF makes the changes ready: the blanks they name are those of the
// PDF as it is now, the pictures are read, the secrets put back.
func (w *workspace) readyPDF(ctx context.Context, in editPDFIn, from []source) error {
	if in.numbered() {
		if seen, _ := w.seenStamp(pathsec.Real(from[0].Path)); !seen.blank || seen.sum != sha256.Sum256(from[0].Data) {
			return agent.ToolError(ErrNotRead, "Read "+w.display(from[0].Path)+" with read_document and form true first: the numbers of its blanks are those of the file as it is now.")
		}
	}
	text := ""
	if w.revealed != nil {
		for _, s := range from {
			name := s.Path
			if s.printed {
				name = "printed.pdf"
			}
			text += sheetFileText(name, s.Data)
		}
	}
	for i := range in.Changes {
		if err := w.readyChange(ctx, text, &in.Changes[i]); err != nil {
			return err
		}
	}
	return nil
}

func (w *workspace) readyChange(ctx context.Context, text string, c *pdf.Change) error {
	if err := w.reveal(text, &c.Text, &c.Find); err != nil {
		return err
	}
	for i := range c.Fields {
		if err := w.reveal(text, &c.Fields[i].Value); err != nil {
			return err
		}
	}
	if c.Action != "picture" {
		return nil
	}
	if c.Path == "" {
		return agent.ToolError(ErrInput, "Give in the change the path of a PNG or JPEG file.")
	}
	f, err := w.ReadFile(ctx, c.Path, maxDocument)
	c.Image = f.Data
	return err
}

// makePDF is the PDF asked for, made of sources.
func makePDF(ctx context.Context, sources []source, in editPDFIn) (pdf.Result, error) {
	o := pdf.Options{Unsign: in.Unsign}
	r, err := startPDF(ctx, sources, o)
	if err != nil || len(in.Changes) == 0 {
		return r, err
	}
	data := sources[0].Data
	if r.Data != nil {
		data, o.Made = r.Data, true
	}
	out, err := pdf.Edit(ctx, bytes.NewReader(data), int64(len(data)), in.Changes, o)
	for _, n := range r.Notes {
		if !slices.Contains(out.Notes, n) {
			out.Notes = append(out.Notes, n)
		}
	}
	if slices.ContainsFunc(sources, func(s source) bool { return s.printed }) {
		out.Pages = fresh(r.Pages, out.Pages, in)
	}
	return out, err
}

// startPDF is the PDF the changes are made to: of many put together, of the
// pages taken, of a page printed; none when it is the one there is.
func startPDF(ctx context.Context, sources []source, o pdf.Options) (r pdf.Result, err error) {
	first := sources[0]
	r.Data = first.Data
	switch {
	case len(sources) > 1:
		all := make([]pdf.Source, len(sources))
		for i, s := range sources {
			all[i] = pdf.Source{Name: filepath.Base(s.Path), R: bytes.NewReader(s.Data), Size: int64(len(s.Data)), Pages: s.pages, New: s.printed}
		}
		return pdf.Merge(ctx, all, o)
	case first.pages != "":
		r, err = pdf.Edit(ctx, bytes.NewReader(first.Data), int64(len(first.Data)), []pdf.Change{{Action: "keep", Pages: first.pages}}, o)
	case first.printed:
		r.Count, err = document.PDFPageCount(bytes.NewReader(first.Data), int64(len(first.Data)), document.Limits{})
	default:
		return pdf.Result{}, nil
	}
	if first.printed {
		r.Pages = upTo(r.Count)
	}
	return r, err
}

// replacePDF writes data, unless what was there changed while the work, that
// may take a minute, went on.
func (w *workspace) replacePDF(ctx context.Context, t *target, path string, was, data []byte) error {
	if t.exists {
		now, err := w.ReadFile(ctx, path, maxSave)
		if err != nil {
			return err
		}
		if !bytes.Equal(now.Data, was) {
			return agent.ToolError(ErrChanged, "The PDF changed meanwhile: nothing was written. Read it again.")
		}
	} else if _, err := t.dir.Lstat(t.name); err == nil {
		return agent.ToolError(ErrChanged, "A file of that name was made meanwhile: give another name.")
	}
	return w.commit(ctx, t, data)
}

// withPages adds the pictures of the pages changed: the model looks at what
// it made without having to remember to. It says which are shown. One or two
// are given in parts, large enough to be read: a model given them small went
// looking for them again (31/12).
func (w *workspace) withPages(out agent.ToolOutput, data []byte, pages []int, printed bool) (agent.ToolOutput, []int) {
	if len(pages) == 0 {
		return out, nil
	}
	if w.blind {
		out.Content += "\n[You see no pictures: tell the user to look at " + pagesSaid(pages[:min(40, len(pages))]) + ", for what was put there may be out of place.]"
		return out, nil
	}
	shown := pages[:min(maxScans, len(pages))]
	drawn, err := document.PagePictures(bytes.NewReader(data), int64(len(data)), shown, scanWidth, scanHeight, document.Limits{})
	shown = shown[:len(drawn)]
	parted := ""
	if len(shown) <= 2 {
		drawn, parted = inBands(drawn), ", each cut in parts from the top down: they are no more pages"
	}
	if err == nil {
		out.Images, err = parts(drawn)
	}
	if err != nil || len(shown) == 0 {
		out.Images = nil
		out.Content += "\n[The pages changed, " + listed(pages) + ", could not be drawn: tell the user to look at them.]"
		return out, nil
	}
	again := "make all the changes again from the PDF the user gave, not from this one, that keeps what was put on it"
	if printed {
		again = "correct the page it was printed from, and make this PDF again from that, with the same path"
	}
	out.Content += "\n[Attached, as they are now: " + pagesSaid(shown) + parted + ". Look at each once: every text in its place, whole, over nothing else. If something is wrong, " + again + "; if not, it is done, answer the user. No other look will show more.]"
	if left := pages[len(shown):]; len(left) > 0 {
		out.Content += "\n[Changed too, not attached: " + pagesSaid(left[:min(40, len(left))]) + ".]"
	}
	return out, shown
}

func pagesSaid(pages []int) string {
	if len(pages) == 1 {
		return "page " + strconv.Itoa(pages[0])
	}
	return "pages " + listed(pages)
}

func counted(pages int) string {
	if pages == 1 {
		return "1 page"
	}
	return strconv.Itoa(pages) + " pages"
}

// pdfError gives an error of package pdf to the model, in its own words.
func pdfError(err error) error {
	var e *errors.Error
	if !stderrors.As(err, &e) || !strings.HasPrefix(string(e.Code), "PDF_") && !strings.HasPrefix(string(e.Code), "DOCUMENT_") {
		return err
	}
	said := strings.TrimSuffix(e.Message, ".") + "."
	if e.Code == document.ErrFormat {
		said += closedPDF
	}
	return agent.ToolError(ErrInput, said)
}

// onlyGiven is said of every form: a model worked out the tax code of a person
// from their name and birthday, and got the wrong one (31/12).
const onlyGiven = "Write only what the user gave you, or what is in their files. What is missing stays empty, and you say so: a code worked out by you, such as a tax code, is a false one."

// closedPDF is said of a PDF that cannot be opened: a model spent twenty
// commands taking a broken one apart, to say in the end it was broken.
const closedPDF = " Stop here: tell the user, and ask for a good copy. Do not open it, look into it or repair it with commands: it was tried in every way."

// sawPDF remembers the PDF o as read, and for form has in doc what there is
// to fill in.
func (w *workspace) sawPDF(ctx context.Context, o *opened, doc *document.Doc, form bool) error {
	if doc.Kind != document.PDF {
		if form {
			return agent.ToolError(ErrInput, "form is for PDF files.")
		}
		return nil
	}
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(o.f, 0, o.info.Size())); err != nil {
		return statError(err)
	}
	now := stamp{sum: [sha256.Size]byte(h.Sum(nil)), whole: true}
	if was, _ := w.seenStamp(o.real); was.sum == now.sum {
		now.blank = was.blank
	}
	if form {
		blanks, err := withForm(ctx, o, doc)
		if err != nil {
			return pdfError(err)
		}
		now.blank = blanks
	}
	doc.Text = w.originText(ctx, o.real) + notesText(ctx, o) + chapters(ctx, o) + hasForm(ctx, o, form) + doc.Text
	doc.Scans = scansIn(doc.Text, doc.Scans)
	w.remember(o.real, now)
	w.toldNotes(agent.RunID(ctx), o.real, now.sum)
	return nil
}

// withForm has in doc, the PDF o, what there is to fill in: its fields, before
// its text, or the text with its blanks numbered.
func withForm(ctx context.Context, o *opened, doc *document.Doc) (blanks bool, err error) {
	size := o.info.Size()
	form, err := pdf.ReadForm(ctx, o.f, size)
	if err != nil {
		return false, err
	}
	switch {
	case form.Dynamic:
		doc.Text = "[A form of Adobe's own kind (XFA), that only Acrobat Reader shows and fills in: it cannot be filled in here. Tell the user.]\n\n" + doc.Text
	case len(form.Fields) > 0:
		doc.Text = fieldsText(form.Fields) + "\n" + doc.Text
	default:
		text, n, err := pdf.ReadBlanks(ctx, o.f, size, "all")
		if err != nil {
			return false, err
		}
		if blanks = n > 0; !blanks {
			doc.Text = "[No fields and no blanks were found: to write on it, use changes of action write, with find or at.]\n\n" + doc.Text
			break
		}
		doc.Text = "[" + strconv.Itoa(n) + " blanks, each numbered where it is, to be given as names to fill: {1.5} is a line to write on, {1.5:16} has 16 boxes of a letter each, {1.5?} is a box to tick. A few may be only lines of the drawing. " + onlyGiven + "]\n\n" + text
	}
	return blanks, nil
}

// hasForm says that there is a form, to who did not ask for it: a model wrote
// on the words of one instead of filling it in (31/12).
func hasForm(ctx context.Context, o *opened, asked bool) string {
	if asked {
		return ""
	}
	n, err := pdf.Fields(ctx, o.f, o.info.Size())
	if err != nil || n == 0 {
		return "" // the text is read all the same
	}
	return "[It has a form, of " + strconv.Itoa(n) + " fields: to fill it in, read it again with form true.]\n\n"
}

// maxChapters is how many bookmarks are said.
const maxChapters = 60

// chapters says the bookmarks of the PDF o, "" for none: where its parts
// begin, to take or to split it by.
func chapters(ctx context.Context, o *opened) string {
	marks, err := pdf.Bookmarks(ctx, o.f, o.info.Size())
	if err != nil || len(marks) < 2 {
		return "" // the text is read all the same
	}
	var b strings.Builder
	b.WriteString("[Bookmarks:]\n")
	for _, m := range marks[:min(maxChapters, len(marks))] {
		b.WriteString(strings.Repeat("  ", m.Depth) + "- " + strings.Join(strings.Fields(m.Title), " ") + ", page " + strconv.Itoa(m.Page) + "\n")
	}
	if left := len(marks) - maxChapters; left > 0 {
		b.WriteString("[" + strconv.Itoa(left) + " or more others]\n")
	}
	return b.String() + "\n"
}

// scansIn are the scans by the lines they are named at in text.
func scansIn(text string, scans []document.Scan) []document.Scan {
	lines := strings.Split(text, "\n")
	out := make([]document.Scan, 0, len(scans))
	for _, s := range scans {
		if at := slices.Index(lines, "## Page "+strconv.Itoa(s.Page)); at >= 0 {
			out = append(out, document.Scan{Page: s.Page, Line: at + 1})
		}
	}
	return out
}

// fieldsText says the fields of a form, one a line.
func fieldsText(fields []pdf.Field) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[%d fields to fill in, by their names. A number or code longer than its place is a mistake of who gave it: never write part of it, leave the field empty and ask the user. "+onlyGiven+"]\n", len(fields))
	for _, f := range fields {
		b.WriteString(fieldText(f) + "\n")
	}
	return b.String()
}

func fieldText(f pdf.Field) string {
	b := "- " + strconv.Quote(f.Name) + ", page " + strconv.Itoa(f.Page)
	if f.Label != "" && f.Label != f.Name {
		b += ", " + strconv.Quote(f.Label)
	} else if f.Near != "" {
		b += ", by the words " + strconv.Quote(f.Near)
	}
	switch f.Kind {
	case pdf.Box:
		b += ", yes or no"
	case pdf.Choice:
		b += ", one of " + strings.Join(quoted(f.Options), ", ")
	}
	return b + limits(f)
}

// limits is what else there is to know of a field, and what is in it.
func limits(f pdf.Field) string {
	b := ""
	if f.Most > 0 {
		b += ", " + strconv.Itoa(f.Most) + " characters at most"
	}
	if f.Fixed {
		b += ", not to be written"
	}
	if f.Computed {
		b += ", worked out by Acrobat alone"
	}
	if f.Value != "" {
		b += ": " + strconv.Quote(f.Value)
	}
	return b
}

func quoted(all []string) []string {
	out := make([]string, len(all))
	for i, s := range all {
		out[i] = strconv.Quote(s)
	}
	return out
}
