// resolve.go: a provider's models and their capabilities, from every source
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package catalog

import (
	"cmp"
	"slices"
	"strings"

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
		c, useless := caps(provider, n, l, known, rules)
		if !useless {
			out = append(out, Model{ID: l.ID, Title: l.Title, ContextWindow: l.ContextWindow, Caps: c})
		}
	}
	for _, e := range n.Extra {
		if !seen[e.ID] {
			seen[e.ID] = true
			out = append(out, Model{ID: e.ID, Caps: e.Caps & AllCaps})
		}
	}
	return out
}

// Lookup is what the catalog knows model id of provider can do, alone (no
// list of the provider's): useless when it knows the model does nothing
// ringil uses, which [Resolve] leaves out.
func Lookup(provider, id string, known Known, rules *Rules) (Set, bool) {
	n, _ := rules.Native(provider)
	return caps(provider, n, Listed{ID: id}, known, rules)
}

// caps: useless is a model a source or a rule knows of and that is left
// with nothing (a voice model, 21/12: gpt-audio); one no source knows is
// not useless, only unknown.
func caps(provider string, n Native, l Listed, src Known, rules *Rules) (Set, bool) {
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
	have, known = rules.apply(provider, l.ID, have, known)
	return have, have&AllCaps == 0 && known != 0
}

// apply fills what no source knew with the rules' Add, then corrects the
// result with their Force and Drop; it returns that, and what is known of
// the model: a rule that adds, forces or drops a capability knows of it.
func (rs *Rules) apply(provider, id string, have, known Set) (Set, Set) {
	if rs == nil {
		return have & withTraits, known
	}
	var force, drop Set
	for _, r := range rs.Rules {
		if r.applies(provider, id) && (have|force)&^drop&r.Needs == r.Needs {
			have |= r.Add &^ known
			known |= r.Add | r.Force | r.Drop
			force = force&^r.Drop | r.Force&^r.Drop
			drop = drop&^r.Force | r.Drop
		}
	}
	return (have | force) &^ drop & withTraits, known
}

func (r Rule) applies(provider, id string) bool {
	return (r.Provider == "" || r.Provider == provider) && matches(r.Match, id)
}

// Defaults are, for each capability some model has, the model to propose:
// the newest of the first family in prefer that has it (by its version:
// a provider may list its oldest first, as Google does, whose default was
// a model it had retired, 02/12), else the first model that has it.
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
	for _, f := range families {
		if best := newest(models, c, f); best != "" {
			return best
		}
	}
	for _, m := range models {
		if m.Caps.Has(c) {
			return m.ID
		}
	}
	return ""
}

// newest is the newest model of family that has c; "" for none.
func newest(models []Model, c Capability, family string) string {
	best := ""
	for _, m := range models {
		if m.Caps.Has(c) && matches(family, m.ID) && (best == "" || newer(m.ID, best)) {
			best = m.ID
		}
	}
	return best
}

// newer: a's version is above b's, read as the numbers in their names
// in order (gemini-3.8-flash above gemini-2.5-flash); a snapshot's date
// is not a version (claude-opus-4-20250514 is not above claude-opus-4-6;
// tts-1-1106 is tts-1: audit 02/12).
func newer(a, b string) bool {
	return slices.Compare(numbers(undated(a)), numbers(undated(b))) > 0
}

// undated is id without the date of a snapshot: -YYYYMMDD, -YYYY-MM-DD or
// a last -MMDD or -YYMM (OpenAI's tts-1-1106, Mistral's mistral-embed-2312).
func undated(id string) string {
	id = strings.TrimSuffix(id, modelname.DateSuffix(id))
	if i := strings.LastIndexByte(id, '-'); i > 0 && len(id)-i == 5 && allDigits(id[i+1:]) {
		return id[:i]
	}
	return id
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func numbers(id string) []int {
	var out []int
	n, in := 0, false
	for _, r := range id + "." {
		if r >= '0' && r <= '9' {
			n, in = min(n*10+int(r-'0'), 1<<30), true
			continue
		}
		if in {
			out = append(out, n)
		}
		n, in = 0, false
	}
	return out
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
