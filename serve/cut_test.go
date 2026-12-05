// cut_test.go: a worker's events are cut in the log, still JSON
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCutInput(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{"path": "a.md", "content": strings.Repeat("x", 5000), "edits": []any{1, 2}})
	out := cutInput(raw)
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("not JSON: %s", out)
	}
	if got["path"] != "a.md" || len(got["content"].(string)) > 210 || got["edits"] != nil {
		t.Fatalf("cut: %v", got)
	}
	if cutInput(json.RawMessage(`"text"`)) != nil {
		t.Fatal("an input that is not an object is kept")
	}
}
