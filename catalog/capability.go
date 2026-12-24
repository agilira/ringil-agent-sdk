// capability.go: what a model can do
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package catalog says which models a provider has and what each can do,
// without a list of models written in the code: models change too often.
//
// The models come from the provider's own list ([ParseListing]), with the
// capabilities it declares. What it does not declare comes from
// OpenRouter's public list ([ParseOpenRouter]), which says what each
// model reads and makes. What no list says (a model's own web search, a
// provider's extra models, corrections) comes from a small table of rules
// by model family ([Rules]), downloaded like the lists and built into the
// program for when there is no network. [Resolve] puts the three together.
package catalog

import (
	"encoding/json"
	"math/bits"
)

// Capability is one thing a model can do.
type Capability uint8

// The capabilities, in the order the app shows them.
const (
	Text       Capability = iota // writes text: chat, agents, workflows
	Images                       // reads images
	Video                        // reads video
	Audio                        // hears sounds: speech, music
	PDF                          // reads PDF documents
	WebSearch                    // searches the web by itself
	ImageGen                     // makes images
	VideoGen                     // makes video
	Transcribe                   // turns speech into text
	Speech                       // reads text aloud
	AudioGen                     // makes sounds and music
	Embed                        // turns text into vectors for search by meaning
	count
)

// Reasoning is a trait, not a capability: a model that thinks before it
// answers, and so takes a thinking level. Only the catalog says it (never
// a use to choose, save or propose): it is not among All, nor in a set's
// JSON, nor in AllCaps.
const Reasoning = count

// EffortNone and EffortLow are traits too, of a model that reasons: it
// takes "none" (no thinking at all), "low". OpenRouter's list alone says
// it, of the model as OpenRouter serves it.
const (
	EffortNone = Reasoning + 1 + iota
	EffortLow
)

// efforts are the levels a model says it takes; withTraits the
// capabilities and the traits.
const (
	efforts    = Set(1)<<EffortNone | Set(1)<<EffortLow
	withTraits = AllCaps | 1<<Reasoning | efforts
)

// names are the capabilities' names.
var names = [count]string{
	"text", "images", "video", "audio", "pdf", "web_search", "image_gen",
	"video_gen", "transcribe", "speech", "audio_gen", "embed",
}

// String is the capability's name in files and in the API ("web_search").
func (c Capability) String() string {
	if c < count {
		return names[c]
	}
	return "unknown"
}

// ParseCapability is the capability of name, if there is one.
func ParseCapability(name string) (Capability, bool) {
	for i, n := range names {
		if n == name {
			return Capability(i), true
		}
	}
	return 0, false
}

// All are the capabilities, in order.
func All() []Capability {
	out := make([]Capability, count)
	for i := range out {
		out[i] = Capability(i)
	}
	return out
}

// Set is a set of capabilities. In JSON it is a list of names; a name
// this version does not know (from a newer list) is left out.
type Set uint16

// AllCaps is every capability.
const AllCaps = Set(1)<<count - 1

// SetOf is the set of cs.
func SetOf(cs ...Capability) Set {
	var s Set
	for _, c := range cs {
		if c <= EffortLow {
			s |= 1 << c
		}
	}
	return s
}

// Has says whether s holds c.
func (s Set) Has(c Capability) bool { return c <= EffortLow && s&(1<<c) != 0 }

// Len is the number of capabilities in s.
func (s Set) Len() int { return bits.OnesCount16(uint16(s & AllCaps)) }

// List is s in order.
func (s Set) List() []Capability {
	out := make([]Capability, 0, s.Len())
	for _, c := range All() {
		if s.Has(c) {
			out = append(out, c)
		}
	}
	return out
}

// MarshalJSON writes s as a list of names.
func (s Set) MarshalJSON() ([]byte, error) {
	out := make([]string, 0, s.Len())
	for _, c := range s.List() {
		out = append(out, c.String())
	}
	return json.Marshal(out)
}

// UnmarshalJSON reads a list of names; unknown ones are left out.
func (s *Set) UnmarshalJSON(b []byte) error {
	var list []string
	if err := json.Unmarshal(b, &list); err != nil {
		return err
	}
	*s = 0
	for _, n := range list {
		if c, ok := ParseCapability(n); ok {
			*s |= SetOf(c)
		}
	}
	return nil
}
