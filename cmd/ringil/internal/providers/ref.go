// ref.go: a model named with its provider
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package providers

import (
	"strings"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
)

// Ref is a model of a provider: "provider:model", the provider by
// name (a native one or one of providers:), the model as that provider
// names it ("ollama:qwen3:8b", "openrouter:anthropic/claude-sonnet-5.5").
// Profiles list their models so; the providers section by provider.
type Ref struct{ Provider, Model string }

func (m Ref) String() string { return m.Provider + ":" + m.Model }

// ParseRef reads provider:model.
func ParseRef(entry string) (Ref, error) {
	prov, model, ok := strings.Cut(strings.TrimSpace(entry), ":")
	if !ok || prov == "" || strings.TrimSpace(model) == "" {
		return Ref{}, errors.New(clierr.Usage, "models: "+entry+" is not provider:model (anthropic:claude-opus-5-5)")
	}
	return Ref{prov, strings.TrimSpace(model)}, nil
}

// ParseRefs reads a list of provider:model; one that is not refuses all.
func ParseRefs(entries []string) ([]Ref, error) {
	out := make([]Ref, 0, len(entries))
	for _, e := range entries {
		m, err := ParseRef(e)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// OllamaAddress is the OpenAI-compatible base of an Ollama address as
// embedder.url held it ("" the local one; no scheme is http; a trailing
// /v1 is kept once); false when it is not an address.
func OllamaAddress(url string) (string, bool) {
	url = strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(url), "/"), "/v1")
	if url == "" {
		return OllamaBase, true
	}
	if !strings.Contains(url, "://") {
		url = "http://" + url
	}
	if _, err := ParseBase(url + "/v1"); err != nil {
		return "", false
	}
	return url + "/v1", true
}
