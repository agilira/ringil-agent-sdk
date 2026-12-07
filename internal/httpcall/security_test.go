// security_test.go: upstream bodies never come back, events are bounded
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package httpcall

import (
	"bytes"
	stderrors "errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

// An error body may echo the prompt or a credential: no status's error
// carries it: not its message, not its user message.
func TestSecurityStatusErrorsCarryNoBody(t *testing.T) {
	const marker = "PROMPT-ECHO-sk-live-123"
	for _, status := range []int{400, 401, 403, 404, 413, 429, 500, 503} {
		resp := &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":"` + marker + ` context length"}`))}
		err := StatusError(resp)
		if err == nil || strings.Contains(err.Error(), marker) {
			t.Fatalf("status %d: %v", status, err)
		}
		var e *errors.Error
		if stderrors.As(err, &e) {
			for k, v := range e.Context {
				if strings.Contains(k+":"+toString(v), marker) {
					t.Fatalf("status %d: the body is in the context", status)
				}
			}
		}
	}
}

// Of a refusal only the message is kept, apart from the error's message
// and user message (they reach models and logs): one line, bounded,
// without what looks like a key; the rest of the body never.
func TestSecuritySaidIsTheMessageOnly(t *testing.T) {
	body := `{"error":{"message":"Function tools with reasoning_effort are not supported in /v1/chat/completions.\n\u001b[31mkey sk-proj-abcdef0123456789abcdef aws wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY hex 0123456789abcdef0123456789abcdef","param":"PROMPT ECHO","type":"invalid_request_error"}}`
	err := StatusError(&http.Response{StatusCode: 400, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))})
	var e *errors.Error
	if !stderrors.As(err, &e) || strings.Contains(e.Error()+e.UserMessage(), "Function") {
		t.Fatalf("%v", err)
	}
	said := agent.ProviderSaid(err)
	if !strings.HasPrefix(said, "Function tools with reasoning_effort are not supported in /v1/chat/completions.") {
		t.Fatalf("%q", said)
	}
	for _, leak := range []string{"PROMPT", "0123456789", "wJalr", "EXAMPLEKEY", "\n", "\x1b"} {
		if strings.Contains(said, leak) {
			t.Fatalf("%q in %q", leak, said)
		}
	}
}

// Said is bounded, and empty for a body without a message.
func TestSaidShapes(t *testing.T) {
	long := `{"message":"` + strings.Repeat("word ", 200) + `"}`
	if s := Said([]byte(long)); len([]rune(s)) > maxSaid+1 {
		t.Fatalf("%d runes", len([]rune(s)))
	}
	for _, b := range []string{"", "not json", `{"error":{"param":"x"}}`, `[]`} {
		if s := Said([]byte(b)); s != "" {
			t.Fatalf("%q: %q", b, s)
		}
	}
	if s := Said([]byte(`[{"error":{"message":"listed"}}]`)); s != "listed" {
		t.Fatalf("%q", s)
	}
}

func FuzzSaid(f *testing.F) {
	f.Add(`{"error":{"message":"bad"}}`)
	f.Add(`{"error":"x\u0000y"}`)
	f.Fuzz(func(t *testing.T, body string) {
		s := Said([]byte(body))
		if len([]rune(s)) > maxSaid+1 || strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == 0x7f }) {
			t.Fatalf("%q", s)
		}
	})
}

func toString(v any) string {
	s, _ := v.(string)
	return s
}

// An error body larger than the bound is not read whole.
func TestSecurityErrorBodyIsBounded(t *testing.T) {
	read := &countingReader{r: strings.NewReader(strings.Repeat("x", 10*maxErrorBody))}
	_ = StatusError(&http.Response{StatusCode: 500, Header: http.Header{}, Body: io.NopCloser(read)})
	if read.n > maxErrorBody {
		t.Fatalf("read %d bytes of an error body", read.n)
	}
}

type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += n
	return n, err
}

// A hostile stream cannot grow an event without bound, in one line or in
// many.
func TestSecurityEventsAreBounded(t *testing.T) {
	const bound = 1 << 10
	for name, stream := range map[string]string{
		"one line":   "data: " + strings.Repeat("x", 4*bound) + "\n\n",
		"many lines": strings.Repeat("data: "+strings.Repeat("x", 100)+"\n", 64) + "\n",
	} {
		err := Events(strings.NewReader(stream), bound, func([]byte) (bool, error) { return false, nil })
		if !errors.HasCode(err, agent.ErrProviderResponse) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func FuzzEvents(f *testing.F) {
	f.Add("data: {\"a\":1}\n\ndata: [DONE]\n\n")
	f.Add(": comment\r\nevent: x\r\ndata: a\r\ndata: b\r\n\r\n")
	f.Add("data:")
	f.Fuzz(func(t *testing.T, stream string) {
		total := 0
		_ = Events(strings.NewReader(stream), 4<<10, func(data []byte) (bool, error) {
			if len(data) > 4<<10 {
				t.Fatalf("event of %d bytes", len(data))
			}
			total += len(data)
			return false, nil
		})
		if total > len(stream) {
			t.Fatalf("more data than the stream held")
		}
	})
}

// A 400's words are read from its own fields only, whatever the body:
// never a panic, and nothing of the body outside them (03/12).
func FuzzErrorWords(f *testing.F) {
	for _, s := range []string{`{"error":"x"}`, `{"error":{"message":"m","details":[{"reason":"r"}]}}`, `{"error":null}`, `[]`, `{"error":{"code":{"a":1}}}`, `{"detail":"invalid api key"}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		w := errorWords(b)
		if bytes.Contains(b, []byte(`"detail"`)) && !bytes.Contains(b, []byte(`"error"`)) && !bytes.Contains(b, []byte(`"message"`)) && strings.TrimSpace(w) != "" {
			t.Fatalf("%q from %s", w, b)
		}
	})
}

// Every refusal keeps the provider's words for the log, the known ones
// too (a key refused, no credit, a server down), never in its message.
func TestEveryRefusalKeepsTheProvidersWords(t *testing.T) {
	for _, code := range []int{http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusTooManyRequests, http.StatusNotFound, http.StatusBadGateway, http.StatusBadRequest} {
		resp := &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"why it was refused"}}`))}
		err := StatusError(resp)
		if agent.ProviderSaid(err) != "why it was refused" || strings.Contains(err.Error(), "why it was") {
			t.Errorf("%d: %v %q", code, err, agent.ProviderSaid(err))
		}
	}
}

// A lowercase key echoed in a 401 is cut; a model's name stays.
func TestSaidCutsALowercaseKey(t *testing.T) {
	s := Said([]byte(`{"error":{"message":"key a1b2c3d4e5f6a7b8c9d0e1 invalid for gpt-4o-mini-2024-07-18"}}`))
	if strings.Contains(s, "a1b2c3d4e5f6") || !strings.Contains(s, "gpt-4o-mini-2024-07-18") {
		t.Fatalf("%q", s)
	}
}
