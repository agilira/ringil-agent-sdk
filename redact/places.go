// places.go: secrets known by where they are: an address, a command, a
// table, a private key's lines
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package redact

import (
	"encoding/base64"
	"regexp"
	"strings"
)

// place is a pattern whose first group is the secret; hint is in every
// text that has one. ok, when set, says whether it is.
type place struct {
	kind, hint string
	re         *regexp.Regexp
	ok         func(string) bool
}

func pl(kind, hint, re string, ok func(string) bool) place {
	return place{kind, hint, regexp.MustCompile(re), ok}
}

var places = []place{
	pl("authorization", "earer", `(?i:bearer)[ \t]+["']?([A-Za-z0-9_.~+/-]{12,}={0,2})`, func(v string) bool {
		return (random(v) || mixedCase(v)) && !wordy(v) && !program(v) && (len(v) >= 20 || strong(v))
	}),
	pl("authorization", "asic", `(?i:basic)[ \t]+["']?([A-Za-z0-9+/_-]{8,}={0,2})`, pair64),
	pl("telegram", ":A", `(?:^|[^0-9])([0-9]{8,10}:A[A-Za-z0-9_-]{34})`, nil),
	pl("mailchimp", "-us", `\b([0-9a-f]{32}-us[0-9]{1,2})\b`, nil),
	pl("password", "curl", `\bcurl\b[^\n|]{0,300}?[ \t](?:-u|--user)[ =]?["']?[^\s:"'$]{1,100}:([^\s"']{4,200})`, notCode),
	pl("password", "mysql", `\bmysql[a-z]*\b[^\n|]{0,300}?[ \t]-p["']?([^\s"']{4,200})`, notCode),
	pl("password", "sshpass", `\bsshpass[ \t]+-p[ \t]*["']?([^\s"']{4,200})`, notCode),
	pl("password", "redis-cli", `\bredis-cli\b[^\n|]{0,300}?[ \t]-a[ \t]+["']?([^\s"']{4,200})`, notCode),
	pl("password", "openssl", `\bopenssl\b[^\n|]{0,300}?[ \t]-k[ \t]+["']?([^\s"']{4,200})`, notCode),
	pl("password", "pass:", `[ \t]-pass(?:in|out)?[ \t]+["']?pass:([^\s"']{4,200})`, notCode),
	pl("password", "@", `:([^\s"'@/]{4,200})@(?:tcp|unix)\(`, notCode),
	pl("password", "@", `[\w.+-]{1,64}@[\w-]{1,64}(?:\.[\w-]{1,32}){1,4}:([^\s"']{8,200})`, strong),
	pl("password", ":", `(?m)^(?:[ \t]*[0-9]{1,7}\t)?[\w.*-]{1,200}:(?:[0-9]{2,5}|\*):[^\s:]{1,64}:[^\s:]{1,64}:(\S{4,200})$`, strong),
	pl("password", "dentified", `(?i)\bidentified[ \t]+by[ \t]+["']([^"'\n]{4,200})["']`, notCode),
	pl("password", "DENTIFIED", `(?i)\bidentified[ \t]+by[ \t]+["']([^"'\n]{4,200})["']`, notCode),
	pl("password", "$", `(\$(?:apr1|2[abxy]|[156y])\$[A-Za-z0-9./$=,]{20,200})`, nil),
	pl("password", "redenzial", `(?i:credenziali)[: \t]+(?:[^\s]{1,40}[ \t]+){0,4}?(\S{8,200})`, strongAlone),
	pl("password", "redential", `(?i:credentials)[: \t]+(?:[^\s]{1,40}[ \t]+){0,4}?(\S{8,200})`, strongAlone),
	pl("password", "ccess", `(?i:codice (?:di |d')accesso|access code)["']?[ \t]*(?:[:=]|\x{e8}|is)[ \t]*["']?([^\s"']{6,200})`, strong),
	pl("password", "ordine", `(?i:parola d)['\x{2019}]ordine[ \t]*(?::|\x{e8}|=)[ \t]*["']?([^\s"']{6,200})`, strong),
	pl("password", "PIN", `(?:^|[^A-Za-z_])PIN[ \t]*(?::|=|\x{e8}|is)?[ \t]*([0-9]{4,10})\b`, func(string) bool { return true }),
	pl("password", "assword", `(?i:app(?:lication)?[ -]password|password[ \t]+(?:per|dell|di|for)[^\n:]{0,20}app)[^\n:=]{0,40}[:=][ \t]*((?:[a-z]{4} ){3}[a-z]{4})\b`, nil),
	pl("password", "assword", `(?i:app(?:lication)?[ -]password|password[ \t]+(?:per|dell|di|for)[^\n:]{0,20}app)[^\n:=]{0,40}[:=][ \t]*((?:[A-Za-z0-9]{4} ){5}[A-Za-z0-9]{4})\b`, random),
	pl("password", `"value"`, `"value"\s*:\s*"([^"\n]{5,300})"\s*,\s*"(?:name|key)"\s*:\s*"[^"\n]{0,60}(?i:password|passwd|secret|token|api_?key)[^"\n]{0,60}"`, func(v string) bool { return strong(v) || drawnLong(v) }),
	pl("fal", ":", `\b([0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}:[0-9a-f]{32})\b`, nil),
	pl("jwk", `"kty"`, `"(?:d|k|p|q|dp|dq|qi)"\s*:\s*"([A-Za-z0-9_-]{16,})"`, nil),
	pl("seed-phrase", "phrase", `(?i:(?:seed|recovery|mnemonic)[ \t]+phrase)["']?[ \t]*[:=][ \t]*["']?((?:[a-z]{3,8}[ ,]+){11,23}[a-z]{3,8})`, nil),
	pl("seed-phrase", "nemonic", `(?i:mnemonic)["']?[ \t]*[:=][ \t]*["']?((?:[a-z]{3,8}[ ,]+){11,23}[a-z]{3,8})`, nil),
	pl("private-key", "Private-Lines:", `Private-Lines:[ \t]*[0-9]+\s+((?:[A-Za-z0-9+/=]{16,}\s*)+)`, nil),
	pl("azure", "sig=", `[?&]sig=([A-Za-z0-9%+/]{30,120}(?:%3D|=){0,2})&?`, func(v string) bool { return strings.ContainsAny(v, "%/+=") }),
}

