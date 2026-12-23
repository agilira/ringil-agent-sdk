// disguised.go: secrets broken over lines, or in another alphabet
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package redact

import (
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// exact are the forms of keys of a length known: only they are looked for
// across lines, where a key without an end would take the words after it.
var exact = []form{
	fm("anthropic", "sk-ant-", `sk-ant-[a-z]{2,8}[0-9]{2}-[A-Za-z0-9_-]{93}AA`),
	fm("openrouter", "sk-or-", `sk-or-v1-[0-9a-f]{64}`),
	fm("openai", "sk-", `sk-(?:[a-z]+-)?(?:[A-Za-z0-9_-]{74}T3BlbkFJ[A-Za-z0-9_-]{74}|[A-Za-z0-9_-]{58}T3BlbkFJ[A-Za-z0-9_-]{58}|[A-Za-z0-9]{20}T3BlbkFJ[A-Za-z0-9]{20})`),
	fm("google", "AIza", `AIza[0-9A-Za-z_-]{35}`),
	fm("github", "ghp_ gho_ ghu_ ghs_ ghr_", `gh[pousr]_[A-Za-z0-9]{36}`),
	fm("github", "github_pat_", `github_pat_[A-Za-z0-9]{22}_[A-Za-z0-9]{59}`),
	fm("gitlab", "glpat-", `glpat-[A-Za-z0-9_-]{20}`).random(),
	fm("aws", "AKIA ASIA", `A[KS]IA[A-Z0-9]{16}`).random(),
	fm("huggingface", "hf_", `hf_[A-Za-z]{34}`),
	fm("groq", "gsk_", `gsk_[A-Za-z0-9]{52}`),
	fm("npm", "npm_", `npm_[A-Za-z0-9]{36}`),
	fm("digitalocean", "dop_v1_ doo_v1_ dor_v1_", `do[opr]_v1_[a-f0-9]{64}`),
	fm("replicate", "r8_", `r8_[A-Za-z0-9]{37}`),
}

func byExactForm(s string) []Found {
	var out []Found
	for _, f := range exact {
		for _, b := range f.begins {
			out = append(out, f.from(s, b)...)
		}
	}
	return out
}

var (
	base64Run   = regexp.MustCompile(`[A-Za-z0-9+/_-]{20,}={0,2}`)
	hexRun      = regexp.MustCompile(`(?:[0-9a-fA-F]{2}){12,}|(?:[0-9a-fA-F]{2}[ :]){11,}[0-9a-fA-F]{2}`)
	percentRun  = regexp.MustCompile(`[A-Za-z0-9_.~-]*(?:%[0-9A-Fa-f]{2}[A-Za-z0-9_.~-]*)+`)
	stdAlphabet = strings.NewReplacer("-", "+", "_", "/")
	hexSigns    = strings.NewReplacer(" ", "", ":", "")
)

// maxEncoded bounds a run decoded: a picture in base64 is no secret, and
// long.
const maxEncoded = 16 << 10

// encoded finds the keys that are in s in base64, in hex or
// percent-encoded.
func encoded(s string) []Found {
	out := slices.Concat(runs(s, base64Run, inBase64), runs(s, hexRun, inHex))
	if strings.Contains(s, "%") {
		out = append(out, runs(s, percentRun, inPercent)...)
	}
	return out
}

func runs(s string, re *regexp.Regexp, in func(string) []Found) []Found {
	var out []Found
	for _, m := range re.FindAllStringIndex(s, -1) {
		if m[1]-m[0] > maxEncoded {
			continue
		}
		for _, x := range in(s[m[0]:m[1]]) {
			out = append(out, Found{Start: m[0] + x.Start, End: m[0] + x.End, Kind: x.Kind})
		}
	}
	return out
}

// hasASCII reports whether b contains at least need contiguous printable
// ASCII bytes.
func hasASCII(b []byte, need int) bool {
	run := 0
	for _, c := range b {
		if c >= 0x20 && c <= 0x7e || c == '\n' || c == '\r' || c == '\t' {
			run++
			if run >= need {
				return true
			}
		} else {
			run = 0
		}
	}
	return false
}

// decodedSecrets are the keys of a text decoded, known by their form.
func decodedSecrets(s string) []Found { return append(byForm(s), privateKeys(s)...) }

// inBase64 looks from each of four characters: what is before the encoded
// text (a path, a word) may have joined it.
func inBase64(v string) []Found {
	plain := stdAlphabet.Replace(strings.TrimRight(v, "="))
	var out []Found
	for off := range min(4, len(plain)) {
		part := plain[off:]
		if len(part)%4 == 1 {
			part = part[:len(part)-1]
		}
		b, err := base64.RawStdEncoding.DecodeString(part)
		if err != nil || !hasASCII(b, 16) {
			continue
		}
		for _, x := range decodedSecrets(string(b)) {
			out = append(out, Found{Start: off + x.Start/3*4, End: min(len(v), off+(x.End+2)/3*4), Kind: x.Kind})
		}
	}
	return out
}

func inHex(v string) []Found {
	step := 2
	if v[2] == ' ' || v[2] == ':' {
		step = 3
	}
	var out []Found
	for off := range step - 1 {
		digits := hexSigns.Replace(v[off:])
		b, err := hex.DecodeString(digits[:len(digits)/2*2])
		if err != nil || !hasASCII(b, 16) {
			continue
		}
		for _, x := range decodedSecrets(string(b)) {
			out = append(out, Found{Start: off + x.Start*step, End: min(len(v), off+x.End*step), Kind: x.Kind})
		}
	}
	return out
}

func inPercent(v string) []Found {
	plain, err := url.PathUnescape(v)
	if err != nil {
		return nil
	}
	if in := decodedSecrets(plain); len(in) > 0 {
		return []Found{{End: len(v), Kind: in[0].Kind}}
	}
	return nil
}

// printable: b is a text, not a picture's bytes.
func printable(b []byte) bool {
	return utf8.Valid(b) && !strings.ContainsFunc(string(b), unseen)
}
