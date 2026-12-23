// redact.go: secrets taken out of a text before a model reads it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package redact hides the secrets in a text (API keys, passwords, private
// keys) before a model, a log or a saved conversation gets it: each becomes
// a mark that says what it was and never its value,
// [hidden-key:anthropic:k7f2qm].
//
// A secret is known by its form (the prefixes services give their keys, a
// PEM block, a JWT, a password in a URL) or by the name beside it
// (api_key = …, whatever the service). It is found also written badly:
// broken over lines, its hyphens turned to spaces, with characters that do
// not show, in base64, hex or percent-encoding.
//
// The mark of a value is the same everywhere in one Filter, so that a file
// read with marks can be written back whole: [Filter.Restore] puts back the
// values, and only those the caller has at hand (the file's own).
//
// A secret found once is then known in the same Filter, told again with no
// name beside it. What never had one ("gelato2024" alone) is not found, nor what
// a program set on hiding a value has transformed: a filter lowers what
// leaks, it does not replace permissions and a sandbox.
package redact

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"hash/maphash"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// Found is a secret in a text: its bytes [Start, End) and its kind, a
// service's name (anthropic, github) or what it is (password, private-key).
type Found struct {
	Start, End int
	Kind       string
}

// Filter hides secrets. Safe for concurrent use; the marks of two Filters
// differ.
type Filter struct {
	key   []byte
	seed  maphash.Seed
	mu    sync.Mutex
	clean map[uint64]struct{} // texts looked at with nothing found
	gen   uint64              // bumped whenever learn clears clean
	// the secrets hidden so far, the last ones and those before
	now, before *known
}

// New returns a Filter whose marks are its own: a mark says nothing of its
// value to who has not the Filter.
func New() *Filter {
	key := make([]byte, 32)
	_, _ = rand.Read(key) // never fails (crypto/rand)
	return WithKey(key)
}

// WithKey is New with the marks of key (random, a secret itself): those of
// a saved conversation are then known when the program starts again.
func WithKey(key []byte) *Filter {
	return &Filter{key: key, seed: maphash.MakeSeed(), clean: map[uint64]struct{}{}, now: &known{}, before: &known{}}
}

// minSecret is the shortest text looked at: "pwd=ab12x".
const minSecret = 8

// maxClean bounds the texts remembered as clean: a conversation is sent
// whole at each turn, and looked at once.
const maxClean = 1 << 14

// Text is s with its secrets as marks, and whether it held any.
func (f *Filter) Text(s string) (string, bool) {
	if len(s) < minSecret {
		return s, false
	}
	at := maphash.String(f.seed, s)
	f.mu.Lock()
	_, clean := f.clean[at]
	gen := f.gen
	f.mu.Unlock()
	if clean {
		return s, false
	}
	found := f.find(s)
	if len(found) == 0 {
		f.mu.Lock()
		if f.gen == gen {
			if len(f.clean) >= maxClean {
				clear(f.clean)
			}
			f.clean[at] = struct{}{}
		}
		f.mu.Unlock()
		return s, false
	}
	return f.marked(s, found), true
}

// marked is s with found as marks.
func (f *Filter) marked(s string, found []Found) string {
	var b strings.Builder
	last := 0
	for _, x := range found {
		b.WriteString(s[last:x.Start])
		b.WriteString(f.mark(x.Kind, s[x.Start:x.End]))
		last = x.End
	}
	b.WriteString(s[last:])
	return b.String()
}

var base32low = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

// mark is what stands for value: its kind and its tag.
func (f *Filter) mark(kind, value string) string {
	return "[hidden-key:" + kind + ":" + f.tag(value) + "]"
}

// numbers are a listing's, within a key of many lines.
var numbers = regexp.MustCompile(`(?m)^(?:[ \t]*[0-9]{1,7}\t)?[ \t]*|\r`)

// tag is 6 letters of a keyed hash, enough to tell a conversation's
// secrets apart: the same for a key read with its lines numbered. Who has
// the Filter hide its own guesses can tell a password it guessed.
func (f *Filter) tag(value string) string {
	h := hmac.New(sha256.New, f.key)
	_, _ = h.Write([]byte(numbers.ReplaceAllString(value, "")))
	return base32low.EncodeToString(h.Sum(nil))[:6]
}

func tagOf(mark string) string { return mark[len(mark)-7 : len(mark)-1] }

