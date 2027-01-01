// providers_images_test.go: how many images a provider is sent
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"testing"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
)

func TestKeptImages(t *testing.T) {
	for _, x := range []struct {
		ep   providers.Endpoint
		want int
	}{
		{providers.Endpoint{Name: "anthropic", Kind: providers.Anthropic}, 0},
		{providers.Endpoint{Name: "openrouter", Kind: providers.OpenAI, Base: "https://openrouter.ai/api/v1"}, hostedImages},
		{providers.Endpoint{Name: "openrouter", Kind: providers.OpenAI, Base: "http://127.0.0.1:8080/v1"}, 1},
		{providers.Endpoint{Name: "mio-server", Kind: providers.OpenAI, Base: "https://gpu.example/v1"}, 1},
		{providers.Endpoint{Name: "ollama", Kind: providers.OpenAI, Base: "http://nas:11434/v1", Ollama: true}, 1},
	} {
		if got := keptImages(x.ep); got != x.want {
			t.Errorf("%s at %s: %d, not %d", x.ep.Name, x.ep.Base, got, x.want)
		}
	}
}
