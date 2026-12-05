// tools_test.go: which tools go whole
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"slices"
	"testing"

	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// The core tools go whole, the others as a line to load with tool_search;
// a /automate run gets its tools whole too (audit 02/12).
func TestCoreToolsGoWhole(t *testing.T) {
	h := newHarness(t, "", fake.Reply("ok"))
	if code := h.run("run", "--workspace", t.TempDir(), "x"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	light := map[string]bool{}
	for _, s := range h.script.Requests()[0].Tools {
		light[s.Name] = string(s.InputSchema) == `{"type":"object"}`
	}
	for name, wantLight := range map[string]bool{"read_file": false, "grep": false, "now": true} {
		if l, ok := light[name]; !ok || l != wantLight {
			t.Errorf("%s: sent %v, light %v", name, ok, l)
		}
	}
	c := &cli{automating: true, projecting: true}
	// web_search too: found through tool_search, it cost a step (03/12)
	for _, name := range []string{"create_trigger", "create_skill", "start_project", "notes", planTool, "web_search", newArtifactTool} {
		if !slices.Contains(c.core(), name) {
			t.Errorf("%s not core", name)
		}
	}
	if slices.Contains((&cli{}).core(), "create_trigger") {
		t.Error("create_trigger core outside /automate")
	}
}
