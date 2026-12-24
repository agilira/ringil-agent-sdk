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
	if !strings.Contains(c.workSystem(""), "Do not use a generated video") {
		t.Error("an animation is not a generated video")
	}
}

// 24/12, Antonio: asked in words ("make me a site"), the agent knows how
// one is made as when the kind was chosen in the app; a kind added to the
// list is offered with no change of the tool.
func TestStartWorkSaysHowItsKindIsMade(t *testing.T) {
	w := newWorkshop(t.TempDir())
	w.project = true
	w.started = func(string, string) error { return nil }
	w.howTo = (&cli{}).howTo
	d := w.tool().Spec().Description
	for _, kind := range agent.WorkKinds {
		said, err := w.make(t.Context(), startWorkIn{Title: "A " + kind, Kind: kind})
		if err != nil || !strings.Contains(said, works[kind]) || !strings.Contains(d, kind) {
			t.Errorf("%s: %q %v", kind, said, err)
		}
	}
	if said, err := w.make(t.Context(), startWorkIn{Title: "x", Kind: "spaceship"}); err != nil || strings.Contains(said, "working on") {
		t.Errorf("of a kind there is not: %q %v", said, err)
	}
	if said, err := w.make(t.Context(), startWorkIn{Title: "An app"}); err != nil || strings.Contains(said, "working on") {
		t.Errorf("of no kind: %q %v", said, err)
	}
}
