// lastresort.go: tools the model is given only once the host opens them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"context"
	"slices"
)

// LastResort are tools kept from the model until they are open: a shell that
// could do everything is chosen for everything, whatever its description says.
// While they are closed they are in no list and tool_search does not find
// them; a call all the same reaches the tool, which is to answer what to do
// instead. Once open they come after every other tool, so that what came
// before them stays as the provider's cache has it.
type LastResort struct {
	// Tools are their names; none keeps nothing back.
	Tools []string
	// Open says whether the one of that name is open, asked before each model
	// call with the run's ctx (RootRunID, UserSaid); nil never opens them.
	Open func(ctx context.Context, name string) bool
}

// split are the tools of specs always given, and those kept back.
func (l LastResort) split(specs []ToolSpec) (given, back []ToolSpec) {
	if len(l.Tools) == 0 {
		return specs, nil
	}
	for _, s := range specs {
		if slices.Contains(l.Tools, s.Name) {
			back = append(back, s)
		} else {
			given = append(given, s)
		}
	}
	return given, back
}

// opened are the ones of back to give now.
func (l LastResort) opened(ctx context.Context, back []ToolSpec) []ToolSpec {
	if l.Open == nil {
		return nil
	}
	var out []ToolSpec
	for _, s := range back {
		if l.Open(ctx, s.Name) {
			out = append(out, s)
		}
	}
	return out
}
