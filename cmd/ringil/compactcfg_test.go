// compactcfg_test.go: the context a conversation grows to
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"testing"

	"github.com/agilira/orpheus/pkg/orpheus"
)

// 400k unless ringil.yaml or the flag says otherwise.
func TestMaxContext(t *testing.T) {
	h := newHarness(t, "")
	env(h, map[string]string{})
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		if got := h.c.compaction(ctx).MaxContext; got != defaultMaxContext {
			t.Errorf("default %d", got)
		}
		return nil
	})
	h = newHarness(t, "")
	env(h, map[string]string{})
	writeConfig(t, h.dir, "max_context: 200000\nsummarize: true\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		if c := h.c.compaction(ctx); c.MaxContext != 200_000 || !c.Summarize {
			t.Errorf("from the file %+v", c)
		}
		return nil
	})
	h = newHarness(t, "")
	env(h, map[string]string{})
	loaded(t, h.c, []string{"--max-context", "100000"}, func(ctx *orpheus.Context) error {
		if got := h.c.compaction(ctx).MaxContext; got != 100_000 {
			t.Errorf("from the flag %d", got)
		}
		return nil
	})
}
