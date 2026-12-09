// compactcfg.go: how a conversation is shortened
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
)

// defaultMaxContext is the most tokens a conversation grows to, whatever
// the model's window (09/12): every turn sends it all again, and a model
// loses track in the middle of a long one well before its edge.
const defaultMaxContext = 400_000

// compaction is a run's (and its workers'): summarized when asked, the
// context bounded.
func (c *cli) compaction(ctx *orpheus.Context) agent.Compaction {
	maxContext := c.flagInt(ctx, "max-context")
	if maxContext == 0 {
		maxContext = defaultMaxContext
	}
	return agent.Compaction{Summarize: c.flagBool(ctx, "summarize"), MaxContext: maxContext}
}
