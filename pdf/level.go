// level.go: pages whose drawing leaves something open
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// levelled is the PDF with the pages that leave a cut or a scale open closed,
// nil when there are none: what is put on such a page was not seen, or went
// smaller elsewhere (31/12). One its author protected is left as it is.
func (s *session) levelled() ([]byte, error) {
	closed, err := s.protected()
	if err != nil || closed {
		return nil, err
	}
	f := s.parsed()
	if f == nil || f.EnsurePageCount() != nil {
		return nil, nil
	}
	if some, err := s.levelAll(f); err != nil || !some {
		return nil, err
	}
	var out bytes.Buffer
	err = api.WriteContext(s.ctx, f, &out)
	return out.Bytes(), err
}

// levelAll closes the pages of f, and says whether some were to be.
func (s *session) levelAll(f *model.Context) (some bool, err error) {
	for n := 1; n <= f.PageCount; n++ {
		if err := s.ctx.Err(); err != nil {
			return false, err
		}
		done, err := s.level(f, n)
		if err != nil {
			return false, err
		}
		some = some || done
	}
	return some, nil
}

// maxPage bounds what a page draws, all its pieces together: a small PDF may
// hold much more than there is memory for.
const maxPage = 128 << 20

// level closes page n, and says whether it was to be.
func (s *session) level(f *model.Context, n int) (bool, error) {
	page, _, _, err := f.PageDict(s.ctx, n, false)
	if err != nil || page == nil {
		return false, err
	}
	left := int64(maxPage)
	content, ok := contentsOf(f, page, func(x types.StreamDict) ([]byte, bool) {
		err := x.DecodeWithLimit(max(1, left)) // 0 would be no limit
		left -= int64(len(x.Content))
		return x.Content, err == nil && left >= 0
	})
	if !ok || len(content) == 0 {
		return false, nil // it draws nothing
	}
	d := depthOf(content)
	if d.lacks == 0 && d.net <= 0 && !d.cut {
		return false, nil
	}
	return d.even(f, page)
}

// even puts before and after what page draws the states it lacks.
func (d depth) even(f *model.Context, page types.Dict) (bool, error) {
	before, err := f.StreamDictIndRef([]byte(strings.Repeat("q ", d.lacks+1) + "\n"))
	if err != nil {
		return false, err
	}
	after, err := f.StreamDictIndRef([]byte("\n" + strings.Repeat("Q ", d.lacks+1+d.net)))
	if err != nil {
		return false, err
	}
	return true, wrap(f, page, *before, *after)
}

// contentsOf is what page draws, each piece read by unpack; false when one
// could not be. The pieces are apart from one another: a word, or a remark,
// ends where its piece does.
func contentsOf(f *model.Context, page types.Dict, unpack func(types.StreamDict) ([]byte, bool)) ([]byte, bool) {
	o, _ := f.Dereference(page["Contents"])
	pieces, many := o.(types.Array)
	if !many && o != nil {
		pieces = types.Array{o}
	}
	var all []byte
	for _, o := range pieces {
		x, _, err := f.DereferenceStreamDict(o)
		if err != nil {
			return nil, false
		}
		if x == nil {
			continue
		}
		piece, ok := unpack(*x)
		if !ok {
			return nil, false
		}
		all = append(append(all, piece...), '\n')
	}
	return all, true
}

// depth is how a drawing keeps (q) and gives back (Q) the state it draws in.
type depth struct {
	net   int  // those kept, less those given back
	lacks int  // the most given back that were never kept
	cut   bool // a cut is made outside of all
}

func depthOf(content []byte) (d depth) {
	before := ""
	for t := (tokens{left: content}); ; {
		word, ok := t.next()
		if !ok {
			return d
		}
		if word == "ID" {
			t.image()
		}
		d.take(word, before)
		before = word
	}
}

