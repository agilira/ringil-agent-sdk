// fit.go: the oldest attachments leave a request that cannot carry them all
//
// An API takes a request of so many bytes at most (Gemini 20 MB, OpenAI's
// and Anthropic's about 32), attachments in base64 inside: past it every
// turn after would be refused. Each provider says what it sends and its
// bound; the oldest attachments go first, a note in their place, so the
// turns before stay the same for the prompt cache.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import "strconv"

// SentAttachments are the attachments of msgs a request sends, oldest
// first, a tool's result's before its message's parts (the order
// [DropOldest] takes them): those keep says, every one for nil.
func SentAttachments(msgs []Message, keep func(Part) bool) []Part {
	var out []Part
	for _, m := range msgs {
		if m.Result != nil {
			out = appendWanted(out, m.Result.Images, keep)
		}
		out = appendWanted(out, m.Parts, keep)
	}
	return out
}

func appendWanted(out, parts []Part, keep func(Part) bool) []Part {
	for _, p := range parts {
		if wanted(p, keep) {
			out = append(out, p)
		}
	}
	return out
}

func wanted(p Part, keep func(Part) bool) bool { return p.Attached() && (keep == nil || keep(p)) }

// Overflow is how many of sizes, oldest first, must go for the rest to
// fit in max.
func Overflow(sizes []int, max int) int {
	total := 0
	for _, s := range sizes {
		total += s
	}
	drop := 0
	for drop < len(sizes) && total > max {
		total -= sizes[drop]
		drop++
	}
	return drop
}

// FitBytes is msgs with the oldest attachments keep says replaced by a
// note, until the rest fit in max bytes; what keep leaves out (what the
// request does not send) neither counts nor goes.
func FitBytes(msgs []Message, max int, keep func(Part) bool) []Message {
	sent := SentAttachments(msgs, keep)
	sizes := make([]int, len(sent))
	for i, p := range sent {
		sizes[i] = len(p.Data)
	}
	return DropOldest(msgs, Overflow(sizes, max), keep)
}

// DropOldest is msgs without their oldest n attachments keep says, a note
// in each place one left; msgs itself when n is 0. The messages given
// are not changed.
func DropOldest(msgs []Message, n int, keep func(Part) bool) []Message {
	if n <= 0 {
		return msgs
	}
	out := append([]Message(nil), msgs...)
	for i := 0; i < len(out) && n > 0; i++ {
		var gone int
		out[i], gone = dropFrom(out[i], n, keep)
		n -= gone
	}
	return out
}

// dropFrom takes up to n attachments out of m, its tool result's first,
// leaving a note; it returns how many it took.
func dropFrom(m Message, n int, keep func(Part) bool) (Message, int) {
	taken := 0
	if m.Result != nil {
		if kept, gone := withoutOldest(m.Result.Images, n, keep); gone > 0 {
			res := *m.Result
			res.Images = kept
			res.Content += "\n[" + countedAttachments(gone) + " the tool returned here no longer shown]"
			m.Result, taken = &res, gone
		}
	}
	if kept, gone := withoutOldest(m.Parts, n-taken, keep); gone > 0 {
		m.Parts = append(kept, Part{Type: PartText, Text: "\n[" + countedAttachments(gone) + " sent here no longer shown]"})
		taken += gone
	}
	return m, taken
}

// withoutOldest is parts without their first n attachments keep says, in
// a new slice with room for a note, and how many went.
func withoutOldest(parts []Part, n int, keep func(Part) bool) ([]Part, int) {
	kept, gone := make([]Part, 0, len(parts)+1), 0
	for _, p := range parts {
		if gone < n && wanted(p, keep) {
			gone++
			continue
		}
		kept = append(kept, p)
	}
	return kept, gone
}

// countedAttachments is n attachments, as a note counts them.
func countedAttachments(n int) string {
	if n == 1 {
		return "1 attachment"
	}
	return strconv.Itoa(n) + " attachments"
}