// strongAlone is strong without the sentence's signs.
func strongAlone(v string) bool { return strong(strings.TrimRight(v, ".,;:")) }

func notCode(v string) bool { return !code.MatchString(v) && !example(v) }

// pair64: v is user:password in base64.
func pair64(v string) bool {
	b, err := base64.RawStdEncoding.DecodeString(stdAlphabet.Replace(strings.TrimRight(v, "=")))
	return err == nil && strings.Contains(string(b), ":") && printable(b)
}

func byPlace(s string) []Found {
	var out []Found
	for _, p := range places {
		if !strings.Contains(s, p.hint) {
			continue
		}
		for _, m := range p.re.FindAllStringSubmatchIndex(s, -1) {
			if v := s[m[2]:m[3]]; !example(v) && (p.ok == nil || p.ok(v)) {
				out = append(out, Found{Start: m[2], End: m[3], Kind: p.kind})
			}
		}
	}
	return append(append(append(out, inAddresses(s)...), inTables(s)...), privateKeys(s)...)
}

var (
	userinfo = regexp.MustCompile(`^([^\s"'<>\x60/@:]{0,200})(?::([^\s"'<>\x60]{0,300}))?@[A-Za-z0-9\[]`)
	aPort    = regexp.MustCompile(`^[0-9]{1,5}(?:/|$)`)
	inside   = regexp.MustCompile(`^[^\s"'<>\x60]{0,600}`)
)