var markForm = regexp.MustCompile(`\[hidden-key:[a-z0-9-]{1,32}:[a-z2-7]{6}\]`)

// HasMark says whether s holds a mark.
func HasMark(s string) bool { return strings.Contains(s, "[hidden-key:") && markForm.MatchString(s) }

// Dots is s with each secret, or its mark, as dots: for a title or a list,
// where a person reads it.
func Dots(s string) string {
	found := Find(s)
	for i := len(found) - 1; i >= 0; i-- {
		s = s[:found[i].Start] + dots + s[found[i].End:]
	}
	return markForm.ReplaceAllLiteralString(s, dots)
}

const dots = "••••••"

// Restore is s with each mark as the value it stands for, taken from the
// texts of from alone. A mark that is itself written in the first (a text
// about marks) stays. ok is false when a mark is of none of them: s is then
// not to be used.
func (f *Filter) Restore(s string, from ...string) (out string, ok bool) {
	if !HasMark(s) {
		return s, true
	}
	values := f.values(from)
	ok = true
	out = markForm.ReplaceAllStringFunc(s, func(m string) string {
		v, known := values[tagOf(m)]
		if !known {
			ok = false
			return m
		}
		return v
	})
	return out, ok
}

// values are the secrets of the texts of from, and the marks written in the
// first, by tag.
func (f *Filter) values(from []string) map[string]string {
	values := map[string]string{}
	for i, text := range from {
		if i == 0 {
			for _, m := range markForm.FindAllString(text, -1) {
				values[tagOf(m)] = m
			}
		}
		for _, x := range f.find(text) {
			v := text[x.Start:x.End]
			values[f.tag(v)] = v
			if !strings.Contains(v, "\n") {
				continue
			}
			for _, line := range linesOf(v) { // as Of shows it
				values[f.tag(line)] = line
			}
		}
	}
	return values
}

// Find returns the secrets of s in order, none over another.
func Find(s string) []Found {
	if len(s) < minSecret {
		return nil
	}
	marks := markForm.FindAllStringIndex(s, -1)
	v := read(masked(s, marks))
	all := v.all(slices.Concat(byForm(v.s), byPlace(v.s), byName(v.s), encoded(v.s)))
	if v.from != nil { // what the reading may have spoilt
		all = append(all, byForm(masked(s, marks))...)
	}
	if strings.Contains(v.s, "\n") {
		j := v.joined()
		all = append(all, j.all(append(byExactForm(j.s), encoded(j.s)...))...)
	}
	return merged(all, marks)
}

// masked is s with its marks as signs that say nothing, as long.
func masked(s string, marks [][]int) string {
	if len(marks) == 0 {
		return s
	}
	b := []byte(s)
	for _, m := range marks {
		copy(b[m[0]:m[1]], bytes.Repeat([]byte("~"), m[1]-m[0]))
	}
	return string(b)
}

// merged sorts all and joins those that overlap, under the name of the
// first. The marks already in the text stay: a find around one is what is
// beside it.
func merged(all []Found, marks [][]int) []Found {
	slices.SortStableFunc(all, func(a, b Found) int {
		if a.Start != b.Start {
			return a.Start - b.Start
		}
		return b.End - a.End
	})
	var out []Found
	for _, x := range all {
		n := len(out)
		switch {
		case x.End <= x.Start:
		case n > 0 && x.Start < out[n-1].End:
			out[n-1].End = max(out[n-1].End, x.End)
		default:
			out = append(out, x)
		}
	}
	return without(out, marks)
}

// minRest is what beside a mark is still worth hiding.
const minRest = 4

// without is list with no mark in it.
func without(list []Found, marks [][]int) []Found {
	if len(marks) == 0 {
		return list
	}
	var out []Found
	m := 0
	for _, x := range list {
		for m < len(marks) && marks[m][1] <= x.Start {
			m++
		}
		out = append(out, beside(x, marks[m:])...)
	}
	return out
}

// beside is what of x is in none of marks, whole when it meets none.
func beside(x Found, marks [][]int) []Found {
	if len(marks) == 0 || marks[0][0] >= x.End {
		return []Found{x}
	}
	var out []Found
	add := func(start, end int) {
		if end-start >= minRest {
			out = append(out, Found{start, end, x.Kind})
		}
	}
	for _, m := range marks {
		if m[0] >= x.End {
			break
		}
		add(x.Start, m[0])
		x.Start = m[1]
	}
	add(x.Start, x.End)
	return out
}
