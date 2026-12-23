// security_test.go: whatever the text, no panic, no half mark
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package redact

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func FuzzText(f *testing.F) {
	for _, k := range keys() {
		f.Add("a " + k + " b")
	}
	f.Add("password: gelato2024!")
	f.Add("\xff\xfe" + keys()["github"] + "\u200b\n\n")
	fl := New()
	f.Fuzz(func(t *testing.T, s string) {
		out, found := fl.Text(s)
		if !found && out != s {
			t.Fatalf("changed with nothing found: %q %q", s, out)
		}
		if utf8.ValidString(s) && !utf8.ValidString(out) {
			t.Fatalf("a character cut: %q", out)
		}
		if raw, _ := json.Marshal(map[string]string{"a": s, "b": "x"}); !json.Valid(fl.json(raw)) {
			t.Fatalf("no JSON: %q", raw)
		}
		if found && !HasMark(s) {
			putBack(t, fl, out, s)
		}
	})
}

func putBack(t *testing.T, f *Filter, out, s string) {
	if back, ok := f.Restore(out, s); !ok || back != s {
		t.Fatalf("not put back: %q %q", s, back)
	}
}

// A long text takes no time out of measure, a hostile one neither.
func TestTextInTime(t *testing.T) {
	if raceEnabled {
		t.Skip("wall-clock timing test skipped under -race")
	}
	for what, s := range map[string]string{
		"words":    strings.Repeat("il token della password e la chiave api del 2024, ", 20000),
		"one run":  strings.Repeat("a1B2", 250000),
		"sk":       strings.Repeat("sk-ant-api03-", 80000),
		"begin":    strings.Repeat("-----BEGIN PRIVATE"+" KEY-----", 30000),
		"password": strings.Repeat("password=", 100000),
		"hex":      strings.Repeat("0f ", 330000),
	} {
		began := time.Now()
		New().Text(s)
		if took := time.Since(began); took > 5*time.Second {
			t.Errorf("%s: %v for %d bytes", what, took, len(s))
		} else {
			t.Logf("%s: %v", what, took)
		}
	}
}
