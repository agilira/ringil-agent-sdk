// view.go: a text as it reads, whatever it is wrapped in
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package redact

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// view is a text and, for each of its bytes, the bytes [from, to) of the
// original it stands for; nil from: the original itself.
type view struct {
	s        string
	from, to []int
}

// back is a find of v in the original.
func (v view) back(x Found) Found {
	if v.from == nil || x.End <= x.Start {
		return x
	}
	return Found{Start: v.from[x.Start], End: v.to[x.End-1], Kind: x.Kind}
}

func (v view) all(list []Found) []Found {
	for i := range list {
		list[i] = v.back(list[i])
	}
	return list
}

// maxLayers bounds how many times a text is unwrapped: JSON in a string of
// JSON, in a log.
const maxLayers = 3

// read is s with its escapes read (JSON's, HTML's), without colours and
// characters that do not show, and with the letters that only look like
// ASCII's as ASCII's.
func read(s string) view {
	v := view{s: s}
	for range maxLayers {
		if !wrapped(v.s) {
			break
		}
		v = v.unwrapped()
	}
	return v
}

func wrapped(s string) bool {
	return strings.ContainsAny(s, "\\\x00\x1b") || strings.Contains(s, "&") && entity.MatchString(s) || strings.ContainsFunc(s, disguisedRune)
}

func disguisedRune(r rune) bool { return r >= 0x80 && (unseen(r) || shown(r) != r) }

func (v view) unwrapped() view {
	out := view{from: make([]int, 0, len(v.s)), to: make([]int, 0, len(v.s))}
	var b strings.Builder
	for i := 0; i < len(v.s); {
		text, n := next(v.s[i:])
		start, end := i, i+n
		if v.from != nil {
			start, end = v.from[i], v.to[i+n-1]
		}
		b.WriteString(text)
		for k := range len(text) {
			if n == len(text) && v.from == nil { // as it was, byte for byte
				start, end = i+k, i+k+1
			}
			out.from, out.to = append(out.from, start), append(out.to, end)
		}
		i += n
	}
	out.s = b.String()
	return out
}

var (
	entity   = regexp.MustCompile(`&(?:#[0-9]{1,6}|#[xX][0-9a-fA-F]{1,5}|quot|apos|amp|lt|gt|nbsp);`)
	entityAt = regexp.MustCompile(`^` + entity.String())
	colour   = regexp.MustCompile(`^\x1b\[[0-9;?]{0,16}[A-Za-z]`)
)

// next is what s begins with, read, and its length in s.
func next(s string) (string, int) {
	switch c := s[0]; {
	case c == '\\':
		return unescaped(s)
	case c >= utf8.RuneSelf:
		return nextRune(s)
	case c == '&':
		if e := entityAt.FindString(s[:min(len(s), 10)]); e != "" {
			return html.UnescapeString(e), len(e)
		}
	case c == 0x1b:
		return "", max(1, len(colour.FindString(s[:min(len(s), 24)])))
	case unseen(rune(c)):
		return "", 1
	}
	return s[:1], 1
}

func nextRune(s string) (string, int) {
	r, n := utf8.DecodeRuneInString(s)
	switch {
	case r == utf8.RuneError:
		return s[:n], n
	case unseen(r):
		return "", n
	}
	return string(shown(r)), n
}

var escapes = map[byte]string{'n': "\n", 't': "\t", 'r': "\r", '"': `"`, '\'': "'", '/': "/", '\\': `\`, '`': "`"}

// unescaped reads an escape of a string; one it does not know stays.
func unescaped(s string) (string, int) {
	if len(s) < 2 {
		return s, len(s)
	}
	if e, ok := escapes[s[1]]; ok {
		return e, 2
	}
	digits := map[byte]int{'u': 4, 'x': 2}[s[1]]
	if digits == 0 || len(s) < 2+digits {
		return s[:1], 1
	}
	n, err := strconv.ParseUint(s[2:2+digits], 16, 32)
	if err != nil || n >= 0xd800 && n < 0xe000 {
		return s[:1], 1
	}
	return string(rune(n)), 2 + digits // #nosec G115 -- at most four hex digits
}

func unseen(r rune) bool {
	return r != '\n' && r != '\t' && r != '\r' && r != 0x1b && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r))
}

// lookalikes are the letters of Cyrillic and Greek written as Latin ones.
var lookalikes = map[rune]rune{'а': 'a', 'е': 'e', 'о': 'o', 'р': 'p', 'с': 'c', 'х': 'x', 'у': 'y', 'і': 'i', 'ѕ': 's', 'ԁ': 'd', 'к': 'k', 'ο': 'o', 'А': 'A', 'Е': 'E', 'К': 'K', 'О': 'O', 'Р': 'P', 'С': 'C', 'Т': 'T'}

func shown(r rune) rune {
	switch {
	case r >= 0xff01 && r <= 0xff5e:
		return r - 0xfee0
	case r == 0xa0 || r == 0x202f || r >= 0x2000 && r <= 0x200a:
		return ' '
	}
	if l, ok := lookalikes[r]; ok {
		return l
	}
	return r
}

// joins is a line's end inside a string or a text: with what a program or
// a terminal puts around it, and a line's number as read_file writes it.
var joins = regexp.MustCompile(`["'\x60]?[ \t]*[+\\]?[ \t]*\r?\n(?:[ \t]*[0-9]{1,7}(?:\t|\x{2192}|\|))?[ \t>|]*[+]?[ \t]*["'\x60]?`)

// joined is v with nothing where its lines join.
func (v view) joined() view {
	var out view
	var b strings.Builder
	add := func(from, to int) {
		b.WriteString(v.s[from:to])
		for i := from; i < to; i++ {
			x := v.back(Found{Start: i, End: i + 1})
			out.from, out.to = append(out.from, x.Start), append(out.to, x.End)
		}
	}
	last := 0
	for _, m := range joins.FindAllStringIndex(v.s, -1) {
		add(last, m[0])
		last = m[1]
	}
	add(last, len(v.s))
	out.s = b.String()
	return out
}
