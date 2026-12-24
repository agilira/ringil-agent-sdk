// briefshown.go: a project's instructions changed, for the user to see
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"strings"
	"unicode"
)

// A project's description is what every chat of it works by. The agent
// writes it at once, with no question, and the step's row has it as it was
// and as it is, with a button that puts it back (BriefChanged.tsx; Antonio,
// 24/12: which words are the user's own was tried, stopped little and
// asked much).

// briefShown is the line of a tool's answer the chat shows that from.
func briefShown(id, name, before, after string) string {
	if strings.TrimSpace(before) == strings.TrimSpace(after) {
		return ""
	}
	return "\n" + saidJSON(map[string]any{"instructions_shown_to_the_user": map[string]string{"id": id, "name": name, "before": before, "after": after}})
}

const (
	joiner    = '\u200d'
	nonJoiner = '\u200c'
	blackFlag = '\U0001F3F4'
)

// seenText is s without what no one sees, in which a text can be hidden
// from who reads it: controls, format characters, those of private use, the
// variation selectors past one. What joins letters and emoji stays, once.
// Subdivision flags (England, Scotland, Wales) are allowed only when bounded
// to at most 6 lowercase ASCII/digit tag runes terminated by CANCEL TAG.
func seenText(s string) string {
	var b strings.Builder
	var last rune
	text := []rune(s)
	for i := 0; i < len(text); i++ {
		r := text[i]
		if unseen(r) || joins(r) && joins(last) {
			continue
		}
		b.WriteRune(r)
		last = r
		if r == blackFlag {
			tags := flagTags(text[i+1:])
			b.WriteString(string(tags))
			i += len(tags)
		}
	}
	return b.String()
}

// flagTags are the tags text begins with when they draw a flag: one to six,
// and the one that ends them.
func flagTags(text []rune) []rune {
	n := 0
	for n < len(text) && n < 6 && isSubdivisionTag(text[n]) {
		n++
	}
	if n == 0 || n == len(text) || text[n] != 0xE007F {
		return nil
	}
	return text[:n+1]
}

func isSubdivisionTag(r rune) bool {
	return (r >= 0xE0061 && r <= 0xE007A) || (r >= 0xE0030 && r <= 0xE0039)
}

func joins(r rune) bool { return r == joiner || r == nonJoiner || r >= 0xFE00 && r <= 0xFE0F }

func unseen(r rune) bool {
	switch {
	case r == '\n' || r == '\t' || joins(r):
		return false
	case r >= 0xE0100 && r <= 0xE01EF, r == 0x3164, r == 0x115F, r == 0x1160, r == 0xFFA0, r == 0x034F:
		return true
	}
	return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Co, unicode.Cs)
}
