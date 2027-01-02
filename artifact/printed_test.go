// printed_test.go: the page a PDF was printed from
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// The page a PDF was printed from is kept, and followed where it is moved.
func TestPrinted(t *testing.T) {
	dir := t.TempDir()
	l, err := NewLocal(filepath.Join(dir, "store"))
	if err != nil {
		t.Fatal(err)
	}
	at := func(names ...string) string { return filepath.Join(dir, filepath.Join(names...)) }
	add := func(ctx context.Context) error {
		_, err := l.Add(ctx, Artifact{Path: at("w", "p.pdf"), Scope: "c-1", Kind: PDF, SHA256: strings.Repeat("a", 64)})
		return err
	}
	for _, x := range []struct {
		when string
		do   func(ctx context.Context) error
		page string
		kept bool
	}{
		{"added", add, "", false},
		{"printed", func(ctx context.Context) error { return l.Printed(ctx, at("w", "p.pdf"), at("w", "p.html"), true) }, at("w", "p.html"), true},
		{"added again", add, at("w", "p.html"), true},
		{"its page moved", func(ctx context.Context) error {
			_, err := l.MoveFiles(ctx, map[string]string{at("w", "p.html"): at("w", "q.html")})
			return err
		}, at("w", "q.html"), true},
		{"its work moved", func(ctx context.Context) error { _, err := l.MoveWork(ctx, at("w"), at("x")); return err }, at("x", "q.html"), true},
		{"made of another", func(ctx context.Context) error { return l.Printed(ctx, at("x", "p.pdf"), "", true) }, "", false},
	} {
		if err := x.do(t.Context()); err != nil {
			t.Fatal(x.when, err)
		}
		all, err := l.List(t.Context(), "")
		if err != nil || len(all) != 1 || all[0].PrintedFrom != x.page || all[0].Reworked != x.kept {
			t.Errorf("%s: %+v %v", x.when, all, err)
		}
	}
	if err := l.Printed(t.Context(), at("x", "p.pdf"), "q.html", false); err == nil {
		t.Error("a path that is not absolute is kept")
	}
}
