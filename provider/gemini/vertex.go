// vertex.go: Gemini models on Vertex AI, with an API key
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"context"
	"encoding/json"
	stderrors "errors"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/httpcall"
)

// DefaultVertexURL is Vertex AI's global address, the one an API key
// reaches (express mode: no project or region in the path).
const DefaultVertexURL = "https://aiplatform.googleapis.com/v1"

// vertex talks to one Gemini model on Vertex AI. With an API key Vertex
// answers generateContent alone: its Interactions API and its list of
// models want a Google account (measured 02/12), so this provider speaks
// generateContent, streamed. Thinking comes back as signatures on the
// model's parts, which go back with its turn.
type vertex struct {
	*client
	rounds *rounds[part]
}

var _ agent.Provider = (*vertex)(nil)

// NewVertex validates cfg and returns a provider for a Gemini model on
// Vertex AI; an empty BaseURL is DefaultVertexURL.
func NewVertex(cfg Config) (agent.Provider, error) {
	c, err := newClient(cfg, "vertex", DefaultVertexURL)
	if err != nil {
		return nil, err
	}
	return &vertex{client: c, rounds: newRounds[part]()}, nil
}

// Info implements [agent.Provider].
func (v *vertex) Info() agent.ModelInfo {
	return agent.ModelInfo{Name: v.cfg.Model, ContextWindow: v.cfg.ContextWindow, OwnSearch: OwnSearch(v.cfg.Model)}
}

// modelPath is the model's address under the base, for method.
func (v *vertex) modelPath(method string) string {
	return "/publishers/google/models/" + v.cfg.Model + ":" + method
}

// Generate implements [agent.Provider]. The call always streams; a
// non-nil sink gets the text as it comes.
func (v *vertex) Generate(ctx context.Context, req *agent.Request, sink agent.TextSink) (*agent.Response, error) {
	if req == nil {
		return nil, errors.New(agent.ErrProviderInput, "nil request")
	}
	body, err := json.Marshal(v.request(req))
	if err != nil {
		return nil, errors.Wrap(err, agent.ErrProviderInput, "request does not encode")
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	resp, err := v.post(ctx, v.modelPath("streamGenerateContent")+"?alt=sse", body, cancel)
	if err != nil {
		return httpcall.Finish(ctx, nil, err)
	}
	reader := httpcall.NewStallReader(resp.Body, v.stall, cancel)
	s := newVertexStream(sink, v.source())
	err = s.read(reader)
	reader.Stop()
	if closeErr := resp.Body.Close(); closeErr != nil {
		err = httpcall.WithSecondary(err, httpcall.Interrupted(closeErr))
	}
	var se sinkError
	if stderrors.As(err, &se) {
		return nil, se.err
	}
	if err != nil {
		return httpcall.Finish(ctx, nil, err)
	}
	out, turn, err := s.result()
	if err != nil {
		return nil, err
	}
	if calls := out.Message.Calls; len(calls) > 0 {
		v.rounds.keep(calls[0].ID, turn)
	}
	return out, nil
}

// CheckVertex asks Vertex to count the tokens of a word with model, which
// costs nothing: nil when the key reaches the model; ErrProviderAuth for
// a key refused, ErrProviderNotFound for a model the project does not
// have. Vertex lists no models to an API key, so this is its check.
func CheckVertex(ctx context.Context, cfg Config) error {
	c, err := newClient(cfg, "vertex", DefaultVertexURL)
	if err != nil {
		return err
	}
	v := &vertex{client: c}
	body := []byte(`{"contents":[{"role":"user","parts":[{"text":"ok"}]}]}`)
	resp, err := v.post(ctx, v.modelPath("countTokens"), body, nil)
	if err != nil {
		return err
	}
	return httpcall.CloseError(resp)
}
