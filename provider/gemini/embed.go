// embed.go: Gemini's embedding models as an Embedder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/httpcall"
)

// Bounds of embedding: texts in one request (smaller batches keep a
// failure cheap to retry), the reply read back, a vector's length.
const (
	embedBatch    = 64
	maxEmbedReply = 64 << 20
	maxDims       = 16384
)

// embedTimeout bounds one request: embedding is quick, and a stalled
// endpoint must not hold up recall before every turn. A variable for
// tests.
var embedTimeout = 30 * time.Second

type embedder struct {
	*client
}

// NewEmbedder returns a QueryEmbedder for cfg.Model (gemini-embedding-2,
// gemini-embedding-001) on batchEmbedContents: embeddings are not in the
// Interactions API. Queries and stored texts are told apart as each model
// wants: gemini-embedding-001 by its task type, the newer ones (which
// take no task type) by the prefixes Google gives.
func NewEmbedder(cfg Config) (agent.QueryEmbedder, error) {
	c, err := newClient(cfg, "google", DefaultBaseURL)
	if err != nil {
		return nil, err
	}
	return &embedder{c}, nil
}

func (e *embedder) Model() string { return e.cfg.Model }

// Embed implements [agent.Embedder].
func (e *embedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	return e.embedAll(ctx, texts, false)
}

// EmbedQuery implements [agent.QueryEmbedder].
func (e *embedder) EmbedQuery(ctx context.Context, queries []string) ([][]float32, error) {
	return e.embedAll(ctx, queries, true)
}

func (e *embedder) embedAll(ctx context.Context, texts []string, query bool) ([][]float32, error) {
	out := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += embedBatch {
		vectors, err := e.embedBatch(ctx, texts[start:min(start+embedBatch, len(texts))], query)
		if err != nil {
			return nil, err
		}
		out = append(out, vectors...)
	}
	if err := sameLength(out); err != nil {
		return nil, err
	}
	return out, nil
}

type embedRequest struct {
	Model      string       `json:"model"`
	Content    embedContent `json:"content"`
	TaskType   string       `json:"taskType,omitempty"`
	Dimensions int          `json:"outputDimensionality,omitempty"`
}

type embedContent struct {
	Parts []struct {
		Text string `json:"text"`
	} `json:"parts"`
}

// legacyTasks: the model takes a task type (the first Gemini embedding
// model); the others want the task in the text.
func (e *embedder) legacyTasks() bool { return strings.HasSuffix(e.cfg.Model, "-001") }

// request is one text, as the model wants it told.
func (e *embedder) request(text string, query bool) embedRequest {
	r := embedRequest{Model: "models/" + e.cfg.Model, Dimensions: e.cfg.Dimensions}
	switch {
	case e.legacyTasks() && query:
		r.TaskType = "RETRIEVAL_QUERY"
	case e.legacyTasks():
		r.TaskType = "RETRIEVAL_DOCUMENT"
	case query:
		text = "task: search result | query: " + text
	default:
		text = "title: none | text: " + text
	}
	r.Content.Parts = append(r.Content.Parts, struct {
		Text string `json:"text"`
	}{text})
	return r
}

func (e *embedder) embedBatch(ctx context.Context, texts []string, query bool) ([][]float32, error) {
	reqs := make([]embedRequest, len(texts))
	for i, t := range texts {
		reqs[i] = e.request(t, query)
	}
	body, err := json.Marshal(map[string]any{"requests": reqs})
	if err != nil {
		return nil, errors.Wrap(err, agent.ErrProviderInput, "request does not encode")
	}
	ctx, cancel := httpcall.WithTimeout(ctx, embedTimeout)
	defer cancel()
	resp, err := e.post(ctx, "/models/"+e.cfg.Model+":batchEmbedContents", body, nil)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxEmbedReply+1))
	if cerr := httpcall.CloseError(resp); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, httpcall.NetworkError(ctx, err)
	}
	return decodeEmbeddings(data, len(texts))
}

func decodeEmbeddings(data []byte, want int) ([][]float32, error) {
	var reply struct {
		Embeddings []struct {
			Values []float32 `json:"values"`
		} `json:"embeddings"`
	}
	if len(data) > maxEmbedReply || json.Unmarshal(data, &reply) != nil || len(reply.Embeddings) != want {
		return nil, errors.New(agent.ErrEmbed, "the embedding reply is not one vector per text")
	}
	out := make([][]float32, want)
	for i, v := range reply.Embeddings {
		if len(v.Values) == 0 || len(v.Values) > maxDims {
			return nil, errors.New(agent.ErrEmbed, "the embedding reply has a vector of no or too many dimensions")
		}
		out[i] = v.Values
	}
	return out, nil
}

func sameLength(vectors [][]float32) error {
	for _, v := range vectors {
		if len(v) != len(vectors[0]) {
			return errors.New(agent.ErrEmbed, "the embedding reply has vectors of different lengths")
		}
	}
	return nil
}
