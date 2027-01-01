// lastresort_test.go: tools kept back are given one by one, after the others
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"context"
	"testing"
)

func TestLastResort(t *testing.T) {
	specs := []ToolSpec{{Name: "bash"}, {Name: "code"}, {Name: "read"}}
	l := LastResort{Tools: []string{"bash", "code"}}
	given, back := l.split(specs)
	if len(given) != 1 || given[0].Name != "read" || len(back) != 2 {
		t.Fatalf("%v %v", given, back)
	}
	if got := l.opened(t.Context(), back); got != nil {
		t.Errorf("nothing opens them: %v", got)
	}
	l.Open = func(_ context.Context, name string) bool { return name == "code" }
	if got := l.opened(t.Context(), back); len(got) != 1 || got[0].Name != "code" {
		t.Errorf("%v", got)
	}
}
