// resolve.go: a provider's models and their capabilities, from every source
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package catalog

import (
	"cmp"
	"slices"

	"github.com/agilira/ringil-agent-sdk/internal/modelname"
)

// Model is a provider's model with what it can do.
type Model struct {
	ID            string `json:"id"`
	Title         string `json:"title,omitempty"`
	Caps          Set    `json:"caps"`
	ContextWindow int    `json:"context_window,omitempty"`
}

// Resolve puts a provider's models together: those its list shows, then
// the extra ones of its rules. For each, in order, the source that has a
// word on a capability decides it: the provider's list, then models.dev's
// catalog, then OpenRouter's (either may be empty), then the list's hints
// for a model neither knows, then the rules' Add; last the rules' Force
// and Drop correct the result.
func Resolve(provider string, listed []Listed, known Known, rules *Rules) []Model {
	out := make([]Model, 0, len(listed))
	seen := map[string]bool{}
	n, _ := rules.Native(provider)
	for _, l := range listed {
		seen[l.ID] = true
		out = append(out, Model{ID: l.ID, Title: l.Title, ContextWindow: l.ContextWindow, Caps: caps(provider, n, l, known, rules)})
	}
	for _, e := range n.Extra {
		if !seen[e.ID] {
			seen[e.ID] = true
			out = append(out, Model{ID: e.ID, Caps: e.Caps & AllCaps})
		}
	}
	return out
}

func caps(provider string, n Native, l Listed, src Known, rules *Rules) Set {
	have, known := l.Caps&l.Known, l.Known
	found := false
	dev := cmp.Or(n.Dev, n.Name)
	if n.local() {
		dev = "" // its models.dev list is a sample, not what it runs
	}
	if s, ok := src.Dev.Lookup(dev, l.ID); ok {
		have |= s & devKnows &^ known
		known |= devKnows
		found = true
	}
	if s, ok := src.OpenRouter.lookup(n.Vendor, l.ID); ok {
		have |= s & orKnows &^ known
		known |= orKnows
		found = true
	}
	if !found {
		have |= l.Hint &^ known
		known |= l.Hint
	}
	return rules.apply(provider, l.ID, have, known)
}

// apply fills what no source knew with the rules' Add, then corrects the
// result with their Force and Drop.
func (rs *Rules) apply(provider, id string, have, known Set) Set {
	if rs == nil {
		return have & AllCaps
	}
	var force, drop Set
	for _, r := range rs.Rules {
		if r.applies(provider, id) && (have|force)&^drop&r.Needs == r.Needs {
			have |= r.Add &^ known
			known |= r.Add
			force = force&^r.Drop | r.Force&^r.Drop
			drop = drop&^r.Force | r.Drop
		}
	}
	return (have | force) &^ drop & AllCaps
}

func (r Rule) applies(provider, id string) bool {
	return (r.Provider == "" || r.Provider == provider) && matches(r.Match, id)
}

// Defaults are, for each capability some model has, the model to propose:
// the first of models (newest first) of the first family in prefer that
// has it, else the first model that has it.
func Defaults(models []Model, prefer map[string][]string) map[Capability]string {
	out := map[Capability]string{}
	for _, c := range All() {
		if id := choose(models, c, prefer[c.String()]); id != "" {
			out[c] = id
		}
	}
	return out
}

func choose(models []Model, c Capability, families []string) string {
	for _, f := range slices.Concat(families, []string{"*"}) {
		for _, m := range models {
			if m.Caps.Has(c) && matches(f, m.ID) {
				return m.ID
			}
		}
	}
	return ""
}

// lookup is name under vendor's prefix first, when there is one.
func (m Modalities) lookup(vendor, name string) (Set, bool) {
	if vendor != "" {
		if s, ok := m.Lookup(vendor + "/" + modelname.Own(name)); ok {
			return s, true
		}
	}
	return m.Lookup(name)
}

// own is a model's own name in normal form, what patterns match.
func own(id string) string { return modelname.Normal(modelname.Own(id)) }
