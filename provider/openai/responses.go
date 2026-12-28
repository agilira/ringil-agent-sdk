// responses.go: one call to OpenAI's Responses API
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package openai

import (
	"context"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/httpcall"
	"github.com/agilira/ringil-agent-sdk/internal/responses"
)

// generateResponses is Generate in the Responses API, always streamed:
// with a nil sink the stream is read whole.
func (p *provider) generateResponses(ctx context.Context, req *agent.Request, sink agent.TextSink) (*agent.Response, error) {
	body, err := responses.Encode(req, p.responsesOptions())
	if err == nil && len(p.cfg.Extra) > 0 {
		body, err = withExtra(body, p.cfg.Extra, ownResponsesFields, req.Format != nil)
	}
	if err != nil {
		return nil, errors.Wrap(err, agent.ErrProviderInput, "request does not encode")
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	resp, err := p.send(ctx, body, cancel)
	if err != nil {
		return httpcall.Finish(ctx, nil, err)
	}
	reader := httpcall.NewStallReader(resp.Body, p.stall, cancel)
	out, err := responses.Decode(reader, sink, req.Writing, p.source())
	reader.Stop()
	if closeErr := resp.Body.Close(); closeErr != nil {
		err = httpcall.WithSecondary(err, httpcall.Interrupted(closeErr))
		out = nil
	}
	return httpcall.Finish(ctx, out, err)
}

// ownResponsesFields are the Responses body's fields only the provider
// writes, set or not: Extra adds the others (service_tier, metadata...).
var ownResponsesFields = map[string]bool{"model": true, "input": true, "instructions": true, "tools": true, "tool_choice": true,
	"parallel_tool_calls": true, "stream": true, "store": true, "include": true, "reasoning": true, "max_output_tokens": true,
	"previous_response_id": true, "prompt_cache_key": true}

// responsesOptions: a model given an effort reasons; no summary of the
// thinking, which OpenAI gives only to a verified organization.
func (p *provider) responsesOptions() responses.Options {
	return responses.Options{
		Model: p.cfg.Model, Reasons: p.cfg.Reasons || p.cfg.ReasoningEffort != "", Effort: p.cfg.ReasoningEffort,
		Documents: p.cfg.Documents, NoImages: !p.cfg.Images, Audio: p.cfg.Audio, Limits: true, MaxTokens: p.cfg.MaxTokens, Source: p.source(),
	}
}
