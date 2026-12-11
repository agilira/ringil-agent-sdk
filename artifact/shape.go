// shape.go: a media's shape and length, read from its file
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"image"
	_ "image/gif"  // the shapes of the images the standard library reads
	_ "image/jpeg" // the same
	_ "image/png"  // the same
	"io"
	"strconv"
	"strings"
)

// Shape is a media's width and height, in pixels, and its length, in
// seconds: zero where the file does not say it in a way read here (an
// MP3's length, a WebM's shape). The app then measures it as it loads.
type Shape struct {
	Width    int     `json:"width,omitzero"`
	Height   int     `json:"height,omitzero"`
	Duration float64 `json:"duration,omitzero"`
}

// maxHead bounds what is read of a file's start to find its shape: an
// image's header, an SVG's first element.
const maxHead = 64 << 10

// Probe reads the shape of a media of kind and media type from f; an
// error only where f could not be read (a shape not found is none, not
// an error): never kept as the file's (audit 11/12).
func Probe(f io.ReaderAt, size int64, kind, mediaType string) (Shape, error) {
	head := make([]byte, min(size, maxHead))
	n, err := f.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return Shape{}, err
	}
	head = head[:n]
	switch {
	case kind == SVG:
		return svgShape(head), nil
	case kind == Image:
		return imageShape(head), nil
	case isWAV(head):
		return wavShape(head), nil
	case mp4Family(mediaType):
		return mp4Shape(&budgeted{f: f, left: maxBoxReads}, size), nil
	}
	return Shape{}, nil
}

// maxBoxReads bounds the reads of a movie's walk, all its levels
// together: a file of boxes upon boxes costs no more (audit 11/12).
const maxBoxReads = 4096

// budgeted is f read at most left times more, then as if it ended.
type budgeted struct {
	f    io.ReaderAt
	left int
}

func (b *budgeted) ReadAt(p []byte, off int64) (int, error) {
	if b.left <= 0 {
		return 0, io.EOF
	}
	b.left--
	return b.f.ReadAt(p, off)
}

// imageShape is a raster image's: the ones the standard library reads,
// and WebP, whose header says it plainly.
func imageShape(head []byte) Shape {
	c, format, err := image.DecodeConfig(bytes.NewReader(head))
	if err != nil {
		return webpShape(head)
	}
	if format == "jpeg" && turned(jpegOrientation(head)) {
		// a phone's photo, stored on its side: shown upright (the
		// browser turns it), its place turned too (11/12)
		return Shape{Width: c.Height, Height: c.Width}
	}
	return Shape{Width: c.Width, Height: c.Height}
}

// turned says whether an EXIF orientation shows the picture turned a
// quarter (5 to 8): its width the stored height.
func turned(orientation int) bool { return orientation >= 5 && orientation <= 8 }

// JPEGOrientation is the EXIF orientation of a JPEG's head (1 to 8), 0
// where it says none: what a small copy of it turns to be upright, as
// the browser turns the picture itself.
func JPEGOrientation(head []byte) int { return jpegOrientation(head) }

// jpegOrientation is the EXIF orientation of a JPEG's head (1 to 8), 0
// where it says none: its APP1 Exif segment, before the picture's data.
func jpegOrientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 0
	}
	for at := 2; ; {
		marker, seg, end, ok := jpegSegment(b, at)
		if !ok {
			return 0
		}
		if marker == 0xE1 && bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			return tiffOrientation(seg[6:])
		}
		at = end
	}
}

// jpegSegment is the segment at at: its marker, its body and where the
// next starts; false where it is cut, or is the picture's data (no more
// segments after it).
func jpegSegment(b []byte, at int) (byte, []byte, int, bool) {
	for at+1 < len(b) && b[at] == 0xFF && b[at+1] == 0xFF {
		at++ // fill bytes before a marker, as decoders read them (audit 11/12)
	}
	if at+4 > len(b) || b[at] != 0xFF {
		return 0, nil, 0, false
	}
	marker, size := b[at+1], int(binary.BigEndian.Uint16(b[at+2:at+4]))
	end := at + 2 + size
	if size < 2 || end > len(b) || marker == 0xDA {
		return 0, nil, 0, false
	}
	return marker, b[at+4 : end], end, true
}

// shortValue is an IFD entry's value when it is one SHORT (type 3,
// count 1), as Orientation is; 0 otherwise (a malformed entry turns
// nothing: the browser's reading).
func shortValue(e []byte, order binary.ByteOrder) int {
	if order.Uint16(e[2:4]) != 3 || order.Uint32(e[4:8]) != 1 {
		return 0
	}
	return int(order.Uint16(e[8:10]))
}

// orientationTag is EXIF's Orientation, in the first IFD.
const orientationTag = 0x0112

