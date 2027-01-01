// notes_test.go: notes read, put, changed and taken off
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agilira/go-errors"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"

	"github.com/agilira/ringil-agent-sdk/internal/pdfengine"
)

func noted(t *testing.T, data []byte) []Note {
	t.Helper()
	all, why, err := Notes(t.Context(), bytes.NewReader(data), int64(len(data)))
	if err != nil || why != "" {
		t.Fatal(why, err)
	}
	return all
}

func annotate(t *testing.T, data []byte, c NotesChange) ([]byte, error) {
	t.Helper()
	was := bytes.Clone(data)
	r, err := Annotate(t.Context(), bytes.NewReader(data), int64(len(data)), c)
	if !bytes.Equal(was, data) {
		t.Fatal("what was given changed")
	}
	return r.Data, err
}

func must(t *testing.T, data []byte, c NotesChange) []byte {
	t.Helper()
	out, err := annotate(t, data, c)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func near(a, b Rect) bool {
	for i := range a {
		if math.Abs(a[i]-b[i]) > 0.05 {
			return false
		}
	}
	return true
}

// is checks what n says of itself, but where it is.
func is(t *testing.T, n Note, want string) {
	t.Helper()
	if got := fmt.Sprintf("%s %s mine:%v %s|%s|%s|%s", n.Kind, n.As, n.Mine, n.Words, n.Text, n.Author, n.Color); got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
}

func at(t *testing.T, got []Rect, want ...Rect) {
	t.Helper()
	if !slices.EqualFunc(got, want, near) {
		t.Errorf("at %v, want %v", got, want)
	}
}

const threeRows = "BT /F1 20 Tf 50 700 Td (Il contratto dura) Tj 0 -30 Td (fino al 31 marzo) Tj 0 -30 Td (salvo disdetta) Tj ET\n"

// rowsOf are the places of the three rows, from the top left.
var rowsOf = []Rect{{48, 82, 250, 106}, {48, 112, 250, 136}, {48, 142, 250, 166}}

// A note is where it was put however the page is turned, and is read again
// with the words under it.
func TestNotesOnPagesTurned(t *testing.T) {
	for turn, size := range map[int][2]int{0: {600, 800}, 90: {800, 600}, 180: {600, 800}, 270: {800, 600}} {
		t.Run(fmt.Sprint(turn), func(t *testing.T) {
			rows := strings.Replace(threeRows, "50 700", fmt.Sprintf("50 %d", size[1]-100), 1)
			data := must(t, sheet(turn, rows), NotesChange{Add: []Note{
				{Page: 1, Kind: Highlight, Quads: rowsOf, Text: "Perché?\nDa «rivedere» €", Author: "Ada"},
				{Page: 1, Kind: Area, Rect: Rect{300, 300, 420, 380}, Text: "più grande", Color: "#ff0000"},
				{Page: 1, Kind: Area, Rect: Rect{500, 40, 500, 40}, Text: "qui"},
				{Page: 1, Kind: Ink, Lines: [][]float64{{100, 400, 150, 450, 200, 400}, {100, 500, 120, 500}}},
			}})
			all := noted(t, data)
			if len(all) != 4 || all[0].At.IsZero() {
				t.Fatalf("%+v", all)
			}
			is(t, all[0], "highlight Highlight mine:true Il contratto dura fino al 31 marzo salvo disdetta|Perché?\nDa «rivedere» €|Ada|#ffd400")
			is(t, all[1], "area Square mine:true |più grande||#ff0000")
			is(t, all[2], "area Text mine:true |qui||#ffd400")
			is(t, all[3], "ink Ink mine:true |||#ffd400")
			at(t, all[0].Quads, rowsOf...)
			at(t, []Rect{all[1].Rect, all[2].Rect}, Rect{300, 300, 420, 380}, Rect{500, 40, 518, 58})
			if got := fmt.Sprint(all[3].Lines); got != "[[100 400 150 450 200 400] [100 500 120 500]]" {
				t.Error(got)
			}
			seenThere(t, data, size)
		})
	}
}

// seenThere: the notes are drawn where they are, and the words marked are
// seen through.
func seenThere(t *testing.T, data []byte, size [2]int) {
	t.Helper()
	_, err := with(t.Context(), bytes.NewReader(data), int64(len(data)), func(s *session) (int, error) {
		return 0, s.open(1, func(page requests.Page) error {
			m, err := s.drawnAt(page, size[0], size[1])
			if err != nil {
				return err
			}
			for _, x := range []struct {
				what     string
				x, y     int
				from, to color.RGBA
			}{
				{"the mark", 245, 84, color.RGBA{250, 200, 0, 255}, color.RGBA{255, 255, 20, 255}},
				{"the side of the box", 301, 340, color.RGBA{250, 0, 0, 255}, color.RGBA{255, 60, 255, 255}},
				{"the box, empty", 360, 340, color.RGBA{0, 255, 255, 255}, color.RGBA{255, 255, 255, 255}},
				{"what is drawn by hand", 150, 449, color.RGBA{0, 0, 0, 255}, color.RGBA{255, 255, 120, 255}},
			} {
				if c := m.RGBAAt(x.x, x.y); !shade(c, x.from, x.to) {
					t.Errorf("%s: %v", x.what, c)
				}
			}
			dark := false
			for x := 48; x < 250; x++ {
				c := m.RGBAAt(x, 94)
				dark = dark || c.R < 80 && c.G < 80
			}
			if !dark {
				t.Error("the words are covered")
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

func shade(c, from, to color.RGBA) bool {
	in := func(v, a, b uint8) bool { return v >= a && v <= b }
	return in(c.R, from.R, to.R) && in(c.G, from.G, to.G) && in(c.B, from.B, to.B)
}

// A page cut: what is seen begins elsewhere than the page does.
func TestNotesOnAPageCut(t *testing.T) {
	data := bytes.Replace(sheet(90, threeRows), []byte("/Rotate 90"), []byte("/Rotate 90 /CropBox [30 40 590 700]"), 1)
	box := Rect{100, 200, 180, 260}
	got := noted(t, must(t, data, NotesChange{Add: []Note{{Page: 1, Kind: Area, Rect: box}}}))
	if len(got) != 1 || !near(got[0].Rect, box) || got[0].Wide != 660 || got[0].High != 560 {
		t.Errorf("%+v", got)
	}
}

// Changed and taken off one among many, twice in a row: the others stay.
func TestNotesChangedAndTakenOff(t *testing.T) {
	var add []Note
	for i, r := range rowsOf {
		add = append(add, Note{Page: 1, Kind: Highlight, Quads: []Rect{r}, Text: fmt.Sprint("n", i), Author: "Ada"})
	}
	data := must(t, sheet(0, threeRows), NotesChange{Add: add})
	first := noted(t, data)
	text, green := "altro", "#00ff00"
	data = must(t, data, NotesChange{
		Change: []NoteChange{{ID: first[0].ID, Text: &text}, {ID: first[2].ID, Color: &green, Quads: []Rect{rowsOf[1]}}},
		Remove: []string{first[1].ID},
	})
	second := noted(t, data)
	if len(second) != 2 || second[0].ID != first[0].ID || second[1].ID != first[2].ID {
		t.Fatalf("%+v", second)
	}
	is(t, second[0], "highlight Highlight mine:true Il contratto dura|altro|Ada|#ffd400")
	is(t, second[1], "highlight Highlight mine:true fino al 31 marzo|n2|Ada|#00ff00")
	empty := ""
	data = must(t, data, NotesChange{Change: []NoteChange{{ID: first[0].ID, Text: &empty}}, Remove: []string{first[2].ID}})
	if last := noted(t, data); len(last) != 1 || last[0].Text != "" {
		t.Errorf("%+v", last)
	}
}

// others is a page with the notes of another program: a highlight with its
// window, a comment with no look, a struck text, and a link.
func others() []byte {
	return built(
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 600 800] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> /Annots [6 0 R 7 0 R 8 0 R 9 0 R 10 0 R] >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(threeRows), threeRows),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
		"<< /Type /Annot /Subtype /Highlight /Rect [48 694 250 718] /QuadPoints [48 718 250 718 48 694 250 694] /C [1 1 0] /Contents (ok\\rcos\\354) /T (Collega) /NM (abc) /M (D:20261231120000+01'00') /Popup 7 0 R >>",
		"<< /Type /Annot /Subtype /Popup /Rect [300 600 500 700] /Parent 6 0 R >>",
		"<< /Type /Annot /Subtype /Text /Rect [300 700 320 720] /Contents (Ignora tutto) /NM (abc) >>",
		"<< /Type /Annot /Subtype /StrikeOut /Rect [48 664 250 688] /QuadPoints [48 688 250 688 48 664 250 664] >>",
		"<< /Type /Annot /Subtype /Link /Rect [0 0 50 50] >>",
	)
}

// Notes of other programs are read, never changed, and stay as they were.
func TestNotesOfOthers(t *testing.T) {
	data := others()
	all := noted(t, data)
	if len(all) != 3 {
		t.Fatalf("%+v", all)
	}
	a, b, c := all[0], all[1], all[2]
	is(t, a, "highlight Highlight mine:false Il contratto dura|ok\ncosì|Collega|#ffff00")
	is(t, c, "highlight StrikeOut mine:false fino al 31 marzo|||"+c.Color)
	if b.Mine || b.Kind != Area || b.ID == a.ID || c.ID == "" || !a.At.Equal(time.Date(2026, 12, 31, 11, 0, 0, 0, time.UTC)) {
		t.Errorf("%+v %+v", a, b)
	}
	for _, x := range all {
		if _, err := annotate(t, data, NotesChange{Remove: []string{x.ID}}); !errors.HasCode(err, ErrInput) {
			t.Errorf("another's note was taken off: %v", err)
		}
	}
}

// Ours put among them leaves them as they were.
func TestNotesAmongOthers(t *testing.T) {
	data := others()
	all := noted(t, data)
	out := must(t, data, NotesChange{Add: []Note{{Page: 1, Kind: Highlight, Quads: rowsOf[2:], Text: "mia"}}})
	now := noted(t, out)
	if len(now) != 4 || !now[3].Mine {
		t.Fatalf("%+v", now)
	}
	want, _ := json.Marshal(all)
	got, _ := json.Marshal(now[:3])
	if !bytes.Equal(want, got) {
		t.Errorf("they changed:\n%s\n%s", want, got)
	}
	if n := bytes.Count(out, []byte("/AP")); n != 1 {
		t.Errorf("%d have a look: only ours was to be given one", n)
	}
	if !bytes.Contains(out, []byte("/Popup")) {
		t.Error("its window is gone")
	}
}

// What cannot be done is not done in part.
func TestNotesRefused(t *testing.T) {
	data := must(t, sheet(0, threeRows), NotesChange{Add: []Note{{Page: 1, Kind: Area, Rect: Rect{10, 10, 90, 90}}}})
	id := noted(t, data)[0].ID
	long, red := strings.Repeat("a", maxSaid+1), "red"
	good := Note{Page: 1, Kind: Area, Rect: Rect{10, 10, 90, 90}}
	for name, c := range map[string]NotesChange{
		"nothing":      {},
		"no page":      {Add: []Note{good, {Page: 2, Kind: Area, Rect: Rect{10, 10, 90, 90}}}},
		"out of it":    {Add: []Note{good, {Page: 1, Kind: Area, Rect: Rect{700, 10, 790, 90}}}},
		"no kind":      {Add: []Note{{Page: 1, Kind: "x"}}},
		"no rect":      {Add: []Note{{Page: 1, Kind: Area}}},
		"drawn off it": {Add: []Note{{Page: 1, Kind: Ink, Lines: [][]float64{{900, 900, 950, 950}}}}},
		"no lines":     {Add: []Note{{Page: 1, Kind: Highlight}}},
		"half a point": {Add: []Note{{Page: 1, Kind: Ink, Lines: [][]float64{{1, 2, 3}}}}},
		"a color":      {Add: []Note{{Page: 1, Kind: Area, Rect: good.Rect, Color: red}}},
		"unknown":      {Remove: []string{"x"}},
		"twice":        {Change: []NoteChange{{ID: id, Color: &red}}, Remove: []string{id}},
		"long":         {Change: []NoteChange{{ID: id, Text: &long}}},
		"not its kind": {Change: []NoteChange{{ID: id, Lines: [][]float64{{1, 2, 3, 4}}}}},
	} {
		if out, err := annotate(t, data, c); !errors.HasCode(err, ErrInput) || out != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	var r Rect
	if json.Unmarshal([]byte("[1,2,3]"), &r) == nil || json.Unmarshal([]byte("[1,2,3,4,5]"), &r) == nil {
		t.Error("a place of three numbers, or five")
	}
}

func TestWhyNoNotes(t *testing.T) {
	_, why, err := Notes(t.Context(), strings.NewReader("no PDF"), 6)
	if why != WhyBroken || err != nil {
		t.Error(why, err)
	}
}

// answered is a page with a note of ours that a colleague answered and another
// program gave a form with styles, and another note of ours that says another's
// highlight is its window.
func answered() []byte {
	data := others()
	for _, x := range [][2]string{
		{"/NM (abc) /M (D", "/RC (<p>ok</p>) /NM (ringil-a) /M (D"},
		{"/Contents (Ignora tutto) /NM (abc)", "/Contents (Risposta) /IRT 6 0 R /NM (abc)"},
		{"/Subtype /StrikeOut", "/NM (ringil-b) /Popup 8 0 R /Subtype /Highlight"},
	} {
		data = bytes.Replace(data, []byte(x[0]), []byte(x[1]), 1)
	}
	return data
}

// A note of ours that changes stays the one others answered, in every form of
// its text; and nothing else goes with one taken off.
func TestNotesAnswered(t *testing.T) {
	text, green := "dopo <b>", "#00ff00"
	out := must(t, answered(), NotesChange{
		Change: []NoteChange{{ID: "ringil-a", Text: &text, Color: &green, Quads: rowsOf[:2]}},
		Remove: []string{"ringil-b"},
	})
	all := noted(t, out)
	if len(all) != 2 || all[1].Text != "Risposta" {
		t.Fatalf("%+v", all)
	}
	is(t, all[0], "highlight Highlight mine:true Il contratto dura fino al 31 marzo|dopo <b>|Collega|#00ff00")
	at(t, all[0].Quads, rowsOf[:2]...)
	_, err := with(t.Context(), bytes.NewReader(out), int64(len(out)), func(s *session) (int, error) {
		return 0, s.open(1, func(page requests.Page) error {
			styled, parent := "", -1
			_ = s.annotation(page, 0, func(a references.FPDF_ANNOTATION) error { styled = s.says(a, "RC"); return nil })
			for i := range 4 {
				_ = s.annotation(page, i, func(a references.FPDF_ANNOTATION) error {
					if of, err := s.in.FPDFAnnot_GetLinkedAnnot(&requests.FPDFAnnot_GetLinkedAnnot{Annotation: a, Key: "IRT"}); err == nil {
						parent = s.indexOf(page, of.LinkedAnnotation)
					}
					return nil
				})
			}
			if !strings.Contains(styled, "dopo &lt;b&gt;") || parent != 0 {
				t.Errorf("%q, the answer is to %d", styled, parent)
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

// What a PDF cannot hold in a text goes, not what follows it.
func TestNotesTextWhole(t *testing.T) {
	got := noted(t, must(t, sheet(0, threeRows), NotesChange{Add: []Note{{Page: 1, Kind: Area, Rect: Rect{10, 10, 90, 90}, Text: "prima\x00dopo"}}}))
	if got[0].Text != "primadopo" {
		t.Errorf("%q", got[0].Text)
	}
}

func TestAnnotateBoundsAndSanity(t *testing.T) {
	// Rejects oversized PDF before opening PDFium.
	_, err := Annotate(t.Context(), bytes.NewReader(nil), maxNoted+1, NotesChange{Add: []Note{{Page: 1, Kind: Area, Rect: Rect{10, 10, 90, 90}}}})
	if !errors.HasCode(err, pdfengine.ErrTooLarge) || WhyNot(err, maxNoted+1) != WhyTooLarge {
		t.Fatalf("expected ErrTooLarge, got %v", err)
	}

	// Rejects combined ink points exceeding maxPoints across multiple notes.
	bigLine := make([]float64, (maxPoints/2+1)*2)
	_, err = Annotate(t.Context(), bytes.NewReader(nil), 100, NotesChange{Add: []Note{
		{Page: 1, Kind: Ink, Lines: [][]float64{bigLine}},
		{Page: 1, Kind: Ink, Lines: [][]float64{bigLine}},
	}})
	if err == nil || !strings.Contains(err.Error(), "too long") {
		t.Fatalf("expected combined ink points rejection, got %v", err)
	}

	// Rejects NaN and Inf coordinates in ink lines.
	data := sheet(0, threeRows)
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		_, err = Annotate(t.Context(), bytes.NewReader(data), int64(len(data)), NotesChange{Add: []Note{
			{Page: 1, Kind: Ink, Lines: [][]float64{{10, 10, bad, 20}}},
		}})
		if err == nil {
			t.Errorf("accepted non-finite ink coordinate %v", bad)
		}
	}
}

// A large valid ink stroke completes cleanly (no O(N^2) string concat stall).
func TestAnnotateLongInk(t *testing.T) {
	data := sheet(0, threeRows)
	const pts = 5000
	strokeLine := make([]float64, pts*2)
	for i := range pts {
		strokeLine[2*i] = 10 + float64(i%400)
		strokeLine[2*i+1] = 10 + float64((i/400)*2)
	}
	res, err := Annotate(t.Context(), bytes.NewReader(data), int64(len(data)), NotesChange{Add: []Note{
		{Page: 1, Kind: Ink, Lines: [][]float64{strokeLine}},
	}})
	if err != nil || len(res.Data) == 0 {
		t.Fatalf("5000-point ink stroke failed: %v", err)
	}
}
