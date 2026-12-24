// rawcall.go: a tool call a model wrote as text, kept from the person
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package openai

import (
	"regexp"
	"strings"
)

// rawMarks open a call in a model's own markup, which its server is to
// read and sometimes leaves in the text (24/12: after a refused command,
// "<｜DSML｜ calls>" shown as the answer). Their bars are full-width: they
// are the model's own tokens.
var rawMarks = []string{"<｜DSML｜", "<｜tool▁call"}

var (
	// rawEnd is a reply that ends on such a mark: the model stopped there,
	// for its call to be run. One it writes about has more after it: a
	// word, a full stop, the backticks that close it.
	rawEnd = regexp.MustCompile(`</?｜[^<>]*>\s*$`)
	// rawCalls opens the calls of a reply, rawInvoke one of them.
	rawCalls  = regexp.MustCompile(`<｜(?:DSML｜\s*[a-z_]*calls|tool▁calls▁begin)`)
	rawInvoke = regexp.MustCompile(`<｜(?:DSML｜\s*invoke|tool▁call▁begin)`)
	// rawNamed is one with its tool's name, rawDone what closes the calls.
	rawNamed = regexp.MustCompile(`<｜DSML｜\s*invoke\s+name="|<｜tool▁call▁begin｜>[^<>]*<｜tool▁sep｜>\s*[^\s<]`)
	rawDone  = regexp.MustCompile(`</｜DSML｜\s*[a-z_]*calls\s*>|<｜tool▁calls▁end｜>`)
)

// rawGate lets a reply's text through up to the first of rawMarks, whole
// or in pieces. From there it is held to the reply's end, which alone tells
// a call from words about one.
type rawGate struct {
	off     bool            // asked with no tools: whatever the reply holds is its text
	said    strings.Builder // what was let through
	held    string          // short partial-mark prefix before holding latches
	heldBuf strings.Builder // full held tail once a raw mark is latched
	holding bool
	cut     bool
}

// pass is what of delta can be shown now.
func (g *rawGate) pass(delta string) string {
	if g.off {
		return delta
	}
	if g.holding {
		g.heldBuf.WriteString(delta)
		return ""
	}
	text := g.held + delta
	keep := firstMark(text)
	rem := text[keep:]
	if hasFullMark(rem) {
		g.holding = true
		g.held = ""
		g.heldBuf.WriteString(rem)
	} else {
		g.held = rem
	}
	g.said.WriteString(text[:keep])
	return text[:keep]
}

// hasFullMark reports whether s starts with a complete token from rawMarks.
func hasFullMark(s string) bool {
	for _, m := range rawMarks {
		if strings.HasPrefix(s, m) {
			return true
		}
	}
	return false
}

// rest is what was held, once the reply is over, up to the call in it (what
// the model said after it tells of a work not done); short: the reply was
// stopped at its length, a call in it unended.
func (g *rawGate) rest(short bool) string {
	held := g.held
	if g.holding {
		held = g.heldBuf.String()
		g.heldBuf.Reset()
		g.holding = false
	}
	g.held = ""
	at := min(callAt(held, short), g.namedAt(held))
	g.cut = at < len(held)
	return held[:at]
}

// callAt is where the call text ends with begins; its length for none.
func callAt(text string, short bool) int {
	first := firstMark(text)
	if first == len(text) || !rawEnd.MatchString(text) && !(short && rawInvoke.MatchString(text)) {
		return len(text)
	}
	if all := rawCalls.FindAllStringIndex(text, -1); len(all) > 0 {
		return all[len(all)-1][0]
	}
	return first
}

// namedAt is where a call with its tool's name begins in text, whatever comes
// after it and whether there is such a tool: one made up is never shown, nor
// can it run (Antonio, 24/12). One in code is an example. The text's length
// for none.
func (g *rawGate) namedAt(text string) int {
	for _, m := range rawNamed.FindAllStringIndex(text, -1) {
		at := m[0]
		if all := rawCalls.FindAllStringIndex(text[:at], -1); len(all) > 0 && !rawDone.MatchString(text[all[len(all)-1][0]:at]) {
			at = all[len(all)-1][0]
		}
		if !quoted(g.said.String()+text[:at], text[at:]) {
			return at
		}
	}
	return len(text)
}

// quoted: the call that rest begins with, before it before, is in code: in
// a block still open, or closed by a delimiter whose opener appears in before.
func quoted(before, rest string) bool {
	if inFence(before) {
		return true
	}
	if done := rawDone.FindStringIndex(rest); done != nil {
		rest = rest[done[1]:]
	}
	rest = strings.TrimLeft(rest, " \t\n>")
	switch {
	case strings.HasPrefix(rest, "```"):
		return strings.Count(before, "```")%2 == 1
	case strings.HasPrefix(rest, "`"):
		return strings.Count(before[strings.LastIndexByte(before, '\n')+1:], "`")%2 == 1
	case strings.HasPrefix(rest, "</code>"):
		return strings.LastIndex(before, "<code>") > strings.LastIndex(before, "</code>")
	}
	return false
}

// inFence: text ends in a block of code still open.
func inFence(text string) bool {
	fences := 0
	for line := range strings.Lines(text) {
		line = strings.TrimLeft(line, " \t>-*")
		if strings.HasPrefix(line, "```") && strings.Count(line, "```") == 1 ||
			strings.HasPrefix(line, "~~~") && strings.Count(line, "~~~") == 1 {
			fences++
		}
	}
	return fences%2 == 1
}

// firstMark is where the first of rawMarks is in text, or what may begin
// one at its end; its length for none.
func firstMark(text string) int {
	at := len(text) - begun(text)
	for _, m := range rawMarks {
		if i := strings.Index(text, m); i >= 0 {
			at = min(at, i)
		}
	}
	return at
}

// begun is how many bytes at the end of text begin one of rawMarks.
func begun(text string) int {
	at := strings.LastIndexByte(text, '<')
	if at < 0 {
		return 0
	}
	for _, m := range rawMarks {
		if strings.HasPrefix(m, text[at:]) {
			return len(text) - at
		}
	}
	return 0
}

// withoutRaw is a whole reply's body up to the call in it, and
// whether there was one.
func withoutRaw(body string, tools, short bool) (string, bool) {
	g := rawGate{off: !tools}
	text := g.pass(body)
	return text + g.rest(short), g.cut
}

// show gives the person's sink text, and keeps it.
func (s *streamState) show(text string) error {
	if text == "" {
		return nil
	}
	s.text.WriteString(text)
	return s.sink(text)
}
