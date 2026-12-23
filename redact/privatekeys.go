// privatekeys.go: private keys, whole or a page of one
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package redact

import (
	"regexp"
	"strings"
)

var (
	beginKey = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]{0,40}PRIVATE KEY(?: BLOCK)?-----`)
	endKey   = regexp.MustCompile(`-----END [A-Z0-9 ]{0,40}PRIVATE KEY(?: BLOCK)?-----`)
	// a key's line, after what a listing puts before it
	keyLine = regexp.MustCompile(`^(?:[^\s=]{0,200}[:-][0-9]{1,7}[:-]|[ \t]*[0-9]{1,7}(?:\t|\x{2192}|\|)|[+>-]|[ \t])?[ \t]*([A-Za-z0-9+/]{16,76}={0,2})[ \t]*$`)
	// what else is between a key's first line and its last
	keyHead = regexp.MustCompile(`^[^A-Za-z0-9]{0,8}(?:[0-9]{1,7}\s+)?(?:(?:Proc-Type|DEK-Info|Version|Comment|Hash):.*|=[A-Za-z0-9+/]{4}|#.*|~+)?\s*$`)
	body    = regexp.MustCompile(`[A-Za-z0-9+/=]{40,}`)
)

// maxPEM bounds a key.
const maxPEM = 64 << 10

// privateKeys finds the keys that say they are, and the lines of those
// whose first line is on another page.
func privateKeys(s string) []Found {
	if len(s) < 40 {
		return nil
	}
	var out []Found
	if strings.Contains(s, "-----BEGIN ") {
		last := 0
		for _, m := range beginKey.FindAllStringIndex(s, -1) {
			if m[0] < last {
				continue
			}
			if end := keyEnd(s, m[1]); end > m[1] {
				out = append(out, Found{Start: m[0], End: end, Kind: "private-key"})
				last = end
			}
		}
	}
	if strings.Contains(s, "\n") {
		out = append(out, keyPages(s)...)
	}
	return out
}

// keyEnd is where the key ends whose first line ends at from; from when
// there is no key after it (a program that writes one).
func keyEnd(s string, from int) int {
	rest := s[from:min(len(s), from+maxPEM)]
	if again := beginKey.FindStringIndex(rest); again != nil {
		rest = rest[:again[0]]
	}
	if m := endKey.FindStringIndex(rest); m != nil && body.MatchString(rest[:m[0]]) {
		return from + m[1]
	}
	end, at := 0, 0
	for _, line := range strings.SplitAfter(rest, "\n") {
		text := strings.TrimRight(line, "\r\n")
		if keyLine.MatchString(text) || at == 0 && body.MatchString(text) {
			end = at + len(text)
		} else if !keyHead.MatchString(text) {
			break
		}
		at += len(line)
	}
	return from + end
}

// run is lines of a key's length, one after the other.
type run struct {
	first, end, lines int
	marked, public    bool
}

// keyPages finds the lines of a private key without its first: two or more
// as long as a key's (64, or OpenSSH's 70), of all kinds of characters, or
// any that end with a key's last line. A certificate's are public.
func keyPages(s string) []Found {
	var out []Found
	var r run
	at, public := 0, false
	for _, line := range strings.SplitAfter(s, "\n") {
		text := strings.TrimRight(line, "\r\n")
		m := keyLine.FindStringSubmatchIndex(text)
		switch {
		case m != nil && (r.lines > 0 || drawnLine(text[m[2]:m[3]])):
			if r.lines == 0 {
				r = run{first: at + m[2], public: public}
			}
			r.lines++
			r.end = at + m[3]
		default:
			r.marked = endKey.MatchString(text)
			r.public = r.public || strings.Contains(text, "-----END ") && !r.marked
			public = publicOpens(text, public)
			out = r.closed(out)
			r = run{}
		}
		at += len(line)
	}
	return r.closed(out)
}

// publicOpens: after line, the text is within what is made to be shown, a
// certificate or a public key.
func publicOpens(line string, now bool) bool {
	switch {
	case strings.Contains(line, "-----BEGIN "):
		return !beginKey.MatchString(line)
	case strings.Contains(line, "-----END "):
		return false
	}
	return now
}

func (r run) closed(out []Found) []Found {
	if r.lines == 0 || r.public || !r.marked && r.lines < 2 {
		return out
	}
	return append(out, Found{Start: r.first, End: r.end, Kind: "private-key"})
}

func drawnLine(v string) bool {
	c := charsOf(v)
	return (len(v) == 64 || len(v) == 70) && c.lower > 5 && c.upper > 5 && c.digit > 0
}
