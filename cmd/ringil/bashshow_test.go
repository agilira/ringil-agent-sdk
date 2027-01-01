// bashshow_test.go: what a command made, shown and worked out
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/testbook"
)

func TestBashShowingCalculatesWhenMayShowFalse(t *testing.T) {
	c, work := showingCli(t)
	bookPath := filepath.Join(work, "conti.xlsx")
	if c.mayShow(context.Background()) {
		t.Fatal("expected mayShow to be false on empty context")
	}
	fake := agent.NewTool("bash", "test", func(context.Context, struct {
		Command string `json:"command"`
	}) (string, error) {
		testbook.Write(t, bookPath, "SUM(A1:A2)", 10)
		return "done", nil
	})
	wrapped := bashShowing{Tool: fake, c: c, dir: work, big: new(atomic.Bool)}
	in, _ := json.Marshal(map[string]string{"command": "python3 make.py conti.xlsx"})
	out, err := wrapped.Call(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Content, "conti.xlsx were calculated") {
		t.Fatalf("expected recalculation message, got %q", out.Content)
	}
	if got := testbook.Total(t, bookPath); got != "42" {
		t.Fatalf("total = %q, want 42", got)
	}
}
