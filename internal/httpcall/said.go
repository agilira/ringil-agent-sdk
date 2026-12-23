// said.go: the provider's own reason for refusing a request
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package httpcall

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
)

// maxSaid bounds the reason kept, in runes.
const maxSaid = 240

// longToken is a run that may be a credential or an encoded blob. Words
// and paths ("reasoning_effort", "/v1/chat/completions") stay.
var longToken = regexp.MustCompile(`[A-Za-z0-9_\-+=./]{16,}`)

// secretLike: long with a digit and both cases (most keys), or longer
// still with a digit (hex keys).
func secretLike(tok string) bool {
	digit := strings.ContainsAny(tok, "0123456789")
	mixed := strings.ContainsFunc(tok, unicode.IsUpper) && strings.ContainsFunc(tok, unicode.IsLower)
	return digit && (mixed && len(tok) >= 16 || len(tok) >= 28 || len(tok) >= 20 && unbroken(tok))
}

// unbroken is a run of letters and digits only, as a lowercase or hex
// key is; a model's name has its dashes and dots, and stays.
func unbroken(tok string) bool {
	return !strings.ContainsFunc(tok, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// Said is the message of an error body ({"error":{"message"}},
// {"error":"..."}, {"message"} or {"detail"}), short and cleaned, or "": without it
// "refused (400)" tells the user nothing (06/12: OpenAI's reason for
// refusing tools beside a reasoning effort was dropped). The rest of the
// body never goes on; long tokens, which may be a key or an echo, are
// cut, as control characters are.
func Said(body []byte) string {
	if trimmed := bytes.TrimSpace(body); len(trimmed) > 0 && trimmed[0] == '[' {
		var list []json.RawMessage
		if json.Unmarshal(trimmed, &list) == nil && len(list) > 0 {
			body = list[0]
		}
	}
	var e struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
		Detail  json.RawMessage `json:"detail"` // Replicate's
	}
	if json.Unmarshal(body, &e) != nil {
		return ""
	}
	for _, words := range []string{errorSaid(e.Error), e.Message, textOf(e.Detail)} {
		if words != "" {
			return clean(words)
		}
	}
	return ""
}

// errorSaid is the text of an error: itself, or its message.
func errorSaid(raw json.RawMessage) string {
	var inner struct {
		Message string `json:"message"`
	}
	if said := textOf(raw); said != "" || json.Unmarshal(raw, &inner) != nil {
		return said
	}
	return inner.Message
}

// textOf is raw when it is a text, else "".
func textOf(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}

// clean is s on one line, without control characters or long tokens,
// at most maxSaid runes.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, s)
	s = longToken.ReplaceAllStringFunc(s, func(tok string) string {
		if secretLike(tok) {
			return "…"
		}
		return tok
	})
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxSaid {
		s = string(r[:maxSaid]) + "…"
	}
	return s
}
