// values.go: where a named value ends, and whether it is a secret
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package redact

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// value is what follows a name.
type value struct {
	start, end int
	how        how
	quoted     bool
	// line: NAME=value from the line's start, all of it to the line's end,
	// as in a file of settings. nested: a line of YAML, further in.
	line, nested bool
	flag         bool // --name value
	setting      bool // NAME=value anywhere: a word may be one
}

var closing = map[string]string{`"`: `"`, "'": "'", "`": "`", "\u201c": "\u201d", "\u00ab": "\u00bb", "(": ")"}

// maxValue bounds a value.
const maxValue = 4096

// valueAt is the value of l that begins at start.
func valueAt(s string, l label, start int, h how) value {
	v := value{start: start, how: h, flag: strings.HasPrefix(s[l.start:], "--")}
	rest := s[start:min(len(s), start+maxValue)]
	if i := strings.IndexAny(rest, "\r\n"); i >= 0 {
		rest = rest[:i]
	}
	_, n := utf8.DecodeLastRuneInString(s[:start])
	if c, ok := closing[s[start-n:start]]; ok && start > l.end {
		if i := closeAt(rest, c); i >= 0 {
			v.end, v.quoted = start+i, true
			return v
		}
	}
	return unquoted(s, l, v, rest)
}

// unquoted is v's end when no quotes say it.
func unquoted(s string, l label, v value, rest string) value {
	joint := s[l.end:v.start]
	if joint == "=" && lineStart(s, l.start) {
		v.line = true
		rest, _, _ = strings.Cut(rest, " #")
		v.end = v.start + len(strings.TrimRight(rest, " \t"))
		return v
	}
	v.nested = strings.HasPrefix(joint, ":") && strings.TrimSpace(joint) == ":" && indented(s, l.start)
	v.setting = l.isSet(s, joint, v)
	v.end = v.start + len(bare(rest, l.start > 0 && strings.IndexByte("?&", s[l.start-1]) >= 0))
	if l.kind == passLabel && strings.HasSuffix(joint, " ") {
		v.end = max(v.end, v.start+len(withSigns(rest)))
	}
	return v
}

// isSet: v is a setting's in a command, an address of a database, a list:
// -e DB_PASSWORD=…, --password=…, ;Password=…, or a line's password = ….
func (l label) isSet(s, joint string, v value) bool {
	if strings.HasPrefix(joint, "=") {
		return v.flag || constant.MatchString(l.name) || l.start > 0 && s[l.start-1] == ';'
	}
	return strings.Trim(joint, " \t") == "=" && lineStart(s, l.start)
}

// withSigns is the password rest begins with when it holds signs that end
// other values (aB3;kd9), "" when they may be the text's own.
func withSigns(rest string) string {
	if i := strings.IndexAny(rest, " \t"); i >= 0 {
		rest = rest[:i]
	}
	rest = strings.TrimRight(rest, ".,;:")
	if len(rest) > 64 || strings.ContainsAny(rest, "=:>\"'`") || !strong(rest) {
		return ""
	}
	return rest
}

// closeAt is where c closes a string of rest, not escaped.
func closeAt(rest, c string) int {
	for at := 0; ; {
		i := strings.Index(rest[at:], c)
		if i < 0 {
			return -1
		}
		if at += i; at == 0 || rest[at-1] != '\\' {
			return at
		}
		at += len(c)
	}
}

// before is what a listing puts before a line: a number, a sign of diff, a
// file's name and line.
var before = regexp.MustCompile(`^(?:[^\s=]{1,200}:(?:[0-9]{1,7}:)?|[ \t]*[0-9]{1,7}[ \t]+|[+#-]|[ \t]*[0-9]{1,7}:)?[ \t]*(?:- )?(?:export[ \t]+|set[ \t]+|ENV[ \t]+)?$`)

func lineOf(s string, at int) string {
	from := max(0, at-256)
	return s[from+strings.LastIndexAny(s[from:at], "\r\n")+1 : at]
}

func lineStart(s string, at int) bool { return before.MatchString(lineOf(s, at)) }

var yaml = regexp.MustCompile(`^(?:[ \t]*[0-9]{1,7}\t)?(?:[ ]{2,}|\t+)(?:- )?$`)

func indented(s string, at int) bool { return yaml.MatchString(lineOf(s, at)) }

// bare is a value without quotes: to a space, or a sign that ends one.
func bare(rest string, query bool) string {
	ends := " \t\"'`,;<>{}|\u201d\u00bb"
	if query {
		ends += "&#"
	}
	if i := strings.IndexAny(rest, ends); i >= 0 {
		rest = rest[:i]
	}
	for strings.HasSuffix(rest, ")") && strings.Count(rest, ")") > strings.Count(rest, "(") {
		rest = rest[:len(rest)-1]
	}
	return strings.TrimRight(rest, ".,:*")
}

// notPasswords are the words a program, a form or a manual puts there.
var notPasswords = []string{"string", "boolean", "number", "integer", "object", "undefined", "required", "optional", "nullable", "disabled", "enabled", "unknown", "default",
	"varchar", "hidden", "missing", "invalid", "forgotten", "obbligatoria", "dimenticata", "sbagliata", "secret", "token", "encrypted", "incorrect"}

