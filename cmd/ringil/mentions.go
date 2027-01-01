// mentions.go: a file named in a command
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func isTokenRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '.' || r == '-'
}

// mentionsToken reports whether command contains name bounded by non-token
// runes, without compiling a regexp per file.
func mentionsToken(command, name string) bool {
	if name == "" {
		return false
	}
	for from := 0; ; {
		i := strings.Index(command[from:], name)
		if i < 0 {
			return false
		}
		start := from + i
		end := start + len(name)
		leftOK := true
		if start > 0 {
			r, _ := utf8.DecodeLastRuneInString(command[:start])
			leftOK = !isTokenRune(r)
		}
		rightOK := true
		if end < len(command) {
			r, _ := utf8.DecodeRuneInString(command[end:])
			rightOK = !isTokenRune(r)
		}
		if leftOK && rightOK {
			return true
		}
		from = start + len(name)
	}
}
