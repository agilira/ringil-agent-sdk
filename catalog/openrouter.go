// openrouter.go: what each model reads and makes, from OpenRouter's list
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package catalog

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/internal/modelname"
	"github.com/agilira/ringil-agent-sdk/price"
)

// ErrCatalog: a list or the rules could not be downloaded or read.
const ErrCatalog errors.ErrorCode = "MODEL_CATALOG"

// OpenRouterURL is OpenRouter's public list of every kind of model
// (without the parameter it lists only those that write text). It needs
// no key. It is the price package's list, kept in the same file.
const OpenRouterURL = price.OpenRouterURL

// orKnows are the capabilities OpenRouter's list has a word for: a model
// it lists without one of them does not have it. A model's own web
// search is not among them.
const orKnows = withTraits &^ (1 << WebSearch)

// Bounds of a list from the network.
const (
	maxModels = 20000
	maxName   = 256
)

// Modalities are the capabilities of the models OpenRouter lists, under
// their full name ("anthropic/claude-opus-5-5") and their own
// ("claude-opus-5-5"), in [modelname.Normal] form.
type Modalities map[string]Set

type orModel struct {
	ID           string `json:"id"`
	Architecture struct {
		Input  []string `json:"input_modalities"`
		Output []string `json:"output_modalities"`
	} `json:"architecture"`
	// Parameters are those it takes: "reasoning" when it thinks
	Parameters []string `json:"supported_parameters"`
	// Reasoning is read by effortsOf: another form of it, one model's,
	// is no reason to lose the list
	Reasoning json.RawMessage `json:"reasoning"`
}

// ParseOpenRouter reads OpenRouter's list. Variants (":free") are left
// out, and so is an own name two vendors give different capabilities:
// never guessed.
func ParseOpenRouter(body []byte) (Modalities, error) {
	var list struct {
		Data []orModel `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, errors.Wrap(err, ErrCatalog, "OpenRouter's list is not in the expected format")
	}
	if len(list.Data) > maxModels {
		return nil, errors.New(ErrCatalog, "OpenRouter's list is too long")
	}
	m, shared := Modalities{}, map[string]bool{}
	for _, om := range list.Data {
		m.add(om, shared)
	}
	if len(m) == 0 {
		return nil, errors.New(ErrCatalog, "OpenRouter's list has no models")
	}
	return m, nil
}

func (m Modalities) add(om orModel, shared map[string]bool) {
	if !goodID(om.ID) || strings.Contains(om.ID, ":") {
		return
	}
	caps := thinks(modalities(om.Architecture.Input, om.Architecture.Output), slices.Contains(om.Parameters, "reasoning"))
	caps |= effortsOf(caps, om.Reasoning)
	if caps == 0 {
		return
	}
	own := modelname.Normal(modelname.Own(om.ID))
	if full := modelname.Normal(om.ID); full != own {
		m[full] = caps
	}
	c, seen := m[own]
	if seen && !alike(c, caps) || shared[own] {
		shared[own] = true
		delete(m, own)
		return
	}
	if seen {
		caps &= c // the levels both take
	}
	m[own] = caps
}

// alike: the same capabilities, whatever levels each takes.
func alike(a, b Set) bool { return (a^b)&^efforts == 0 }

// effortsOf are the levels said, as traits, of a model with caps that
// reasons.
func effortsOf(caps Set, raw json.RawMessage) Set {
	var s Set
	var in struct {
		Efforts []string `json:"supported_efforts"`
	}
	if !caps.Has(Reasoning) || json.Unmarshal(raw, &in) != nil {
		return s
	}
	if slices.Contains(in.Efforts, "none") {
		s |= SetOf(EffortNone)
	}
	if slices.Contains(in.Efforts, "low") {
		s |= SetOf(EffortLow)
	}
	return s
}

// modalities are the capabilities of what a model reads and makes. What a
// model reads counts only when it writes text: an embedding model that
// takes images does not "see" them for a conversation. Audio made by a
// model that also writes text is its voice in a conversation, not sounds
// or music.
func modalities(in, out []string) Set {
	var s Set
	for _, o := range out {
		s |= outputs[o]
	}
	if !s.Has(Text) {
		return s
	}
	s &^= SetOf(AudioGen)
	for _, i := range in {
		s |= inputs[i]
	}
	return s
}

var outputs = map[string]Set{
	"text": SetOf(Text), "image": SetOf(ImageGen), "video": SetOf(VideoGen),
	"speech": SetOf(Speech), "transcription": SetOf(Transcribe),
	"audio": SetOf(AudioGen), "embeddings": SetOf(Embed),
}

var inputs = map[string]Set{
	"image": SetOf(Images), "file": SetOf(PDF), "video": SetOf(Video), "audio": SetOf(Audio),
}

// Lookup finds a model by the name its provider uses (see
// [modelname.Candidates]); a local server's "qwen3:8b" is also tried as
// "qwen3-8b", ElevenLabs' "eleven_v3" as "eleven-v3".
func (m Modalities) Lookup(name string) (Set, bool) {
	names := modelname.Candidates(name)
	if dashed := strings.NewReplacer(":", "-", "_", "-").Replace(name); dashed != name {
		names = append(names, modelname.Candidates(dashed)...)
	}
	for _, n := range names {
		if s, ok := m[n]; ok {
			return s, true
		}
	}
	return 0, false
}
