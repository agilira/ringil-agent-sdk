// work_test.go: what the person works on, said to the agent
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

// Every kind of work a chat may choose is said to the agent; none, or one
// that is not, adds nothing.
func TestWorkSystem(t *testing.T) {
	c := &cli{}
	for _, w := range agent.WorkKinds {
		c.chosenWork = w
		if got := c.workSystem("base"); !strings.HasPrefix(got, "base\n\n") || len(got) < 40 {
			t.Errorf("%s: %q", w, got)
		}
	}
	for _, w := range []string{"", "novel"} {
		c.chosenWork = w
		if got := c.workSystem("base"); got != "base" {
			t.Errorf("%q: %q", w, got)
		}
	}
	if len(works) != len(agent.WorkKinds) || slices.ContainsFunc(agent.WorkKinds, func(w string) bool { _, ok := works[w]; return !ok }) {
		t.Error("a kind of work is not said")
	}
	c.chosenWork = "animation"
	if !strings.Contains(c.workSystem(""), "never a generated video") {
		t.Error("an animation is not a generated video")
	}
}
