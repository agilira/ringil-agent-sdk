// modelname_test.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package modelname

import (
	"slices"
	"testing"
)

func TestCandidates(t *testing.T) {
	for _, c := range []struct {
		name string
		want []string
	}{
		{"claude-opus-5-5", []string{"claude-opus-5-5", "claude-opus-5-5"}},
		{"x-ai/Grok-4.7", []string{"x-ai/Grok-4.7", "x-ai/grok-4-7", "Grok-4.7", "grok-4-7"}},
		{"claude-haiku-4-5-20251001", []string{"claude-haiku-4-5-20251001", "claude-haiku-4-5-20251001", "claude-haiku-4-5", "claude-haiku-4-5"}},
		{"gpt-5-2025-08-07", []string{"gpt-5-2025-08-07", "gpt-5-2025-08-07", "gpt-5", "gpt-5"}},
		{"x-ai/grok-4-20250709", []string{"x-ai/grok-4-20250709", "x-ai/grok-4-20250709", "x-ai/grok-4", "x-ai/grok-4",
			"grok-4-20250709", "grok-4-20250709", "grok-4", "grok-4"}},
		{"a/-20250709", []string{"a/-20250709", "a/-20250709", "-20250709", "-20250709"}},
	} {
		if got := Candidates(c.name); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDateSuffix(t *testing.T) {
	for name, want := range map[string]string{
		"a-20251001": "-20251001", "a-2025-10-01": "-2025-10-01", "-20251001": "",
		"a-2025100": "", "a-2025x1001": "", "": "", "gpt-5": "",
	} {
		if got := DateSuffix(name); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}
