// images_test.go: pictures made again, and taken out of a PDF
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// halves is a picture red on the left and blue on the right.
func halves(w, h int) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{200, 0, 0, 255}
			if x >= w/2 {
				c = color.NRGBA{0, 0, 200, 255}
			}
			m.SetNRGBA(x, y, c)
		}
	}
	return m
}

func jpegBytes(t *testing.T, m image.Image) string {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, nil); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func pictureAt(t *testing.T, path string) (image.Image, string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	m, format, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return m, format
}

// images is a call of edit_images: from, to, from, to; and how.
func images(how map[string]any, pairs ...string) map[string]any {
	var list []map[string]any
	for i := 0; i < len(pairs); i += 2 {
		list = append(list, map[string]any{"path": pairs[i], "to": pairs[i+1]})
	}
	in := map[string]any{"changes": list}
	for k, v := range how {
		in[k] = v
	}
	return in
}

func isRed(c color.Color) bool { r, _, b, _ := c.RGBA(); return r > 40000 && b < 20000 }

func TestEditImages(t *testing.T) {
	photo := jpegBytes(t, halves(300, 200))
	dir, _, r := organizer(t, Config{}, map[string]string{"a.jpg": photo, "b.jpg": photo})
	out := mustCall(t, r, "edit_images", images(map[string]any{"width": 150}, "a.jpg", "sito/", "b.jpg", "sito/due.webp"))
	if !strings.Contains(out, "Made sito/a.jpg: 150x100 pixels") {
		t.Errorf("said %q", out)
	}
	mustCall(t, r, "edit_images", images(map[string]any{"shape": "1:1", "width": 100}, "a.jpg", "q.png"))
	mustCall(t, r, "edit_images", images(map[string]any{"turn": 90, "width": 9000}, "a.jpg", "g.jpg"))
	mustCall(t, r, "edit_images", map[string]any{"changes": []map[string]any{{"path": "a.jpg", "to": "z.png", "area": "0,0,50,100"}}})
	for name, want := range map[string]struct {
		w, h   int
		format string
	}{"sito/a.jpg": {150, 100, "jpeg"}, "sito/due.webp": {150, 100, "webp"}, "q.png": {100, 100, "png"}, "g.jpg": {200, 300, "jpeg"}, "z.png": {150, 200, "png"}} {
		m, format := pictureAt(t, filepath.Join(dir, name))
		if b := m.Bounds(); b.Dx() != want.w || b.Dy() != want.h || format != want.format || !isRed(m.At(5, 5)) {
			t.Errorf("%s: %v %s, red %v", name, b, format, isRed(m.At(5, 5)))
		}
	}
	if now, _ := os.ReadFile(filepath.Join(dir, "a.jpg")); string(now) != photo {
		t.Error("the user's was changed")
	}
}

func TestEditImagesTurn(t *testing.T) {
	dir, _, r := organizer(t, Config{}, map[string]string{"a.jpg": jpegBytes(t, halves(300, 200))})
	mustCall(t, r, "edit_images", images(map[string]any{"turn": 90}, "a.jpg", "g.jpg"))
	m, _ := pictureAt(t, filepath.Join(dir, "g.jpg"))
	if isRed(m.At(5, 290)) || !isRed(m.At(190, 5)) {
		t.Error("not turned clockwise")
	}
}

// What cannot be made leaves the folder as it was, those before it too.
func TestEditImagesRefused(t *testing.T) {
	moving := &gif.GIF{}
	for range 2 {
		moving.Image = append(moving.Image, image.NewPaletted(image.Rect(0, 0, 9, 9), color.Palette{color.Black, color.White}))
		moving.Delay = append(moving.Delay, 10)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, moving); err != nil {
		t.Fatal(err)
	}
	dir, _, r := organizer(t, Config{}, map[string]string{"a.jpg": jpegBytes(t, halves(300, 200)), "m.gif": b.String(), "no.png": "no", "x.heic": "no"})
	for _, bad := range []map[string]any{
		images(nil, "a.jpg", "n/a.png", "no.png", "n/b.png"), images(nil, "a.jpg", "a.jpg"), images(nil, "a.jpg", "a.bmp"), images(map[string]any{"shape": "x"}, "a.jpg", "b.jpg"),
		images(map[string]any{"max_kb": 1}, "a.jpg", "n/b.webp", "a.jpg", "no.png"), {"changes": []map[string]any{{"path": "a.jpg", "to": "c.jpg", "area": "50,0,80,10"}}},
	} {
		failCall(t, r, "edit_images", bad, ErrInput)
	}
	failCall(t, r, "edit_images", images(nil, "m.gif", "m.png"), ErrCannot)
	failCall(t, r, "edit_images", images(nil, "x.heic", "x.png"), ErrCannot)
	holds(t, dir, "a.jpg", "m.gif", "no.png", "x.heic")
}

// pdfWithPicture has two pages with the same picture, small on the page.
func pdfWithPicture(t *testing.T) string { return pdfWith(t, 300, 200) }

