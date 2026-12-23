// names.go: secrets known by the name beside them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package redact

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// label is a name that says a secret follows.
type label struct {
	start, end int
	kind       labelKind
	// distant asks more of the value: the name is of something about a
	// secret (token_id), or of any key (cache_key).
	distant bool
	name    string
	bare    bool // "key" or "pass" alone, a word of every day
}

type labelKind int

const (
	noLabel labelKind = iota
	passLabel
	keyLabel
)

var (
	passWords = []string{"password", "passwd", "passphrase", "passcode", "passwort", "kennwort", "contrase", "senha", "wachtwoord", "pwd", "requirepass"}
	keyWords  = []string{"secret", "token", "credential", "credenzial", "apikey", "authoriz", "sessionid", "sessid"}
	// whole words only: pass, not passed
	passParts = []string{"pass", "psk", "psw", "pw", "clave", "passe"}
	keyParts  = []string{"key", "keys", "chiave", "clef", "clé", "auth", "salt"}
)

// neverSecret are names of public things, and of those a call must hand on
// as they are (a page's token).
var neverSecret = []string{"page", "cursor", "continuation", "public", "pub", "publishable", "site", "sitekey", "primary", "foreign", "partition", "sort",
	"idempotency", "integrity", "anon", "kind", "progress", "cancellation", "measurement", "syntax"}

// handedOn are the names of what one call gives for the next (nextSyncToken,
// file_key), unless they are also a secret's (ofSecrets).
var (
	handedOn = []string{"next", "sync", "upload", "resume", "confirm", "confirmation", "thread", "file", "component", "asset", "image", "object", "task", "job",
		"share", "change", "start", "starting", "pagination", "scroll", "record", "evaluated", "cart", "checkout", "container", "after", "storefront"}
	ofSecrets = []string{"api", "auth", "private", "bearer", "refresh"}
)

// aboutSecret end the names of what is about a secret.
var aboutSecret = []string{"name", "id", "type", "count", "limit", "url", "uri", "endpoint", "expires", "expiry", "expiration", "budget", "usage", "path", "file", "dir",
	"field", "input", "length", "len", "policy", "hint", "label", "placeholder", "ref", "version", "arn", "size", "pattern", "strength", "manager", "reset", "required",
	"error", "message", "title", "text", "at", "min", "max", "rate", "tokens", "keys", "hash", "cache", "class", "style"}

// isWord is a character of a name.
func isWord(r rune) bool {
	return r == '_' || r == '-' || r == '.' || r == '$' || unicode.IsLetter(r) || r >= '0' && r <= '9'
}

// labels are the names of secrets in s.
func labels(s string) []label {
	var out []label
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if !isWord(r) {
			i += n
			continue
		}
		start := i
		for i < len(s) && isWord(r) {
			i += n
			r, n = utf8.DecodeRuneInString(s[i:])
		}
		if l := labelOf(s, start, i); l.kind != noLabel {
			out = append(out, l)
		}
	}
	return out
}

// secretWords are the words a secret's name has, in it or as one of its
// parts: looked for first, the rest costs more.
var secretWords = slices.Concat(passWords, keyWords, passParts, keyParts)

func labelOf(s string, start, end int) label {
	name := strings.TrimRight(s[start:end], ".-$")
	l := label{start: start, end: start + len(name), name: name}
	if len(name) < 3 || len(name) > 80 {
		return l
	}
	low := strings.ToLower(name)
	if !hasAny(low, secretWords) {
		return l
	}
	parts := partsOf(name)
	if public(low, parts) {
		return l
	}
	l.kind = kindOf(low, parts)
	l.bare = len(parts) == 1 && anyOf(parts, slices.Concat(keyParts, passParts))
	l.distant = slices.Contains(aboutSecret, parts[len(parts)-1]) || l.kind == keyLabel && !hasAny(low, keyWords) && !anyOf(parts, ofSecretKeys)
	return l
}

// public: the name is of a public thing, or of a page's token.
func public(low string, parts []string) bool {
	if strings.Contains(low, "secret") || hasAny(low, passWords) {
		return false
	}
	return anyOf(parts, neverSecret) || anyOf(parts, handedOn) && !anyOf(parts, ofSecrets)
}

func anyOf(parts, list []string) bool {
	return slices.ContainsFunc(parts, func(p string) bool { return slices.Contains(list, p) })
}

// ofSecretKeys are what a key's name says it is of, when it is a secret
// one: api_key, SIGNING_KEY.
var ofSecretKeys = []string{"api", "access", "private", "account", "auth", "client", "encryption", "signing", "master", "service", "license", "storage", "shared",
	"preshared", "authorization", "session", "app", "salt"}

func kindOf(low string, parts []string) labelKind {
	switch {
	case hasAny(low, passWords) || anyOf(parts, passParts):
		return passLabel
	case strings.Contains(low, "tokeniz"):
		return noLabel
	case hasAny(low, keyWords) || anyOf(parts, keyParts):
		return keyLabel
	}
	return noLabel
}

func hasAny(s string, list []string) bool {
	return slices.ContainsFunc(list, func(w string) bool { return strings.Contains(s, w) })
}

// partsOf is a name's words, small: SecretAccessKey, DB_PASSWORD.
func partsOf(name string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			out = append(out, strings.ToLower(b.String()))
			b.Reset()
		}
	}
	runes := []rune(name)
	for i, r := range runes {
		if !unicode.IsLetter(r) || unicode.IsUpper(r) && i > 0 && besideLower(runes, i) {
			flush()
		}
		if unicode.IsLetter(r) {
			b.WriteRune(r)
		}
	}
	flush()
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func besideLower(runes []rune, i int) bool {
	return unicode.IsLower(runes[i-1]) || i+1 < len(runes) && unicode.IsLower(runes[i+1])
}