// tiffOrientation reads Orientation from a TIFF header and its first IFD.
func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 0
	}
	var order binary.ByteOrder
	switch string(t[0:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0
	}
	if order.Uint16(t[2:4]) != 42 { // not TIFF: the browser turns nothing either
		return 0
	}
	ifd := int64(order.Uint32(t[4:8]))
	if ifd+2 > int64(len(t)) {
		return 0
	}
	n := int64(order.Uint16(t[ifd : ifd+2]))
	for i := range n {
		e := ifd + 2 + i*12
		if e+12 > int64(len(t)) {
			return 0
		}
		if order.Uint16(t[e:e+2]) == orientationTag {
			return shortValue(t[e:e+12], order)
		}
	}
	return 0
}

// webpShape reads a WebP's canvas from its first chunk: VP8X (extended),
// VP8L (lossless) or VP8 (lossy).
func webpShape(b []byte) Shape {
	if len(b) < 30 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return Shape{}
	}
	if read, ok := webpChunks[string(b[12:16])]; ok {
		return read(b[20:30])
	}
	return Shape{}
}

// webpChunks read the canvas from the first 10 bytes of each chunk's
// body.
var webpChunks = map[string]func([]byte) Shape{
	"VP8X": func(b []byte) Shape {
		w := int(b[4]) | int(b[5])<<8 | int(b[6])<<16
		h := int(b[7]) | int(b[8])<<8 | int(b[9])<<16
		return Shape{Width: w + 1, Height: h + 1}
	},
	"VP8L": func(b []byte) Shape {
		if b[0] != 0x2f {
			return Shape{}
		}
		bits := binary.LittleEndian.Uint32(b[1:5])
		return Shape{Width: int(bits&0x3fff) + 1, Height: int(bits>>14&0x3fff) + 1}
	},
	"VP8 ": func(b []byte) Shape {
		if b[3] != 0x9d || b[4] != 0x01 || b[5] != 0x2a {
			return Shape{}
		}
		w := binary.LittleEndian.Uint16(b[6:8]) & 0x3fff
		h := binary.LittleEndian.Uint16(b[8:10]) & 0x3fff
		return Shape{Width: int(w), Height: int(h)}
	},
}

// svgShape reads an SVG's width and height, else its viewBox's: the
// shape it is drawn in. A width in percent, or none, says nothing.
func svgShape(head []byte) Shape {
	d := xml.NewDecoder(bytes.NewReader(head))
	d.Strict = false
	for {
		tok, err := d.Token()
		if err != nil {
			return Shape{}
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if el.Name.Local != "svg" {
			return Shape{}
		}
		return svgSize(el.Attr)
	}
}

func svgSize(attrs []xml.Attr) Shape {
	var w, h, box string
	for _, a := range attrs {
		switch a.Name.Local {
		case "width":
			w = a.Value
		case "height":
			h = a.Value
		case "viewBox":
			box = a.Value
		}
	}
	if s := sized(length(w), length(h)); s != (Shape{}) {
		return s
	}
	if f := strings.Fields(strings.ReplaceAll(box, ",", " ")); len(f) == 4 {
		return sized(length(f[2]), length(f[3]))
	}
	return Shape{}
}

// sized is a shape of w x h rounded, when both are known.
func sized(w, h float64) Shape {
	if w <= 0 || h <= 0 {
		return Shape{}
	}
	return Shape{Width: int(w + 0.5), Height: int(h + 0.5)}
}

// length is an SVG length in pixels: a number, "px" or none after it;
// anything else (percent, em) is 0.
func length(v string) float64 {
	n, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(v), "px"), 64)
	if err != nil || n <= 0 || n > 1e6 {
		return 0
	}
	return n
}

// isWAV says whether head starts a WAVE file.
func isWAV(head []byte) bool {
	return len(head) >= 12 && string(head[0:4]) == "RIFF" && string(head[8:12]) == "WAVE"
}

// wavShape is a WAVE file's length: its data's size over its bytes per
// second, both in the chunks at its start.
func wavShape(head []byte) Shape {
	var rate, data uint32
	for at := 12; at+8 <= len(head); {
		id, size := string(head[at:at+4]), binary.LittleEndian.Uint32(head[at+4:at+8])
		body := at + 8
		switch {
		case id == "fmt " && body+12 <= len(head):
			rate = binary.LittleEndian.Uint32(head[body+8 : body+12])
		case id == "data":
			data = size
		}
		if data > 0 && rate > 0 {
			return Shape{Duration: float64(data) / float64(rate)}
		}
		next := int64(body) + int64(size) + int64(size&1) // chunks are padded to even
		if next > int64(len(head)) {
			break
		}
		at = int(next)
	}
	return Shape{}
}

