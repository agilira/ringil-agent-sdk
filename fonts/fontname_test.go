package fonts

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
	"time"
	"unicode/utf16"
)

// rec is a name record of a font built for a test.
type rec struct {
	platform, lang, id uint16
	text               string
}

// sfntFont builds a font with only a name table and, when mono is not
// nil, a post table saying its pitch: what names reads.
func sfntFont(recs []rec, mono *bool) []byte {
	var strs bytes.Buffer
	name := new(bytes.Buffer)
	be := func(b *bytes.Buffer, v any) { _ = binary.Write(b, binary.BigEndian, v) }
	be(name, uint16(0))
	be(name, uint16(len(recs)))
	be(name, uint16(6+12*len(recs)))
	for _, r := range recs {
		var raw []byte
		if r.platform == 1 {
			raw = []byte(r.text)
		} else {
			for _, u := range utf16.Encode([]rune(r.text)) {
				raw = binary.BigEndian.AppendUint16(raw, u)
			}
		}
		be(name, []uint16{r.platform, 1, r.lang, r.id, uint16(len(raw)), uint16(strs.Len())})
		strs.Write(raw)
	}
	name.Write(strs.Bytes())
	tables := [][2]any{{"name", name.Bytes()}}
	if mono != nil {
		post := make([]byte, 32)
		if *mono {
			post[15] = 1
		}
		tables = append(tables, [2]any{"post", post})
	}
	var out bytes.Buffer
	be(&out, uint32(0x00010000))
	be(&out, uint16(len(tables)))
	be(&out, []uint16{0, 0, 0})
	off := 12 + 16*len(tables)
	for _, t := range tables {
		data := t[1].([]byte)
		out.WriteString(t[0].(string))
		be(&out, []uint32{0, uint32(off), uint32(len(data))})
		off += len(data)
	}
	for _, t := range tables {
		out.Write(t[1].([]byte))
	}
	return out.Bytes()
}

// collection puts fonts in a .ttc.
func collection(fonts ...[]byte) []byte {
	var out bytes.Buffer
	out.WriteString("ttcf")
	_ = binary.Write(&out, binary.BigEndian, uint32(0x00010000))
	_ = binary.Write(&out, binary.BigEndian, uint32(len(fonts)))
	off := 12 + 4*len(fonts)
	for _, f := range fonts {
		_ = binary.Write(&out, binary.BigEndian, uint32(off))
		off += len(f)
	}
	var body bytes.Buffer
	base := out.Len()
	for _, f := range fonts {
		// each font's offsets are from the file's start: shift them
		shifted := slices.Clone(f)
		n := binary.BigEndian.Uint16(f[4:])
		for i := range int(n) {
			at := 12 + 16*i + 8
			binary.BigEndian.PutUint32(shifted[at:], binary.BigEndian.Uint32(f[at:])+uint32(base+body.Len()))
		}
		body.Write(shifted)
	}
	out.Write(body.Bytes())
	return out.Bytes()
}

func facesOf(data []byte) []face { return names(bytes.NewReader(data)) }

// The family a picker shows: the typographic one (Lato, not Lato
// Black), in English, Windows' record first; a monospaced one says it.
func TestAFontsFamilyIsAsPickersShowIt(t *testing.T) {
	yes, no := true, false
	cases := []struct {
		font []byte
		want []face
	}{
		{sfntFont([]rec{{3, 0x409, 1, "Lato Black"}, {3, 0x409, 16, "Lato"}}, &no), []face{{"Lato", false}}},
		{sfntFont([]rec{{3, 0x410, 1, "Carattere"}, {3, 0x409, 1, "Typeface"}}, nil), []face{{"Typeface", false}}},
		{sfntFont([]rec{{1, 0, 1, "Monaco"}}, &yes), []face{{"Monaco", true}}},
		{sfntFont([]rec{{3, 0x409, 1, "Noto Sans 日本"}}, nil), []face{{"Noto Sans 日本", false}}},
		// none of a family's names: not a face
		{sfntFont([]rec{{3, 0x409, 4, "Full Name"}}, nil), nil},
		// a collection: each face
		{collection(sfntFont([]rec{{3, 0x409, 1, "Noto Sans CJK JP"}}, nil), sfntFont([]rec{{3, 0x409, 1, "Noto Sans Mono CJK JP"}}, &yes)),
			[]face{{"Noto Sans CJK JP", false}, {"Noto Sans Mono CJK JP", true}}},
	}
	for i, c := range cases {
		if got := facesOf(c.font); !slices.Equal(got, c.want) {
			t.Errorf("%d: %+v, want %+v", i, got, c.want)
		}
	}
}

// A damaged file, cut anywhere, is no face and never a panic.
func TestADamagedFontIsNone(t *testing.T) {
	good := collection(sfntFont([]rec{{3, 0x409, 1, "Inter"}}, nil))
	for n := range len(good) {
		_ = facesOf(good[:n])
	}
	for _, bad := range [][]byte{nil, []byte("wOF2...."), []byte("ttcf\x00\x01\x00\x00\xff\xff\xff\xff")} {
		if got := facesOf(bad); got != nil {
			t.Fatalf("%q: %+v", bad, got)
		}
	}
}

func FuzzNames(f *testing.F) {
	f.Add(sfntFont([]rec{{3, 0x409, 1, "Inter"}}, nil))
	f.Fuzz(func(t *testing.T, data []byte) { _ = facesOf(data) })
}

// A file built to cost the most (red team 18/12: 8.8 s) is read in a
// moment: 256 faces, each its own directory of 512 tables and its own
// name table of 4,096 records, all of them a family's.
func TestTheWorstFontIsReadInAMoment(t *testing.T) {
	const faces, tabs, recs = maxFaces, maxTables, maxRecords
	name := []byte{0, 'X'}
	dirLen := 12 + 16*tabs
	nameLen := 6 + 12*recs + len(name)
	face := dirLen + nameLen
	b := make([]byte, 12+4*faces+faces*face)
	put16 := func(o int, v uint16) { binary.BigEndian.PutUint16(b[o:], v) }
	put32 := func(o int, v uint32) { binary.BigEndian.PutUint32(b[o:], v) }
	put32(0, 0x74746366)
	put32(8, faces)
	for i := range faces {
		dir := 12 + 4*faces + i*face
		nt := dir + dirLen
		put32(12+4*i, uint32(dir))
		put32(dir, 0x00010000)
		put16(dir+4, tabs)
		for j := range tabs {
			r := dir + 12 + 16*j
			put32(r, 0x6e616d65)
			put32(r+8, uint32(nt))
			put32(r+12, uint32(nameLen))
		}
		put16(nt+2, recs)
		put16(nt+4, uint16(6+12*recs))
		for j := range recs {
			r := nt + 6 + 12*j
			put16(r, 3)
			put16(r+4, 0x409)
			put16(r+6, 1)
			put16(r+8, uint16(len(name)))
		}
		copy(b[nt+6+12*recs:], name)
	}
	start := time.Now()
	got := names(bytes.NewReader(b))
	if took := time.Since(start); took > time.Second || len(got) != faces || got[0].family != "X" {
		t.Fatalf("%d faces, %q, in %v", len(got), got[0].family, took)
	}
	t.Logf("%d bytes read in %v", len(b), time.Since(start))
}