// inAddresses finds what stands before the @ of an address: a password,
// or a token as the user.
func inAddresses(s string) []Found {
	var out []Found
	for at := 0; ; {
		i := strings.Index(s[at:], "://")
		if i < 0 {
			return out
		}
		at += i + 3
		if near := s[at:min(len(s), at+600)]; !strings.Contains(near, "@") {
			at = max(at, at+len(near)-3)
			continue
		}
		if m := userinfo.FindStringSubmatchIndex(inside.FindString(s[at:])); m != nil {
			out = append(out, credentials(s, at, m)...)
		}
	}
}

// credentials are the user and the password m has at.
func credentials(s string, at int, m []int) []Found {
	var out []Found
	if pw := (Found{at + max(m[4], 0), at + max(m[5], 0), "password"}); m[4] >= 0 && inAddress(s[pw.Start:pw.End]) {
		out = append(out, pw)
	}
	if user := s[at+m[2] : at+m[3]]; len(user) >= 20 && random(user) && !wordy(user) {
		out = append(out, Found{Start: at + m[2], End: at + m[3], Kind: "authorization"})
	}
	return out
}

func inAddress(pw string) bool { return len(pw) >= 3 && !aPort.MatchString(pw) && notCode(pw) }

// inTables finds, under a head that names a secret, the cells of its
// column: CSV, a table of Markdown.
func inTables(s string) []Found {
	var out []Found
	lines := strings.SplitAfter(s, "\n")
	at := 0
	var heads []label
	var sep string
	for _, line := range lines {
		if cells := cellsOf(line, sep); heads != nil && len(cells) > 0 {
			out = append(out, secretCells(s, at, cells, heads)...)
		} else if strings.TrimSpace(line) != "" {
			heads, sep = headsOf(line)
		}
		at += len(line)
	}
	return out
}

// cell is [start, end) of its line, without spaces and quotes.
type cell struct{ start, end int }

func cellsOf(line, sep string) []cell {
	if sep == "" || !strings.Contains(line, sep) {
		return nil
	}
	var out []cell
	at := 0
	for _, c := range splitCells(strings.TrimRight(line, "\r\n"), sep) {
		left := len(c) - len(strings.TrimLeft(c, " \t\"'\x60"))
		text := strings.Trim(c, " \t\"'\x60")
		out = append(out, cell{at + left, at + left + len(text)})
		at += len(c) + len(sep)
	}
	return out
}

// splitCells is line at each sep that is not within quotes.
func splitCells(line, sep string) []string {
	all := strings.Split(line, sep)
	if !strings.Contains(line, `"`) {
		return all
	}
	out := all[:0]
	open := false
	for _, c := range all {
		if open {
			out[len(out)-1] += sep + c
		} else {
			out = append(out, c)
		}
		open = open != (strings.Count(c, `"`)%2 == 1)
	}
	return out
}

// maxHeads bounds a line of heads: longer is no table's.
const maxHeads = 2000

func headsOf(line string) ([]label, string) {
	if len(line) > maxHeads {
		return nil, ""
	}
	for _, sep := range []string{"|", ",", ";", "\t"} {
		cells := cellsOf(line, sep)
		if len(cells) < 2 {
			continue
		}
		heads := make([]label, len(cells))
		named := false
		for i, c := range cells {
			heads[i] = headOf(strings.TrimSpace(line[c.start:c.end]))
			named = named || heads[i].kind != noLabel
		}
		if named {
			return heads, sep
		}
		break
	}
	return nil, ""
}

// headOf: a cell is a head when it is a name, of at most three words.
func headOf(text string) label {
	if len(text) > 40 || len(strings.Fields(text)) > 4 || strings.ContainsAny(text, "=:(") {
		return label{}
	}
	for _, l := range labels(text) {
		return l
	}
	return label{}
}

func secretCells(s string, at int, cells []cell, heads []label) []Found {
	var out []Found
	for i, c := range cells[:min(len(cells), len(heads))] {
		if heads[i].kind == noLabel || c.end <= c.start || len(cells) != len(heads) && !strong(s[at+c.start:at+c.end]) {
			continue
		}
		v := value{start: at + c.start, end: at + c.end, how: assigned, quoted: true}
		if x, ok := heads[i].accepts(s, v); ok {
			out = append(out, x)
		}
	}
	return out
}
