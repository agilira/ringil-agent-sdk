// memimport.go: a memory another assistant wrote, brought into the
// user's (Your Ringil's import, and the chat's import_memory)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"net/http"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/memory"
	"github.com/agilira/ringil-agent-sdk/provider/retry"
)

// importModel is the model that reads an import: the service model, else
// the run's (the main agent's, outside a run); past the month's limit
// none, a spend that is not asked again.
func (c *cli) importModel(octx *orpheus.Context) func(context.Context) (agent.Provider, error) {
	return func(context.Context) (agent.Provider, error) {
		if l, limit := c.ledger(), c.monthlyLimit(); l != nil && limit > 0 {
			if _, over := l.over(limit); over {
				return nil, errors.New(ErrBudget, "the month's limit is reached").WithUserMessage("The monthly limit is reached: raise it in Budget to import.")
			}
		}
		if p := c.serviceModel(octx); p != nil {
			return p, nil
		}
		res, err := c.resolver(octx)
		if err != nil {
			return nil, err
		}
		list, err := c.runModels(octx, res)
		if err != nil {
			return nil, err
		}
		p, err := c.chain(octx, res, list, "low")
		if err != nil {
			return nil, err
		}
		return retry.Wrap(p, retry.Config{}), nil
	}
}

// importCost counts what an import's reading cost: in the month's
// spend, and, in a chat (import_memory), in the run's as its tool's own,
// as an image made is (audit 16/12: the message's cost left it out).
func (c *cli) importCost(ctx context.Context, got memory.Imported) {
	u := got.Usage
	if u.Input == 0 && u.Output == 0 && u.Cost == 0 {
		return
	}
	if u.Cost == 0 {
		if pr, ok := c.priceOf(ctx, got.Model); ok {
			u.Cost = pr.Cost(u)
		}
	}
	agent.ToolSpent(ctx, u.Cost)
	if l := c.ledger(); l != nil {
		l.Observe(agent.Event{Kind: agent.EventModel, Usage: u, Model: got.Model, Provider: got.Provider})
	}
}

// memoryImport is tools with import_memory over mem, for a chat's
// agent; without a memory, tools alone.
func (c *cli) memoryImport(octx *orpheus.Context, mem agent.Memory, tools []agent.Tool) []agent.Tool {
	if mem == nil {
		return tools
	}
	return append(tools, memory.ImportTool(outside(mem), c.importModel(octx), c.importCost))
}

// importedOut is what POST /v1/memories/import answers.
type importedOut struct {
	Saved []string `json:"saved"`
	Known int      `json:"known"`
}

// importMemories keeps the facts of what another assistant remembers,
// pasted by the person ({"text"}), the memory does not hold yet.
func (c *cli) importMemories(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Text string `json:"text"`
		}
		// the text's limit, its own words past it: a body twice as long
		// (JSON escapes) before the generic one (audit 16/12)
		if !decodeJSONLimit(w, r, &in, 2*memory.MaxImport+1024) {
			return
		}
		c.withMemory(w, octx, func(mem agent.Memory) {
			p, err := c.importModel(octx)(r.Context())
			if err != nil {
				importFailed(w, err)
				return
			}
			got, err := memory.Import(r.Context(), outside(mem), p, in.Text)
			c.importCost(r.Context(), got)
			if err != nil {
				importFailed(w, err)
				return
			}
			writeJSON(w, http.StatusOK, importedOut{Saved: append([]string{}, got.Saved...), Known: got.Known})
		})
	}
}

// importFailed says why an import kept nothing: the text (nothing in it,
// too long), the month's limit, or the model or the memory.
func importFailed(w http.ResponseWriter, err error) {
	switch {
	case memory.ImportRefused(err):
		code := importCode(err)
		fail(w, http.StatusBadRequest, code, codeMessage(err, errors.ErrorCode(code)))
	case errors.HasCode(err, ErrBudget):
		fail(w, http.StatusConflict, string(ErrBudget), describe(err))
	default:
		fail(w, http.StatusBadGateway, "MEMORY", describe(err))
	}
}

// importCode is the code of an import refused, for the app's own words.
func importCode(err error) string {
	for _, code := range []errors.ErrorCode{memory.ErrImportEmpty, memory.ErrImportTooLong, memory.ErrImportNothing} {
		if errors.HasCode(err, code) {
			return string(code)
		}
	}
	return "MEMORY"
}
