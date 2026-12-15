// compact_pin_internal_test.go: a summary after a /compact
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"context"
	"strings"
	"testing"
)

// said answers every request with its text, keeping the requests.
type said struct {
	text string
	reqs []*Request
}

func (s *said) Info() ModelInfo { return ModelInfo{Name: "said"} }
func (s *said) Generate(_ context.Context, req *Request, _ TextSink) (*Response, error) {
	s.reqs = append(s.reqs, req)
	return &Response{Message: AssistantText(s.text)}, nil
}

// Audit 15/12: a summary written after a /compact reads the person's
// summary whole, as the summary so far, and the message after it; and
// numbers what it sums up as the conversation does.
func TestSummaryAfterAPin(t *testing.T) {
	long := "INIZIO " + strings.Repeat("dettaglio ", 600) + "FINE_RIASSUNTO"
	msgs := []Message{UserText("vecchia"), AssistantText("r"), NoticeText(compactNotice, "/compact"),
		{Role: RoleAssistant, Parts: []Part{{Type: PartText, Text: long, Source: compactionSource}}},
		UserText("PRIMA_DOPO"), AssistantText("r"), UserText("poi"), AssistantText("r"), UserText("ultima")}
	writer := &said{text: "AUTO"}
	c := &compactor{provider: writer}
	v := newSized(&Request{Messages: msgs}, c)
	v.pinCompaction()
	if v.offset != 4 || !strings.Contains(v.msgs[0].ModelText(), "FINE_RIASSUNTO") {
		t.Fatalf("pinned: offset %d", v.offset)
	}
	text, _, _, err := c.summary(context.Background(), v, 4, 100_000)
	if err != nil {
		t.Fatal(err)
	}
	asked := writer.reqs[0].Messages[0].Text()
	so, since, _ := strings.Cut(asked, "Conversation since then:")
	if !strings.Contains(so, "FINE_RIASSUNTO") || !strings.Contains(since, "PRIMA_DOPO") || strings.Contains(asked, summaryTag) {
		t.Fatalf("the request: %.300q", asked)
	}
	if !strings.Contains(text, `messages="1-8"`) {
		t.Fatalf("numbered %q", text[:80])
	}
	checkPlainNote(t, c, v)
}

// checkPlainNote: left out with a plain note, the person's summary stays.
func checkPlainNote(t *testing.T, c *compactor, v *sized) {
	t.Helper()
	if note := joinPinned(v.pin.text, c.countNote(v.offset+4)); !strings.Contains(note, "FINE_RIASSUNTO") || !strings.Contains(note, "messages 1-8") {
		t.Fatalf("%.200q", note)
	}
}
