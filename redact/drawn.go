// drawn.go: what a machine drew, what a person wrote, what a program names
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package redact

import (
	"math"
	"regexp"
	"strings"
)

var exampleOf = regexp.MustCompile(`(?i)^(?:<[^<>]*>|\[[^\[\]]*\]|\{\{.*|\*?\|[A-Z0-9_]+\|\*?|%s|%v|\.{3,}.*|\*{3,}.*|x{4,}.*|…+)$|your[-_ ]|example|placeholder|change[-_]?me|xxxx|\*\*\*\*|redacted|insert[-_ ]|\.\.\.$|…$`)

// example: v is there to be replaced: <key>, xxxx, your-key.
func example(v string) bool { return exampleOf.MatchString(v) || few(v) }

// few: v repeats a character or two ("aaaaaaaa", "0000").
func few(v string) bool {
	seen := map[rune]bool{}
	for _, r := range v {
		seen[r] = true
		if len(seen) > 2 {
			return false
		}
	}
	return true
}

// kinds of characters in a value.
type chars struct{ lower, upper, digit, other int }

func charsOf(v string) (c chars) {
	for i := range len(v) {
		switch b := v[i]; {
		case lower(b) || b >= 0x80:
			c.lower++
		case upper(b):
			c.upper++
		case digit(b):
			c.digit++
		default:
			c.other++
		}
	}
	return c
}

func (c chars) letters() int { return c.lower + c.upper }

// random: v has digits among letters, and no character much more often
// than the others.
func random(v string) bool {
	c := charsOf(v)
	return c.digit > 0 && c.letters() > 0 && entropy(v) >= 3
}

// drawn: v is random, and no words joined.
func drawn(v string) bool { return random(v) && !wordy(v) }

// entropy is Shannon's, in bits a character.
func entropy(v string) float64 {
	var count [256]int
	for i := range len(v) {
		count[v[i]]++
	}
	e := 0.0
	for _, c := range count {
		if c > 0 {
			p := float64(c) / float64(len(v))
			e -= p * math.Log2(p)
		}
	}
	return e
}

var pieces = regexp.MustCompile(`[A-Za-z0-9\x{80}-\x{ffff}]+`)

// plainPiece is a word, a number, or a number with its unit.
var plainPiece = regexp.MustCompile(`^(?:[A-Z]?[a-z\x{80}-\x{ffff}]+|[A-Z]+|[0-9]+[a-z]*|v[0-9]+|[A-Z]?[a-z]{2,}[0-9]{1,4}|[A-Z]{2,6}[0-9]{1,4})$`)

// wordy: v is made of words and numbers a person joined
// (color-primary-500-hover, 2024-12-23, db-credentials-2024-prod).
func wordy(v string) bool {
	if manySigns(v) {
		return false
	}
	all := pieces.FindAllString(v, -1)
	plain := 0
	for _, p := range all {
		if plainPiece.MatchString(p) && len(p) <= 20 {
			plain++
		}
	}
	return len(all) > 1 && plain*2 > len(all) && longest(all) <= 20
}

// manySigns: no one joins words with four different signs.
func manySigns(v string) bool {
	signs := map[rune]bool{}
	for _, r := range v {
		if r < 0x80 && !letter(r) && (r < '0' || r > '9') {
			signs[r] = true
		}
	}
	return len(signs) > 3
}

func letter(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' }

// mixedCase: v is long and its capitals are anywhere, as no name's.
func mixedCase(v string) bool {
	c := charsOf(v)
	return len(v) >= 20 && c.upper*4 > len(v) && c.lower*4 > len(v)
}

func longest(list []string) (n int) {
	for _, p := range list {
		n = max(n, len(p))
	}
	return n
}

var (
	hexKey  = regexp.MustCompile(`^(?:[0-9a-f]{32,}|[0-9A-F]{32,})$`)
	uuid    = regexp.MustCompile(`(?i)^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$`)
	address = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)
	longRun = regexp.MustCompile(`[A-Za-z0-9+/_]{20,}`)
)

// dense: v holds one long draw, in both cases and with digits: no name a
// program makes of words, dates and numbers.
func dense(v string) bool {
	run := longRun.FindString(v)
	c := charsOf(run)
	return random(run) && c.lower > 1 && c.upper > 1 && !wordy(v)
}

// code is a value a program computes or refers to, no value itself.
var code = regexp.MustCompile(`^(?:\$\{?[A-Za-z_]\w*\}?|\$_.*|\$\(.*|\$[A-Za-z_]\w*(?:->|\[|\().*|%[A-Za-z_]+%|\{\{?.*|[A-Za-z_$][\w$.:>?-]*[(\[](?:[^)\]]*[)\]].*)?|/[\w./-]+|~/.*|\.{1,2}/.*|[A-Za-z]:\\.*|https?://.*|arn:.*|sha(?:1|256|512)[:-].*|@[A-Za-z].*)$`)

// member is a program's names joined: form.password, a::b, row->pw.
var member = regexp.MustCompile(`^!?[A-Za-z_$][\w$]*(?:(?:\?\.|\.|::|->)[A-Za-z_$][\w$]*)+(?:$|[^\w])`)

// constant is a name in capitals: DB_PASSWORD.
var constant = regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+$`)

func program(v string) bool {
	return code.MatchString(v) || member.MatchString(v) || constant.MatchString(v)
}

// strong: v is a password no word looks like: 8 characters of three kinds.
func strong(v string) bool {
	c := charsOf(v)
	kinds := 0
	for _, n := range []int{c.lower, c.upper, c.digit, c.other} {
		if n > 0 {
			kinds++
		}
	}
	return len(v) >= 8 && c.digit > 0 && c.letters() > 0 && kinds >= 3 && !strings.ContainsAny(v, "/")
}

// named: v is a word and a number, a thing's name (FullPass2024, Gold2024!,
// VIP2024Milano) as much as a poor password.
func named(v string) bool { return wordAndNumber.MatchString(v) }

var wordAndNumber = regexp.MustCompile(`^(?:[A-Za-z]{3,}[0-9]{1,4}|[A-Za-z]{3,}[0-9]{4}[A-Z]?[a-z]{2,})[!?]?$`)
