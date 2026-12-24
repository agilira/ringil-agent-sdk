// modelsdev.go: what each provider's models read and make, from models.dev
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package catalog

import (
	"encoding/json"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/internal/modelname"
)

// ModelsDevURL is models.dev's catalog (MIT): for each provider, its
// models under the provider's own names, with what each reads and makes.
// It needs no key. Providers' own lists rarely say it (Google's, NVIDIA's
// and OpenAI's give names only): this is the source that knows that
// "nano-banana-pro-preview" makes images.
const ModelsDevURL = "https://models.dev/api.json"

// devKnows are the capabilities models.dev has a word for: a model it
// lists without one of them does not have it. A model's own web search is
// not among them.
const devKnows = withTraits &^ (1<<WebSearch | efforts)

// Bounds of models.dev's catalog.
const (
	maxDevProviders = 2000
	maxDevFile      = 64 << 20
)

// ModelsDev are the capabilities of the models models.dev lists: by its
// provider's id, under the model's name in [modelname.Normal] form; and,
// for a provider of one's own, under the model's own name alone, when
// every provider that lists it agrees.
type ModelsDev struct {
	byProvider map[string]map[string]Set
	any        map[string]Set
}

type devModel struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Reasoning  bool   `json:"reasoning"`
	Modalities struct {
		Input  []string `json:"input"`
		Output []string `json:"output"`
	} `json:"modalities"`
}

// ParseModelsDev reads models.dev's catalog. A model whose name is not
// one, or with nothing it reads or makes, is left out.
func ParseModelsDev(body []byte) (ModelsDev, error) {
	var raw map[string]struct {
		Models map[string]devModel `json:"models"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return ModelsDev{}, errors.Wrap(err, ErrCatalog, "models.dev's catalog is not in the expected format")
	}
	if len(raw) > maxDevProviders {
		return ModelsDev{}, errors.New(ErrCatalog, "models.dev's catalog has too many providers")
	}
	d := ModelsDev{byProvider: map[string]map[string]Set{}, any: map[string]Set{}}
	shared, count := map[string]bool{}, 0
	for prov, p := range raw {
		if !goodID(prov) {
			continue
		}
		for id, m := range p.Models {
			if count++; count > maxModels {
				return ModelsDev{}, errors.New(ErrCatalog, "models.dev's catalog is too long")
			}
			d.add(prov, id, devCaps(m), shared)
		}
	}
	if len(d.byProvider) == 0 {
		return ModelsDev{}, errors.New(ErrCatalog, "models.dev's catalog has no models")
	}
	return d, nil
}

func (d ModelsDev) add(prov, id string, caps Set, shared map[string]bool) {
	if !goodID(id) || caps == 0 {
		return
	}
	if d.byProvider[prov] == nil {
		d.byProvider[prov] = map[string]Set{}
	}
	d.byProvider[prov][modelname.Normal(id)] = caps
	own := modelname.Normal(modelname.Own(id))
	if c, seen := d.any[own]; seen && c != caps || shared[own] {
		shared[own] = true
		delete(d.any, own)
		return
	}
	d.any[own] = caps
}

// devCaps are a model's capabilities: by its kind for the models that do
// one thing (embeddings, transcription, speech), else by what it reads and
// makes, as for OpenRouter's list.
func devCaps(m devModel) Set {
	switch m.Type {
	case "embedding":
		return SetOf(Embed)
	case "transcription":
		return SetOf(Transcribe)
	case "speech":
		return SetOf(Speech)
	case "reranking", "realtime":
		return 0
	}
	in := make([]string, 0, len(m.Modalities.Input))
	for _, i := range m.Modalities.Input {
		if i == "pdf" {
			i = "file" // OpenRouter's word
		}
		in = append(in, i)
	}
	return thinks(modalities(in, m.Modalities.Output), m.Reasoning)
}

// thinks is s with Reasoning when the model reasons and writes text.
func thinks(s Set, reasons bool) Set {
	if reasons && s.Has(Text) {
		s |= SetOf(Reasoning)
	}
	return s
}

// Lookup finds a model of provider (models.dev's id for it) by the name
// the provider uses; with no provider, or one it does not list, by the
// model's own name across providers.
func (d ModelsDev) Lookup(provider, name string) (Set, bool) {
	names := modelname.Candidates(name)
	if m, ok := d.byProvider[provider]; ok {
		if s, ok := m[modelname.Normal(name)]; ok {
			return s, true
		}
		for _, n := range names {
			if s, ok := m[n]; ok {
				return s, true
			}
		}
		return 0, false // its provider lists it not: not another's guess
	}
	for _, n := range names {
		if s, ok := d.any[n]; ok {
			return s, true
		}
	}
	return 0, false
}

// Known are the public catalogs a provider's own list is completed with:
// models.dev's first, then OpenRouter's. Either may be empty.
type Known struct {
	Dev        ModelsDev
	OpenRouter Modalities
}
