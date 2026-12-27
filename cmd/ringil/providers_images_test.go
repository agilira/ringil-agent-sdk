// providers_images_test.go: how many images a provider is sent
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import "testing"

func TestKeptImages(t *testing.T) {
	for _, x := range []struct {
		ep   endpoint
		want int
	}{
		{endpoint{name: "anthropic", kind: providerAnthropic}, 0},
		{endpoint{name: "openrouter", kind: providerOpenAI, base: "https://openrouter.ai/api/v1"}, hostedImages},
		{endpoint{name: "openrouter", kind: providerOpenAI, base: "http://127.0.0.1:8080/v1"}, 1},
		{endpoint{name: "mio-server", kind: providerOpenAI, base: "https://gpu.example/v1"}, 1},
		{endpoint{name: "ollama", kind: providerOpenAI, base: "http://nas:11434/v1", ollama: true}, 1},
	} {
		if got := x.ep.keptImages(); got != x.want {
			t.Errorf("%s at %s: %d, not %d", x.ep.name, x.ep.base, got, x.want)
		}
	}
}
