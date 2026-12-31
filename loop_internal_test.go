// loop_internal_test.go: one that waits is not one that goes round
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"encoding/json"
	"testing"
	"time"
)

func TestWaitingIsNoRound(t *testing.T) {
	for took, closed := range map[time.Duration]bool{time.Millisecond: true, time.Minute: false} {
		l := newRounds(Loop{})
		call := ToolCall{ID: "1", Name: "bash", Input: json.RawMessage(`{"command":"sleep 60; ls out"}`)}
		for turn := range 12 {
			l.lastWord(turn, 1)
			l.request(nil)
			l.ran(call, ToolSpec{Name: "bash"}, &ToolResult{CallID: "1", Content: "nothing yet"}, took)
		}
		if l.closed() != closed {
			t.Errorf("a call of %v: closed %v", took, l.closed())
		}
	}
}

func TestWrittenSuffixMatchRequiresUniqueCandidate(t *testing.T) {
	l := newRounds(Loop{})
	l.looks["/work/a/report.pdf"] = looks{far: 1}
	l.looks["/work/b/report.pdf"] = looks{far: 1}
	ambig := ToolCall{ID: "1", Name: "read_file", Input: json.RawMessage(`{"path":"report.pdf"}`)}
	if f, _ := l.written(ambig); f != "" {
		t.Fatalf("ambiguous suffix matched %q, want empty", f)
	}
	uniq := ToolCall{ID: "2", Name: "read_file", Input: json.RawMessage(`{"path":"a/report.pdf"}`)}
	if f, _ := l.written(uniq); f != "/work/a/report.pdf" {
		t.Fatalf("unique suffix matched %q, want /work/a/report.pdf", f)
	}
}
