// shape_test.go: the shapes read from the files
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func shapeOf(data []byte, kind, mediaType string) Shape {
	s, err := Probe(bytes.NewReader(data), int64(len(data)), kind, mediaType)
	if err != nil {
		panic(err) // a reader of bytes fails no read
	}
	return s
}

// A post 4:5, a story 9:16: each image in its own shape, so the gallery
// lays it out before it loads.
func TestImageShapes(t *testing.T) {
	m := image.NewRGBA(image.Rect(0, 0, 40, 50))
	encoders := map[string]func(*bytes.Buffer) error{
		"png":  func(b *bytes.Buffer) error { return png.Encode(b, m) },
		"jpeg": func(b *bytes.Buffer) error { return jpeg.Encode(b, m, nil) },
		"gif":  func(b *bytes.Buffer) error { return gif.Encode(b, m, nil) },
	}
	for name, encode := range encoders {
		var b bytes.Buffer
		if err := encode(&b); err != nil {
			t.Fatal(err)
		}
		if got := shapeOf(b.Bytes(), Image, "image/"+name); got != (Shape{Width: 40, Height: 50}) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// webp is a WebP's first 30 bytes: RIFF, WEBP, then chunk and body.
func webp(chunk string, body []byte) []byte {
	b := append([]byte("RIFF\x00\x00\x00\x00WEBP"+chunk+"\x00\x00\x00\x00"), body...)
	return append(b, make([]byte, 30)...)
}

// The three kinds of WebP, each with its own header.
func TestWebPShapes(t *testing.T) {
	ext := make([]byte, 10)
	copy(ext[4:], []byte{1079 & 0xff, 1079 >> 8, 0, 1349 & 0xff, 1349 >> 8, 0}) // 1080x1350, less one
	lossless := []byte{0x2f, 0, 0, 0, 0}
	binary.LittleEndian.PutUint32(lossless[1:], uint32(1080-1)|uint32(1920-1)<<14)
	lossy := []byte{0, 0, 0, 0x9d, 0x01, 0x2a, 0, 0, 0, 0}
	binary.LittleEndian.PutUint16(lossy[6:], 1920)
	binary.LittleEndian.PutUint16(lossy[8:], 1080)
	cases := []struct {
		name string
		data []byte
		want Shape
	}{
		{"extended", webp("VP8X", ext), Shape{Width: 1080, Height: 1350}},
		{"lossless", webp("VP8L", lossless), Shape{Width: 1080, Height: 1920}},
		{"lossy", webp("VP8 ", lossy), Shape{Width: 1920, Height: 1080}},
		{"not one", []byte("RIFF\x00\x00\x00\x00WAVEfmt "), Shape{}},
	}
	for _, c := range cases {
		if got := shapeOf(c.data, Image, "image/webp"); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// An SVG is drawn in its width and height, else its viewBox; one sized
// in percent says nothing (the app measures it).
func TestSVGShapes(t *testing.T) {
	cases := map[string]Shape{
		`<svg xmlns="http://www.w3.org/2000/svg" width="120px" height="80">`: {Width: 120, Height: 80},
		`<?xml version="1.0"?><!-- logo --><svg viewBox="0 0 1080 1350">`:    {Width: 1080, Height: 1350},
		`<svg viewBox="0,0,16,9" width="100%" height="100%">`:                {Width: 16, Height: 9},
		`<svg width="100%" height="100%">`:                                   {},
		`<html><svg width="10" height="10">`:                                 {},
		`<svg width="-5" height="10">`:                                       {},
		`<svg width="1e9" height="10" viewBox="0 0 not numbers">`:            {},
	}
	for src, want := range cases {
		if got := shapeOf([]byte(src), SVG, "image/svg+xml"); got != want {
			t.Errorf("%s: %+v, want %+v", src, got, want)
		}
	}
}

// wav is a WAVE file of n bytes of sound at rate bytes per second, with
// a chunk of its own before them (a LIST, as many writers add).
func wav(rate, n uint32) []byte {
	var b bytes.Buffer
	b.WriteString("RIFF\x00\x00\x00\x00WAVE")
	b.WriteString("fmt ")
	fmtBody := make([]byte, 16)
	binary.LittleEndian.PutUint32(fmtBody[8:], rate)
	_ = binary.Write(&b, binary.LittleEndian, uint32(16))
	b.Write(fmtBody)
	b.WriteString("LIST")
	_ = binary.Write(&b, binary.LittleEndian, uint32(3))
	b.WriteString("abc\x00") // odd: padded to even
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, n)
	return b.Bytes()
}

func TestWAVLength(t *testing.T) {
	if got := shapeOf(wav(176400, 176400*3), Audio, "audio/wav"); got != (Shape{Duration: 3}) {
		t.Fatalf("%+v", got)
	}
}

// mp4box is an MP4 box of kind around body.
func mp4box(kind string, body ...[]byte) []byte {
	all := bytes.Join(body, nil)
	out := binary.BigEndian.AppendUint32(nil, uint32(8+len(all)))
	return append(append(out, kind...), all...)
}

// mvhd0 and tkhd0 are version 0 headers: a movie of length/scale
// seconds, a track of w x h.
func mvhd0(scale, length uint32) []byte {
	b := make([]byte, 100)
	binary.BigEndian.PutUint32(b[12:], scale)
	binary.BigEndian.PutUint32(b[16:], length)
	return mp4box("mvhd", b)
}

func tkhd(version byte, w, h uint32) []byte {
	b := make([]byte, 96)
	b[0] = version
	at := 76
	if version == 1 {
		at = 88
	}
	binary.BigEndian.PutUint32(b[at:], w<<16)
	binary.BigEndian.PutUint32(b[at+4:], h<<16)
	return mp4box("tkhd", b)
}

// A video's shape and length are in its moov, at the start or at the
// end; the sound's track has no shape and is passed over.
func TestMP4Shape(t *testing.T) {
	sound := mp4box("trak", tkhd(0, 0, 0))
	picture := mp4box("trak", tkhd(1, 1080, 1920))
	moov := mp4box("moov", mvhd0(1000, 8500), sound, picture)
	mdat := mp4box("mdat", make([]byte, 64))
	for name, file := range map[string][]byte{
		"moov first": bytes.Join([][]byte{mp4box("ftyp", []byte("isom")), moov, mdat}, nil),
		"moov last":  bytes.Join([][]byte{mp4box("ftyp", []byte("isom")), mdat, moov}, nil),
	} {
		got := shapeOf(file, Video, "video/mp4")
		if got != (Shape{Width: 1080, Height: 1920, Duration: 8.5}) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// a voiceover in M4A: its length, no shape
	m4a := mp4box("moov", mvhd0(44100, 44100*12), sound)
	if got := shapeOf(m4a, Audio, "audio/mp4"); got != (Shape{Duration: 12}) {
		t.Errorf("m4a: %+v", got)
	}
}

// A file cut short, or lying about its boxes, gives no shape and never a
// panic or a loop.
func TestBrokenFilesGiveNoShape(t *testing.T) {
	huge := binary.BigEndian.AppendUint32(nil, 0xffffffff)
	cases := map[string][]byte{
		"empty":      nil,
		"cut box":    append(huge, "moov"...),
		"small size": append(binary.BigEndian.AppendUint32(nil, 4), "moovxxxxxxxx"...),
		"64-bit cut": append(binary.BigEndian.AppendUint32(nil, 1), "moov"...),
		"cut tkhd":   mp4box("moov", mp4box("trak", mp4box("tkhd", make([]byte, 20)))),
		"cut mvhd":   mp4box("moov", mp4box("mvhd", make([]byte, 4))),
		// a short mvhd before a trak: its length is not read from the trak's bytes
		"short mvhd": mp4box("moov", mp4box("mvhd", []byte{1, 0, 0, 0}), mp4box("trak", tkhd(0, 0, 0))),
		"zero scale": mp4box("moov", mvhd0(0, 10)),
		"not an mp4": []byte("just words, nothing of a movie"),
	}
	for name, data := range cases {
		if got := shapeOf(data, Video, "video/mp4"); got != (Shape{}) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if got := shapeOf([]byte("RIFF\x00\x00\x00\x00WAVEfmt \xff\xff\xff\xff"), Audio, "audio/wav"); got != (Shape{}) {
		t.Errorf("wav: %+v", got)
	}
	if got := shapeOf([]byte("ID3 an mp3"), Audio, "audio/mpeg"); got != (Shape{}) {
		t.Errorf("mp3: %+v", got)
	}
}

// A 64-bit size past the file (or past what an int64 holds) ends the
// walk: never a negative size.
func TestHugeBoxSize(t *testing.T) {
	b := binary.BigEndian.AppendUint32(nil, 1)
	b = append(b, "moov"...)
	b = binary.BigEndian.AppendUint64(b, 1<<63+16)
	b = append(b, mvhd0(1, 5)...)
	if got := shapeOf(b, Video, "video/mp4"); got != (Shape{}) {
		t.Fatalf("%+v", got)
	}
}

// Any bytes, of any kind: a shape or none, never a panic nor a wait
// (the files come from the models and the web).
func FuzzProbe(f *testing.F) {
	f.Add(webp("VP8X", make([]byte, 10)), "image")
	f.Add(wav(10, 100), "audio")
	f.Add(mp4box("moov", mvhd0(1000, 10), mp4box("trak", tkhd(1, 2, 3))), "video")
	f.Add([]byte(`<svg viewBox="0 0 1 1">`), "svg")
	f.Add(withOrientation(f, 4, 3, 6, "MM"), "image")
	f.Fuzz(func(t *testing.T, data []byte, kind string) {
		for _, mt := range []string{"video/mp4", "audio/wav", "image/webp", "image/svg+xml"} {
			s := shapeOf(data, kind, mt)
			if s.Width < 0 || s.Height < 0 || s.Duration < 0 {
				t.Fatalf("%+v", s)
			}
		}
	})
}

// A media's shape from its file; nothing for a page, or a file gone.
func TestShapeOf(t *testing.T) {
	dir := realTemp(t)
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 30, 20))); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "a.png")
	if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	a := Artifact{Path: p, Kind: Image, MediaType: "image/png"}
	if got, err := ShapeOf(a); err != nil || got != (Shape{Width: 30, Height: 20}) {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := ShapeOf(Artifact{Path: p, Kind: HTML}); err != nil || got != (Shape{}) {
		t.Fatalf("a page: %+v %v", got, err)
	}
	if _, err := ShapeOf(Artifact{Path: filepath.Join(dir, "gone.png"), Kind: Image}); err == nil {
		t.Fatal("a file gone: no error")
	}
	if _, err := Probe(failing{}, 10, Image, "image/png"); err == nil {
		t.Fatal("a read failed: no error")
	}
}

// failing is a file whose reads fail.
type failing struct{}

func (failing) ReadAt([]byte, int64) (int, error) { return 0, errors.New("disk") }

// A movie of boxes upon boxes is walked within maxBoxReads reads.
func TestBoxReadsBounded(t *testing.T) {
	var moov []byte
	for range 3000 {
		moov = append(moov, 0, 0, 0, 8, 't', 'r', 'a', 'k')
	}
	data := append(binary.BigEndian.AppendUint32(nil, uint32(8+len(moov))), "moov"...)
	data = append(data, moov...)
	counted := &countingReader{r: bytes.NewReader(data)}
	if _, err := Probe(counted, int64(len(data)), Video, "video/mp4"); err != nil {
		t.Fatal(err)
	}
	if counted.n > maxBoxReads+1 {
		t.Fatalf("%d reads", counted.n)
	}
}

type countingReader struct {
	r *bytes.Reader
	n int
}

func (c *countingReader) ReadAt(p []byte, off int64) (int, error) {
	c.n++
	return c.r.ReadAt(p, off)
}

// withOrientation is a w x h JPEG whose EXIF says orientation o, in the
// byte order of order ("II" or "MM").
func withOrientation(t testing.TB, w, h int, o uint16, order string) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	var bo interface {
		binary.ByteOrder
		binary.AppendByteOrder
	} = binary.LittleEndian
	if order == "MM" {
		bo = binary.BigEndian
	}
	tiff := append([]byte(order), 0, 0)
	bo.PutUint16(tiff[2:], 42)
	tiff = bo.AppendUint32(tiff, 8)
	tiff = bo.AppendUint16(tiff, 1)                           // one entry
	tiff = bo.AppendUint16(tiff, orientationTag)              // tag
	tiff = bo.AppendUint16(tiff, 3)                           // SHORT
	tiff = bo.AppendUint32(tiff, 1)                           // one value
	tiff = append(bo.AppendUint16(tiff, o), 0, 0, 0, 0, 0, 0) // value, padded; no next IFD
	seg := append([]byte("Exif\x00\x00"), tiff...)
	app1 := append([]byte{0xFF, 0xE1}, binary.BigEndian.AppendUint16(nil, uint16(len(seg)+2))...)
	app1 = append(app1, seg...)
	jpg := b.Bytes()
	return append(append(append([]byte{}, jpg[:2]...), app1...), jpg[2:]...)
}

// A phone's photo stored on its side has its place as shown, upright.
func TestJPEGOrientation(t *testing.T) {
	for _, c := range []struct {
		o     uint16
		order string
		want  Shape
	}{
		{1, "II", Shape{Width: 40, Height: 30}},
		{6, "II", Shape{Width: 30, Height: 40}},
		{8, "MM", Shape{Width: 30, Height: 40}},
		{3, "MM", Shape{Width: 40, Height: 30}},
	} {
		if got := shapeOf(withOrientation(t, 40, 30, c.o, c.order), Image, "image/jpeg"); got != c.want {
			t.Errorf("orientation %d %s: %+v", c.o, c.order, got)
		}
	}
	filled := withOrientation(t, 40, 30, 6, "II")
	filled = append(append(append([]byte{}, filled[:2]...), 0xFF, 0xFF), filled[2:]...) // fill bytes
	if jpegOrientation(filled) != 6 {
		t.Error("fill bytes before a marker stop the walk")
	}
	notTIFF := withOrientation(t, 40, 30, 6, "II")
	notTIFF[2+4+6+2] = 0 // its TIFF magic, 42, gone
	if jpegOrientation(notTIFF) != 0 {
		t.Error("an EXIF not TIFF read")
	}
	cut := withOrientation(t, 40, 30, 6, "II")[:30] // its EXIF cut: no orientation read
	if jpegOrientation(cut) != 0 {
		t.Error("a cut EXIF read")
	}
}

// realTemp is a temporary directory at its real path (macOS: /var is a
// link; Windows: a short name): an artifact opens only there.
func realTemp(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
