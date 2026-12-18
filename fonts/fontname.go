// fontname.go: a font file's family name and pitch
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package fonts

import (
	"encoding/binary"
	"io"
	"unicode/utf16"
)

// A font file (TrueType, OpenType, a collection of them) is read only
// where its names and its pitch are: the table directory, the "name" and
// "post" tables. Ours, not a font library's: those parse the whole font
// and refused some a system has (18/12: Noto Sans, x/image's sfnt).

// Bounds on what a file may claim, so that a damaged or hostile one
// costs nothing: each part is read once, whole, into memory, at most
// its bound (red team 18/12: a collection of 256 faces on one directory
// and a name table of 4,096 records, read a field at a time, took 8.8 s).
const (
	maxFaces     = 256
	maxTables    = 512
	maxRecords   = 4096
	maxName      = 1024
	maxNameTable = 256 << 10
)

// face is one font of a file: its family, and whether it is monospaced.
type face struct {
	family string
	mono   bool
}

func be16(b []byte, off int) (uint16, bool) {
	if off < 0 || off+2 > len(b) {
		return 0, false
	}
	return binary.BigEndian.Uint16(b[off:]), true
}

func be32(b []byte, off int) (uint32, bool) {
	if off < 0 || off+4 > len(b) {
		return 0, false
	}
	return binary.BigEndian.Uint32(b[off:]), true
}

// read is n bytes of r at off, fewer where the file ends; nil when it
// has none there.
func read(r io.ReaderAt, off int64, n int) []byte {
	if off < 0 || n <= 0 {
		return nil
	}
	b := make([]byte, n)
	got, _ := r.ReadAt(b, off)
	if got == 0 {
		return nil
	}
	return b[:got]
}

// names is the faces of the font file r: one, or a collection's each;
// faces on the same directory, or the same name table, read once.
func names(r io.ReaderAt) []face {
	var out []face
	families := map[int64]string{} // a name table's offset → its family
	for _, at := range starts(r) {
		if f, ok := faceAt(r, at, families); ok {
			out = append(out, f)
		}
	}
	return out
}

// starts is where each font of the file r starts, each once: 0 for a
// font alone, a collection's offsets; none for a file that is not a
// font.
func starts(r io.ReaderAt) []int64 {
	head := read(r, 0, 12)
	tag, ok := be32(head, 0)
	switch {
	case !ok:
		return nil
	case tag == 0x00010000, tag == 0x4f54544f, tag == 0x74727565: // 1.0, OTTO, true
		return []int64{0}
	case tag != 0x74746366: // ttcf
		return nil
	}
	n, _ := be32(head, 8)
	if n == 0 || n > maxFaces {
		return nil
	}
	return uniqueOffsets(read(r, 12, int(4*n)))
}

// uniqueOffsets is a collection's faces' offsets, each once.
func uniqueOffsets(offs []byte) []int64 {
	seen := map[int64]bool{}
	out := make([]int64, 0, len(offs)/4)
	for i := range len(offs) / 4 {
		if off, ok := be32(offs, 4*i); ok && !seen[int64(off)] {
			seen[int64(off)] = true
			out = append(out, int64(off))
		}
	}
	return out
}

// table is a table of a font: where it starts, how long it is; at -1,
// none.
type table struct {
	at   int64
	size uint32
}

// tables are the font's name and post tables, from its directory at at,
// read whole at once; the first of each tag.
func tables(r io.ReaderAt, at int64) (name, post table, ok bool) {
	name, post = table{at: -1}, table{at: -1}
	n, ok := be16(read(r, at+4, 2), 0)
	if !ok || n > maxTables {
		return name, post, false
	}
	dir := read(r, at+12, 16*int(n))
	if len(dir) < 16*int(n) {
		return name, post, false
	}
	for i := range int(n) {
		tag, _ := be32(dir, 16*i)
		off, _ := be32(dir, 16*i+8)
		size, _ := be32(dir, 16*i+12)
		switch {
		case tag == 0x6e616d65 && name.at < 0: // name
			name = table{int64(off), size}
		case tag == 0x706f7374 && post.at < 0: // post
			post = table{int64(off), size}
		}
	}
	return name, post, true
}