// take counts a word of the drawing, that comes after another.
func (d *depth) take(word, before string) {
	switch word {
	case "q":
		d.net++
	case "Q":
		d.net--
		d.lacks = max(d.lacks, -d.net)
	case "W", "W*":
		d.cut = d.cut || d.net+d.lacks <= 0
	case "Tr": // from 4 on, texts cut too
		d.cut = d.cut || before >= "4" && d.net+d.lacks <= 0
	}
}

// tokens are the words of a drawing, its texts left out.
type tokens struct {
	left []byte
	name string // the last name gone past
	lost bool   // where something ends was not told for sure
}

const (
	spaces = "\x00\t\n\f\r "
	marks  = "()<>[]{}/%"
)

func (t *tokens) next() (string, bool) {
	for {
		t.left = bytes.TrimLeft(t.left, spaces)
		if len(t.left) == 0 {
			return "", false
		}
		switch t.left[0] {
		case '(':
			t.text()
		case '%':
			t.past(bytes.IndexAny(t.left, "\r\n"))
		case '<':
			t.angle()
		case '/':
			t.left = t.left[1:]
			t.name = t.word()
		case ')', '>', '[', ']', '{', '}':
			t.left = t.left[1:]
		default:
			return t.word(), true
		}
	}
}

// angle goes past where a list begins, or a text written in numbers.
func (t *tokens) angle() {
	if bytes.HasPrefix(t.left, []byte("<<")) {
		t.left = t.left[2:]
		return
	}
	end := bytes.IndexByte(t.left, '>')
	t.lost = t.lost || end < 0 || !hexed(t.left[1:end])
	t.past(end)
}

// hexed: b is a text written in numbers.
func hexed(b []byte) bool {
	return bytes.IndexFunc(b, func(r rune) bool { return !strings.ContainsRune("0123456789abcdefABCDEF"+spaces, r) }) < 0
}

// past goes on after the byte at i, to the end when there is none.
func (t *tokens) past(i int) {
	if i < 0 {
		i = len(t.left) - 1
	}
	t.left = t.left[i+1:]
}

func (t *tokens) word() string {
	n := bytes.IndexAny(t.left, spaces+marks)
	if n < 0 {
		n = len(t.left)
	}
	word := string(t.left[:n])
	t.left = t.left[n:]
	return word
}

// text goes past a text, with those in it.
func (t *tokens) text() {
	in := 0
	for i := 0; i < len(t.left); i++ {
		switch t.left[i] {
		case '\\':
			i++
		case '(':
			in++
		case ')':
			if in--; in == 0 {
				t.left = t.left[i+1:]
				return
			}
		}
	}
	t.left, t.lost = nil, true
}

// image goes past the bytes of a picture drawn in place. Its end may be told
// by its bytes too: it is sure when another picture begins before the next.
func (t *tokens) image() {
	end, sure := pictureEnd(t.left)
	t.lost = t.lost || !sure
	t.left = t.left[end:]
	if next, _ := pictureEnd(t.left); next < len(t.left) && (!bytes.Contains(t.left[:next], []byte("BI")) || !bytes.Contains(t.left[:next], []byte("ID"))) {
		t.lost = true
	}
}

// pictureEnd is where the first EI alone in b ends, all of b for none; not sure
// when one not so alone, that may be the end too, comes before.
func pictureEnd(b []byte) (end int, sure bool) {
	sure = true
	for at := 0; ; {
		i := bytes.Index(b[at:], []byte("EI"))
		if i < 0 {
			return len(b), false
		}
		i, at = at+i, at+i+2
		if at < len(b) && bytes.IndexByte([]byte(spaces+marks+"qQ"), b[at]) < 0 {
			continue
		}
		if i > 0 && bytes.IndexByte([]byte(spaces), b[i-1]) >= 0 && (at == len(b) || bytes.IndexByte([]byte(spaces), b[at]) >= 0) {
			return at, sure
		}
		sure = false
	}
}
