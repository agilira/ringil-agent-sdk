// known.go: a secret seen once is known wherever it is told again
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package redact

import (
	"slices"
	"strings"
)

// known is a set of secrets looked for in a text all at once: at each
// place by its first letters, then by the lengths there are.
type known struct {
	kinds   map[string]string // by value
	begins  [1 << 13]uint8    // a bit for each hash of the first letters
	lengths []int             // longest first
}

// headLen is how much of a value is looked for first: none is shorter.
const headLen = 5

func headOfKnown(s string) uint32 {
	h := uint32(2166136261)
	for i := range headLen {
		h = (h ^ uint32(s[i])) * 16777619
	}
	return (h ^ h>>16) & 0xffff
}

func (k *known) has(value string) bool { return k.kinds[value] != "" }

func (k *known) add(value, kind string) {
	if len(value) < headLen || k.has(value) || strings.HasSuffix(value, `\`) { // half an escape, in JSON
		return
	}
	if k.kinds == nil {
		k.kinds = map[string]string{}
	}
	k.kinds[value] = kind
	h := headOfKnown(value)
	k.begins[h>>3] |= 1 << (h & 7)
	at, there := slices.BinarySearchFunc(k.lengths, len(value), func(a, b int) int { return b - a })
	if !there {
		k.lengths = slices.Insert(k.lengths, at, len(value))
	}
}

// find returns the values of k in s, standing by themselves: within a
// longer word they are something else.
func (k *known) find(s string) []Found {
	if len(k.kinds) == 0 {
		return nil
	}
	var out []Found
	for i := 0; i+headLen <= len(s); i++ {
		h := headOfKnown(s[i:])
		if k.begins[h>>3]&(1<<(h&7)) == 0 || i > 0 && isAlnum(s[i-1]) && isAlnum(s[i]) {
			continue
		}
		if x, ok := k.at(s, i); ok {
			out = append(out, x)
			i = x.End - 1
		}
	}
	return out
}

func (k *known) at(s string, i int) (Found, bool) {
	for _, n := range k.lengths {
		end := i + n
		if end > len(s) || end < len(s) && isAlnum(s[end]) && isAlnum(s[end-1]) {
			continue
		}
		if kind := k.kinds[s[i:end]]; kind != "" {
			return Found{Start: i, End: end, Kind: kind}, true
		}
	}
	return Found{}, false
}

func isAlnum(c byte) bool { return digit(c) || lower(c) || upper(c) }

// maxKnown bounds the secrets a Filter remembers: past it the older half
// goes.
const maxKnown = 2048

// learn remembers the secrets found in s that are no word of every day,
// and forgets which texts were clean when there is a new one.
func (f *Filter) learn(s string, found []Found) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, x := range found {
		v := s[x.Start:x.End]
		if !sure(v, x.Kind) || f.now.has(v) {
			continue
		}
		if len(f.now.kinds) >= maxKnown {
			f.before, f.now = f.now, &known{}
		}
		if !f.before.has(v) {
			clear(f.clean)
			f.gen++
		}
		f.now.add(v, x.Kind)
	}
}

// sure: v is a secret also with nothing beside it that says so.
func sure(v, kind string) bool {
	if len(v) < minSecret || len(v) > maxValue || strings.ContainsAny(v, "\r\n") || example(v) {
		return false
	}
	return hasForm(kind) || longID(v) || drawnLong(v) || strong(v) && !named(v)
}

// hasForm: a kind known by how it is written, not by a name beside it.
func hasForm(kind string) bool { return kind != "password" && kind != "secret" }

// recalled finds in s what the Filter has hidden before.
func (f *Filter) recalled(s string) []Found {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append(f.now.find(s), f.before.find(s)...)
}

// find is Find with what the Filter knows, and what s itself says is a
// secret, wherever it is told again.
func (f *Filter) find(s string) []Found {
	found := Find(s)
	f.learn(s, found)
	marks := markForm.FindAllStringIndex(s, -1)
	plain := masked(s, marks)
	return merged(slices.Concat(found, saidAgain(plain, found), f.recalled(plain)), marks)
}

// saidAgain finds the secrets of found elsewhere in s.
func saidAgain(s string, found []Found) []Found {
	var k known
	for _, x := range found {
		if v := s[x.Start:x.End]; len(v) >= 6 && charsOf(v).digit > 0 && charsOf(v).letters() > 0 && !strings.Contains(v, "\n") {
			k.add(v, x.Kind)
		}
	}
	return k.find(s)
}

// Known is s with the secrets the Filter has hidden before as marks, and
// no other: for what a model wrote, which was never given one.
func (f *Filter) Known(s string) string {
	marks := markForm.FindAllStringIndex(s, -1)
	return f.marked(s, merged(f.recalled(masked(s, marks)), marks))
}

// linesOf are the lines of a secret of many that are secrets one by one:
// not a private key's first and last, nor its short end.
func linesOf(v string) []string {
	var out []string
	for _, line := range strings.Split(v, "\n") {
		line = strings.TrimSpace(line)
		if len(line) >= 16 && !strings.HasPrefix(line, "-----") && !keyHead.MatchString(line) {
			out = append(out, line)
		}
	}
	return out
}

// Of returns what hides the secrets of file in a piece of it, where their
// names may be on another page: a table's heads, the line above, or a
// private key read one line at a time.
func (f *Filter) Of(file string) func(piece string) string {
	found := Find(file)
	f.learn(file, found)
	var k known
	for _, x := range found {
		v := file[x.Start:x.End]
		if !strings.ContainsAny(v, "\r\n") {
			k.add(v, x.Kind)
			continue
		}
		for _, line := range linesOf(v) {
			k.add(line, x.Kind)
		}
	}
	return func(piece string) string {
		marks := markForm.FindAllStringIndex(piece, -1)
		return f.marked(piece, merged(k.find(masked(piece, marks)), marks))
	}
}