// faceAt reads the font whose table directory starts at at; families
// keeps the name tables read.
func faceAt(r io.ReaderAt, at int64, families map[int64]string) (face, bool) {
	name, post, ok := tables(r, at)
	if !ok || name.at < 0 {
		return face{}, false
	}
	family, read := families[name.at]
	if !read {
		family = familyName(r, name)
		families[name.at] = family
	}
	if family == "" {
		return face{}, false
	}
	return face{family: family, mono: monospaced(r, post)}, true
}

// monospaced: the post table says the font is (isFixedPitch).
func monospaced(r io.ReaderAt, post table) bool {
	if post.at < 0 {
		return false
	}
	fixed, ok := be32(read(r, post.at+12, 4), 0)
	return ok && fixed != 0
}

// The name IDs of a family: the typographic one (a family of many
// weights, as pickers show it), else the legacy one.
const (
	nameFamily            = 1
	nameTypographicFamily = 16
)

// record is a name table's record of a family's name, the best of its
// kind found.
type record struct {
	rank      int
	platform  uint16
	off, size uint16
}

// familyName is the name table's family, as a picker shows it: in
// English when it has it. The table is read whole, at most
// maxNameTable; a name past that is not read.
func familyName(r io.ReaderAt, t table) string {
	size := int(min(t.size, maxNameTable))
	b := read(r, t.at, size)
	strs, ok := be16(b, 4)
	if !ok {
		return ""
	}
	best := familyRecords(b, int(strs))
	for _, id := range []uint16{nameTypographicFamily, nameFamily} {
		rec, has := best[id]
		if !has {
			continue
		}
		start := int(strs) + int(rec.off)
		if s := decodeName(rec.platform, b[start:start+int(rec.size)]); s != "" {
			return s
		}
	}
	return ""
}

// familyRecords is the best record of each family's name ID, its text
// inside the table b.
func familyRecords(b []byte, strs int) map[uint16]record {
	best := map[uint16]record{}
	count, ok := be16(b, 2)
	if !ok || count > maxRecords {
		return best
	}
	for i := range int(count) {
		id, rec, ok := readRecord(b, 6+12*i)
		if !ok || strs+int(rec.off)+int(rec.size) > len(b) {
			continue
		}
		if have, has := best[id]; !has || rec.rank > have.rank {
			best[id] = rec
		}
	}
	return best
}

// readRecord is the name record at at, when it is of a family's name in
// a language read.
func readRecord(b []byte, at int) (uint16, record, bool) {
	platform, _ := be16(b, at)
	lang, _ := be16(b, at+4)
	id, _ := be16(b, at+6)
	length, _ := be16(b, at+8)
	off, ok := be16(b, at+10)
	rank := rankOf(platform, lang)
	if !ok || (id != nameFamily && id != nameTypographicFamily) || length > maxName || rank == 0 {
		return 0, record{}, false
	}
	return id, record{rank, platform, off, length}, true
}

// rankOf: Windows' English first, then Windows' other, Unicode's, Mac's
// English; 0 for a record not read.
func rankOf(platform, lang uint16) int {
	switch {
	case platform == 3 && lang == 0x409:
		return 4
	case platform == 3:
		return 3
	case platform == 0:
		return 2
	case platform == 1 && lang == 0:
		return 1
	}
	return 0
}

func decodeName(platform uint16, raw []byte) string {
	if platform == 1 {
		out := make([]rune, 0, len(raw))
		for _, c := range raw {
			if c >= 0x80 {
				return "" // Mac Roman's upper half: the Windows record has it
			}
			out = append(out, rune(c))
		}
		return string(out)
	}
	if len(raw)%2 != 0 {
		return ""
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = binary.BigEndian.Uint16(raw[2*i:])
	}
	return string(utf16.Decode(units))
}