func pdfWith(t *testing.T, wide, high int) string {
	t.Helper()
	photo := jpegBytes(t, halves(wide, high))
	draw := "q 60 0 0 40 20 20 cm /P Do Q"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] /Resources << /XObject << /P 5 0 R >> >> /Contents 6 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] /Resources << /XObject << /P 5 0 R >> >> /Contents 6 0 R >>",
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n%s\nendstream", wide, high, len(photo), photo),
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(draw), draw),
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	var at []int
	for i, o := range objects {
		at = append(at, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	table := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, o := range at {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, table)
	return b.String()
}

// The pictures come out at their own dots, one on many pages once; the pages
// too, as pictures.
func TestPicturesOutOfAPDF(t *testing.T) {
	dir, _, r := organizer(t, Config{}, map[string]string{"doc.pdf": pdfWithPicture(t)})
	mustCall(t, r, "edit_images", images(nil, "doc.pdf", "figure"))
	mustCall(t, r, "edit_images", map[string]any{"width": 500, "changes": []map[string]any{{"path": "doc.pdf", "to": "pagine/foglio.jpg", "take": "pages", "pages": "2"}}})
	holds(t, dir, "doc.pdf", "figure/", "figure/doc-p1-1.png", "pagine/", "pagine/foglio-p2.jpg")
	m, _ := pictureAt(t, filepath.Join(dir, "figure", "doc-p1-1.png"))
	if b := m.Bounds(); b.Dx() != 300 || b.Dy() != 200 || !isRed(m.At(5, 100)) || isRed(m.At(290, 100)) {
		t.Errorf("%v, not as it was", b)
	}
	m, _ = pictureAt(t, filepath.Join(dir, "pagine", "foglio-p2.jpg"))
	if b := m.Bounds(); b.Dx() != 500 || b.Dy() != 250 || !isRed(m.At(60, 150)) {
		t.Errorf("the page is %v", b)
	}
	failCall(t, r, "edit_images", map[string]any{"changes": []map[string]any{{"path": "doc.pdf", "to": "x", "pages": "9"}}}, ErrInput)
}

// A picture that is not taken, a strip of one, is said; a small one has its
// own dots (audit 31/12).
func TestPicturesNotTaken(t *testing.T) {
	dir, _, r := organizer(t, Config{}, map[string]string{"strisce.pdf": pdfWith(t, 600, 10), "piccola.pdf": pdfWith(t, 30, 30)})
	if said := failCall(t, r, "edit_images", images(nil, "strisce.pdf", "x"), ErrInput); !strings.Contains(said, "kept in strips") {
		t.Errorf("said %q", said)
	}
	mustCall(t, r, "edit_images", images(nil, "piccola.pdf", "p"))
	if m, _ := pictureAt(t, filepath.Join(dir, "p", "piccola-p1-1.png")); m.Bounds().Dx() != 30 || m.Bounds().Dy() != 30 {
		t.Errorf("%v", m.Bounds())
	}
}

// What moves is told, whatever it is kept as; what is not read here too,
// whatever its name; a picture already light gets no heavier (audit 31/12).
func TestEditImagesTells(t *testing.T) {
	still := "GIF89a\x01\x00\x01\x00\x00\x00\x00"
	frame := ",\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00"
	for data, want := range map[string]bool{
		still + frame + ";": false, still + frame + frame + ";": true, still + "!\xf9\x04\x00\x00\x00\x00\x00" + frame + ";": false, still + ",": false, "GIF8": false,
		"\x89PNG....acTL....IDAT": true, "\x89PNG....IDAT..acTL": false, "RIFF\x00\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x02": true, "RIFF\x00\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x10": false,
	} {
		if moves([]byte(data)) != want {
			t.Errorf("%q moves: %v", data, !want)
		}
	}
	var light bytes.Buffer
	if err := jpeg.Encode(&light, halves(300, 200), &jpeg.Options{Quality: 20}); err != nil {
		t.Fatal(err)
	}
	dir, _, r := organizer(t, Config{}, map[string]string{"a.jpg": light.String(), "b.jpg": "II*\x00......", "alta.png": string(pngBytes(t, 4, 17000))})
	mustCall(t, r, "edit_images", images(nil, "a.jpg", "c.jpg"))
	if got, _ := os.ReadFile(filepath.Join(dir, "c.jpg")); len(got) > light.Len() {
		t.Errorf("%d from %d", len(got), light.Len())
	}
	// what is said of one picture goes for it, and before what is said of all
	each := map[string]any{"width": 50, "changes": []map[string]any{{"path": "a.jpg", "to": "d.png", "width": 30}, {"path": "a.jpg", "to": "e.png"}}}
	if said := mustCall(t, r, "edit_images", each); !strings.Contains(said, "d.png: 30x20") || !strings.Contains(said, "e.png: 50x33") {
		t.Errorf("said %q", said)
	}
	failCall(t, r, "edit_images", images(nil, "b.jpg", "b.png"), ErrCannot)
	if said := failCall(t, r, "edit_images", images(nil, "alta.png", "alta.webp"), ErrInput); !strings.Contains(said, "16383") {
		t.Errorf("said %q", said)
	}
}

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, halves(w, h)); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