// how a value is said to be the name's.
type how int

const (
	assigned how = iota // = or : or a settings file's own way
	listed              // beside it: an argument, a cell
	told                // in a sentence, by its verb or its colon
	near                // only after it
)

// link joins a name and its value: re ends where the value begins.
type link struct {
	how how
	re  *regexp.Regexp
}

const (
	openers = "[\"'\x60\u201c\u00ab(]?"
	closers = "^[\"'\x60*\\])]{0,3}"
	scheme  = `(?:(?i:basic|bearer|token|digest)[ \t]+|base64:)?`
)

var links = []link{
	{assigned, regexp.MustCompile(closers + `[ \t]*(?::=|=>|->|\x{2192}|\x{1F449}|={1,3}|:|\||>)[ \t*]*(?:[>|]-?[ \t]*)?(?:\r?\n[ \t]*(?:[0-9]{1,7}\t[ \t]*)?)?(?:- |\[[ \t]*)?` + openers + scheme + openers)},
	{assigned, regexp.MustCompile(`^["']?[ \t]*[:=][ \t]*["']?\$\{[A-Za-z_]\w*:?[-=]`)},
	{assigned, regexp.MustCompile(`^"\s*:\s*\{\s*"(?:value|default)"\s*:\s*"`)},
	{assigned, regexp.MustCompile(`^["']?[,;]?[ \t]*(?:\r?\n[ \t]*(?:[0-9]{1,7}\t[ \t]*)?)?["']?(?:value|default)["']?[ \t]*[:=][ \t]*["']?`)},
	{assigned, regexp.MustCompile(`^"\s*\{(?:[^{}"]|"[^"\n]*"){0,200}?\bdefault\s*=\s*"`)},
	{assigned, regexp.MustCompile(`^</key>\s*<string>`)},
	{assigned, regexp.MustCompile(`^[ \t]*\[[^\]\n]{0,20}\]:[ \t]*`)},
	{assigned, regexp.MustCompile(`^"(?:\s*,\s*"\w{1,40}"\s*:\s*(?:true|false|null|[0-9.]{1,20}|"[^"\n]{0,80}")){1,3}\s*,\s*"value"\s*:\s*"`)},
	{assigned, regexp.MustCompile("^[ \t]*=[ \t]*(?:\"\"\"|''')\r?\n?")},
	{listed, regexp.MustCompile(`^["'][ \t]*,[ \t]*["']`)},
	{listed, regexp.MustCompile(`^\([ \t]*["']`)},
	{listed, regexp.MustCompile(`^[ \t]+["']`)},
	{told, regexp.MustCompile(`^(?:[ \t]+[\p{L}'\x{2019}]{1,15}){0,6}[ \t]*(?::|=|[ \t](?:\x{e8}|\x{e9}|is|es|est|ist|era|was)(?:[ \t]|:))[ \t]*:?[ \t]*["'\x60\x{201c}\x{ab}(]?`)},
	// what a page puts between: tags, a title's empty line
	{told, regexp.MustCompile(`^[*_:\]) \t]{0,4}(?:\s{0,20}<[^<>\n]{1,200}>){1,4}[*_: \t]{0,4}(?:\s{0,20}<[^<>\n]{1,200}>){0,3}\s{0,20}`)},
	{near, regexp.MustCompile(`^[*_:]{0,3}[ \t]*\r?\n(?:[ \t]*(?:[0-9]{1,7}\t[ \t]*)?\r?\n)?[ \t]*(?:[0-9]{1,7}\t[ \t]*)?(?:[-*][ \t]+)?["'\x60*]{0,3}`)},
	{near, regexp.MustCompile(`^[ \t]+(?:[-\x{2013}\x{2014}][ \t]+)?`)},
}

// maxLink bounds how far from its name a value is looked for.
const maxLink = 400

// maxTries bounds the names looked at in a run without spaces or signs
// (key=key=key=…): each is before the same value.
const maxTries = 24

// byName finds the values named as secrets.
func byName(s string) []Found {
	var out []Found
	end, stop, tries := 0, 0, 0
	for _, l := range labels(s) {
		if l.start < end {
			continue // within a value already found
		}
		if l.start >= stop {
			stop, tries = l.end+len(bare(s[l.end:min(len(s), l.end+maxValue)], false)), 0
		}
		if tries++; tries > maxTries {
			continue
		}
		if x, ok := l.value(s); ok {
			out = append(out, x)
			end = x.End
		}
	}
	return out
}

func (l label) value(s string) (Found, bool) {
	after := s[l.end:min(len(s), l.end+maxLink)]
	for _, k := range links {
		m := k.re.FindStringIndex(after)
		if m == nil || m[1] == 0 {
			continue
		}
		v := valueAt(s, l, l.end+m[1], k.how)
		if x, ok := l.accepts(s, v); ok {
			return x, true
		}
	}
	return Found{}, false
}

// maxJudged is how much of a value says what it is.
const maxJudged = 512

func (l label) accepts(s string, v value) (Found, bool) {
	x := Found{Start: v.start, End: v.end}
	text := s[v.start:min(v.end, v.start+maxJudged)]
	switch {
	case text == "" || example(text) || measure(text, v):
		return x, false
	case l.kind == passLabel && l.isPassword(text, v):
		x.Kind = "password"
		return x, true
	case l.isKey(text, v):
		x.Kind = "secret"
		return x, true
	}
	return x, false
}
