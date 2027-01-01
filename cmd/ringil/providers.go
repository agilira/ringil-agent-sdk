// providers.go: the provider of a run's main model
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"net/url"

	"github.com/agilira/orpheus/pkg/orpheus"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/secrets"
)

// runEndpoint is the provider of the run's main model: the role's, else
// the main one.
func (c *cli) runEndpoint(ctx *orpheus.Context, res secrets.Resolver) (providers.Endpoint, error) {
	list, err := c.runModels(ctx, res)
	if err != nil {
		return providers.Endpoint{}, err
	}
	return c.conf().Providers.At(list[0].Provider)
}

// hostedImages is how many of the latest messages send their images to a
// service we know: enough to look at a work's parts, or before and after.
// With one, what was seen last is out of sight at the next look, and the
// agent looks again, for ever (26/12: 19 looks at one page).
const hostedImages = 6

// keepImages is how many of the latest messages send their images: all to
// Claude and Gemini, hostedImages to the other services we know, and to a
// server of one's own only the latest, for some (llama.cpp, some vLLM
// builds) take one image per request.
func (c *cli) keepImages(ctx *orpheus.Context) int {
	res, err := c.resolver(ctx)
	if err != nil {
		return 1
	}
	ep, err := c.runEndpoint(ctx, res)
	if err != nil {
		return 1
	}
	return keptImages(ep)
}

func keptImages(ep providers.Endpoint) int {
	switch ep.Kind {
	case providers.Anthropic, providers.Gemini, providers.Vertex:
		return 0
	}
	at, err := url.Parse(ep.Base)
	if _, known := providers.Native(ep.Name); !known || ep.Ollama || err != nil || at.Hostname() == "localhost" || loopback(at.Hostname()) {
		return 1
	}
	return hostedImages
}