// object is a program's: self.password.
var object = regexp.MustCompile(`^(?:self|this|cls|req|request|res|args|config|os|process|settings|options|opts|env|ctx|form|user|data|props|state)\??\.`)

func isWordNotPassword(v string) bool {
	low := strings.ToLower(v)
	return !strong(v) && slices.ContainsFunc(notPasswords, func(w string) bool { return strings.HasPrefix(low, w) }) ||
		(hasAny(low, passWords) || strings.Contains(low, "pass")) && charsOf(v).digit < 2
}

var (
	span     = regexp.MustCompile(`(?i)^(?:.*(?:caratter|character|chars).*|[0-9]+[-/x][0-9]+|min\.?[0-9].*|max\.?[0-9].*|[0-9.,]+[a-z%]*|[0-9]{1,4}[/.-][0-9]{1,2}[/.-][0-9]{1,4})$`)
	oneWord  = regexp.MustCompile(`^[a-z]{7,}$|^[A-Z]?[a-z]{2,}(?:[A-Z][a-z]+)+$|^[A-Z][a-z]{9,}$`)
	lowWords = regexp.MustCompile(`^[a-z]{9,}$`)
)

// measure: text is a number, a date, a range; all digits, a setting's
// password may be.
func measure(text string, v value) bool {
	return span.MatchString(text) && (!v.line || len(text) < 6 || charsOf(text).digit < len(text))
}

// isPassword: text is one, a thing a person thinks of: not a word of the
// sentence, nor what a program puts there.
func (l label) isPassword(text string, v value) bool {
	if len(text) < 5 || len(text) > 300 || isWordNotPassword(text) {
		return false
	}
	if v.line && !l.distant {
		return !ofProgram(text) && !(l.bare && wordy(text))
	}
	return l.thoughtOf(text, v)
}

// thoughtOf: text looks like a person's password, as v is said.
func (l label) thoughtOf(text string, v value) bool {
	if l.bare && named(text) {
		return false
	}
	if program(text) || spaced(text) {
		return v.isPhrase() && passPhrase(text)
	}
	return strong(text) || !l.bare && !l.distant && l.weakPassword(text, v)
}

// passPhrase: text has spaces, and is no sentence.
func passPhrase(text string) bool {
	return spaced(text) && !program(text) && charsOf(text).digit > 0 && !wordy(text)
}

func ofProgram(text string) bool { return code.MatchString(text) || object.MatchString(text) }

func spaced(text string) bool { return strings.ContainsAny(text, " \t") }

// isPhrase: v may have spaces, its quotes say where it ends.
func (v value) isPhrase() bool { return v.quoted && v.how == assigned }

// weakPassword: text could be a word, and what is around it decides.
func (l label) weakPassword(text string, v value) bool {
	c := charsOf(text)
	if c.digit > 0 && c.letters() > 0 {
		return v.saysIt(text)
	}
	if v.quoted {
		return v.isPhrase() && c.other+c.digit/5 > 0 || l.mayQuoteWord(v) && oneWord.MatchString(text)
	}
	return (v.nested || v.setting) && lowWords.MatchString(text)
}

// mayQuoteWord: password = "word", define('DB_PASSWORD', 'word').
func (l label) mayQuoteWord(v value) bool {
	return v.how == assigned || v.how == listed && constant.MatchString(l.name)
}

// saysIt: v is said to be the name's, not only near it.
func (v value) saysIt(text string) bool {
	return v.how == assigned || v.flag || v.how == told && !strings.Contains(text, "/")
}

// isKey: text is what a machine drew, and long: longer and more mixed
// beside a name that may be of any key.
func (l label) isKey(text string, v value) bool {
	switch {
	case l.namesWord(text), notKey(text):
		return false
	case spaced(text):
		return v.quoted && v.how <= listed && signs(text)
	case l.unsure(v):
		return dense(text) || longID(text) && !l.bare
	}
	return drawnLong(text) || l.isSetting(v, text)
}

func drawnLong(text string) bool { return len(text) >= 16 && drawn(text) }

func notKey(text string) bool { return program(text) || address.MatchString(text) }

// namesWord: text only says password again.
func (l label) namesWord(text string) bool { return l.kind == passLabel && isWordNotPassword(text) }

// isSetting: a key's setting, whose text may be short.
func (l label) isSetting(v value, text string) bool {
	return l.kind == keyLabel && v.how == assigned && shortKey(text, v)
}

// unsure: neither the name nor what joins it to v says a secret.
func (l label) unsure(v value) bool { return l.distant || l.bare || v.how >= told && !v.flag }

// signs: text is a long draw of every sign there is, spaces too.
func signs(text string) bool {
	return len(text) >= 24 && charsOf(text).other >= 6 && random(text)
}

func longID(text string) bool {
	return len(text) >= 20 && (hexKey.MatchString(text) || uuid.MatchString(text))
}

// shortKey: text is short for a key, or without digits, but a setting's.
func shortKey(text string, v value) bool {
	c := charsOf(text)
	if c.digit > 1 {
		return len(text) >= 10 && c.lower > 0 && c.upper > 1 && !wordy(text)
	}
	return (v.line || v.quoted) && lettersAlone(text, c)
}

func lettersAlone(text string, c chars) bool {
	return len(text) >= 20 && c.letters() == len(text) && (c.lower == 0 || mixedCase(text))
}
