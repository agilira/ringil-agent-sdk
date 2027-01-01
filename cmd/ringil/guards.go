// guards.go: every call to a provider behind a breaker and a pace
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"strings"
	"time"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/provider/circuit"
	"github.com/agilira/ringil-agent-sdk/provider/guard"
	"github.com/agilira/ringil-agent-sdk/provider/ratelimit"
	"github.com/agilira/ringil-agent-sdk/tools/websearch"
)

// providerLimits are every provider's: wide enough that a person's chats,
// workers and automations together never feel them, and a loop gone wrong
// does. A provider that wants less says so (429), and is waited for. A
// breaker is open for a short while: images and memory have no model
// standing in.
var providerLimits = guard.Config{
	Circuit: circuit.Config{Failures: circuit.DefaultFailures, OpenFor: 10 * time.Second},
	Rate:    ratelimit.Config{RequestsPerMinute: 240, Burst: 20, MaxConcurrent: 16},
}

// newGuards are a process's guards: one set, shared by all its runs
// (forRun), so that what one chat finds down no other waits for.
func newGuards() *guard.Guards {
	g, err := guard.New(providerLimits)
	if err != nil {
		panic(err) // the constants above, checked by the tests
	}
	return g
}

// guarded is the guard of model at ep, with ep's key.
func (c *cli) guarded(ep providers.Endpoint, model string) *guard.Guard {
	return c.guards.For(ep.Kind+" "+strings.TrimRight(ep.Base, "/")+" "+ep.KeyName, model)
}

// guardedSearch is a search service behind its guard.
type guardedSearch struct {
	websearch.Service
	guard *guard.Guard
}

func (s guardedSearch) Search(ctx context.Context, query string, max int) (list []websearch.Result, err error) {
	err = s.guard.Do(ctx, func() error {
		var err error
		list, err = s.Service.Search(ctx, query, max)
		return err
	})
	return list, err
}
