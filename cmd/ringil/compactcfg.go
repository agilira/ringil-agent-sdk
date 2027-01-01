// compactcfg.go: how a conversation is shortened
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"strings"

	"github.com/agilira/orpheus/pkg/orpheus"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"

	agent "github.com/agilira/ringil-agent-sdk"
)

// defaultMaxContext is the most tokens a conversation grows to, whatever
// the model's window (09/12): every turn sends it all again, and a model
// loses track in the middle of a long one well before its edge.
const defaultMaxContext = 400_000

// compaction is a run's (and its workers'): the context bounded, the turns
// left out summarized, as the assistants people know do (10/12: they were
// dropped unless asked), by the service model when there is one (as good
// as the chat's for a summary, measured 10/12), else the chat's.
func (c *cli) compaction(ctx *orpheus.Context) agent.Compaction {
	maxContext := c.flagInt(ctx, "max-context")
	if maxContext == 0 {
		maxContext = defaultMaxContext
	}
	return agent.Compaction{MaxContext: maxContext, Summarizer: c.summarizer(ctx)}
}

// summarizer is the service model for the summaries, nil for the chat's
// own: none set, or a chat on a model of this machine or network, which
// keeps its transcript there (audit 10/12); the model that answers first
// is runModels', as the run builds it.
func (c *cli) summarizer(ctx *orpheus.Context) agent.Provider {
	if strings.TrimSpace(c.conf().ServiceModel) == "" {
		return nil
	}
	res, err := c.resolver(ctx)
	if err != nil {
		return nil
	}
	list, err := c.runModels(ctx, res)
	if err != nil || len(list) == 0 {
		return nil
	}
	if svc, err := providers.ParseRef(c.conf().ServiceModel); err == nil && c.onPremises(list[0]) && !c.onPremises(svc) {
		return nil
	}
	return c.serviceModel(ctx)
}

// onPremises says whether m runs on this machine or this network.
func (c *cli) onPremises(m providers.Ref) bool {
	ep, err := c.conf().Providers.At(m.Provider)
	return err == nil && onPremises(ep.Base)
}