// mp4Family are the media types of the ISO base media file format (MP4,
// QuickTime, M4A): their shape and length are in the movie's header.
func mp4Family(mediaType string) bool {
	switch mediaType {
	case "video/mp4", "video/quicktime", "video/x-m4v", "audio/mp4", "audio/x-m4a":
		return true
	}
	return false // raw AAC, MP3, WebM, Ogg: none of its boxes
}

// box is one of an MP4's boxes: its type, and where its body is.
type box struct {
	kind      string
	body, end int64
}

// boxes are the boxes between from and to.
func boxes(f io.ReaderAt, from, to int64) []box {
	var out []box
	for at := from; at+8 <= to && len(out) < 1024; {
		b, ok := boxAt(f, at, to)
		if !ok {
			break
		}
		out = append(out, b)
		at = b.end
	}
	return out
}

// boxAt is the box at at, within to: false where its header is cut or
// its size is out of bounds.
func boxAt(f io.ReaderAt, at, to int64) (box, bool) {
	var h [16]byte
	if _, err := f.ReadAt(h[:8], at); err != nil {
		return box{}, false
	}
	size, body := int64(binary.BigEndian.Uint32(h[0:4])), at+8
	switch size {
	case 0: // to the end
		size = to - at
	case 1: // a 64-bit size follows
		if _, err := f.ReadAt(h[8:16], at+8); err != nil {
			return box{}, false
		}
		large := binary.BigEndian.Uint64(h[8:16])
		if large > uint64(to-at) { // #nosec G115 -- to > at: the walk's own bounds; past the file, never read as negative
			return box{}, false
		}
		size, body = int64(large), at+16 // #nosec G115 -- at most to-at, checked above
	}
	if size < body-at || at+size > to {
		return box{}, false
	}
	return box{kind: string(h[4:8]), body: body, end: at + size}, true
}

// mp4Shape reads the movie's length from mvhd and its picture's shape
// from the first track's tkhd that has one (a sound's has none).
func mp4Shape(f io.ReaderAt, size int64) Shape {
	var s Shape
	for _, top := range boxes(f, 0, size) {
		if top.kind != "moov" {
			continue
		}
		for _, b := range boxes(f, top.body, top.end) {
			switch {
			case b.kind == "mvhd":
				s.Duration = mvhdLength(f, b)
			case b.kind == "trak" && s.Width == 0:
				s.Width, s.Height = trakShape(f, b)
			}
		}
	}
	return s
}

// mvhdLength is the movie header's duration over its time scale.
func mvhdLength(f io.ReaderAt, b box) float64 {
	var h [32]byte
	if b.body+int64(len(h)) > b.end { // its own bytes only, never its neighbours'
		return 0
	}
	if _, err := f.ReadAt(h[:], b.body); err != nil {
		return 0
	}
	var scale uint32
	var length uint64
	if h[0] == 1 { // version 1: 64-bit times
		scale, length = binary.BigEndian.Uint32(h[20:24]), binary.BigEndian.Uint64(h[24:32])
	} else {
		scale, length = binary.BigEndian.Uint32(h[12:16]), uint64(binary.BigEndian.Uint32(h[16:20]))
	}
	if scale == 0 {
		return 0
	}
	return float64(length) / float64(scale)
}

// trakShape is a track header's width and height (16.16 fixed point).
func trakShape(f io.ReaderAt, trak box) (int, int) {
	for _, b := range boxes(f, trak.body, trak.end) {
		if b.kind != "tkhd" {
			continue
		}
		var v [1]byte
		if _, err := f.ReadAt(v[:], b.body); err != nil {
			return 0, 0
		}
		at := b.body + 76 // version 0: 32-bit times
		if v[0] == 1 {
			at = b.body + 88
		}
		if at+8 > b.end {
			return 0, 0
		}
		var wh [8]byte
		if _, err := f.ReadAt(wh[:], at); err != nil {
			return 0, 0
		}
		return int(binary.BigEndian.Uint32(wh[0:4]) >> 16), int(binary.BigEndian.Uint32(wh[4:8]) >> 16)
	}
	return 0, 0
}

// ShapeOf is a's shape, read from its file as it is now: zero for one
// not a media, or whose file is gone. The app sizes a media's place with
// it before the media loads (11/12: a chat opened at its end, its images
// loading under the fold).
func ShapeOf(a Artifact) (Shape, error) {
	if !IsMedia(a.Kind) {
		return Shape{}, nil
	}
	f, size, err := open(a)
	if err != nil {
		return Shape{}, err
	}
	defer closeFile(f)
	return Probe(f, size, a.Kind, a.MediaType)
}

// IsMedia says whether kind is a picture, a video or a sound: the kinds
// with a shape.
func IsMedia(kind string) bool {
	switch kind {
	case Image, SVG, Video, Audio:
		return true
	}
	return false
}
