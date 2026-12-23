// provider.go: nothing reaches a model but through the filter
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package redact

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
)

// Provider is next with the secrets of every request hidden: the system
// prompt, the messages with their context and their tools' results, the
// calls' arguments, the tools' descriptions. The request is the caller's
// and stays as it is.
//
// What is no text (a picture, a PDF, a sound) is sent as it is, and so is
// a model's own reasoning, which its provider wants back unchanged.
func (f *Filter) Provider(next agent.Provider) agent.Provider { return &provider{f, next} }

type provider struct {
	f    *Filter
	next agent.Provider
}

func (p *provider) Info() agent.ModelInfo { return p.next.Info() }

func (p *provider) Generate(ctx context.Context, req *agent.Request, sink agent.TextSink) (*agent.Response, error) {
	return p.next.Generate(ctx, p.f.request(req), sink)
}

func (f *Filter) request(req *agent.Request) *agent.Request {
	if req == nil {
		return nil
	}
	out := *req
	out.System, _ = f.Text(req.System)
	out.Messages = make([]agent.Message, len(req.Messages))
	for i, m := range req.Messages {
		out.Messages[i] = f.Message(m)
	}
	out.Tools = slices.Clone(req.Tools)
	for i := range out.Tools {
		out.Tools[i].Description, _ = f.Text(out.Tools[i].Description)
		out.Tools[i].InputSchema = f.json(out.Tools[i].InputSchema)
	}
	if req.Format != nil {
		format := *req.Format
		format.Schema = f.json(format.Schema)
		out.Format = &format
	}
	return &out
}

// Message is m with its secrets hidden; m itself does not change.
func (f *Filter) Message(m agent.Message) agent.Message {
	m.Parts = f.parts(m.Parts)
	m.Calls = slices.Clone(m.Calls)
	for i := range m.Calls {
		m.Calls[i].Input = f.json(m.Calls[i].Input)
	}
	if m.Result != nil {
		r := f.Result(*m.Result)
		m.Result = &r
	}
	return m
}

// Result is r with its secrets hidden.
func (f *Filter) Result(r agent.ToolResult) agent.ToolResult {
	r.Content, _ = f.Text(r.Content)
	r.Images = f.parts(r.Images)
	return r
}

func (f *Filter) parts(list []agent.Part) []agent.Part {
	list = slices.Clone(list)
	for i, p := range list {
		if p.Type == agent.PartReasoning {
			continue
		}
		list[i].Text, _ = f.Text(p.Text)
		list[i].Found = slices.Clone(p.Found)
		for k, page := range p.Found {
			list[i].Found[k].Title, _ = f.Text(page.Title)
			list[i].Found[k].URL, _ = f.Text(page.URL)
		}
	}
	return list
}

// json is raw with its secrets hidden, still JSON: its strings one by one,
// so that a find never takes the signs between two.
func (f *Filter) json(raw json.RawMessage) json.RawMessage {
	if _, found := f.Text(string(raw)); !found {
		return raw
	}
	out := raw
	if json.Valid(raw) {
		out = f.strings(string(raw))
	}
	hid, found := f.Text(string(out))
	if !found {
		return out
	}
	if json.Valid([]byte(hid)) || !json.Valid(raw) {
		return json.RawMessage(hid)
	}
	return f.redactJSONStrings(string(out))
}

// redactJSONStrings replaces every JSON string token whose interior overlaps a
// secret found in raw with a JSON-encoded mark, keeping the JSON valid.
func (f *Filter) redactJSONStrings(raw string) json.RawMessage {
	spans := f.find(raw)
	if len(spans) == 0 {
		return json.RawMessage(raw)
	}
	var b strings.Builder
	last := 0
	for _, tok := range jsonString.FindAllStringIndex(raw, -1) {
		s, e := tok[0], tok[1]
		var hit *Found
		for i := range spans {
			if spans[i].Start < e-1 && spans[i].End > s+1 {
				hit = &spans[i]
				break
			}
		}
		if hit == nil {
			continue
		}
		var val string
		if json.Unmarshal([]byte(raw[s:e]), &val) != nil {
			continue
		}
		var enc bytes.Buffer
		jenc := json.NewEncoder(&enc)
		jenc.SetEscapeHTML(false)
		if jenc.Encode(f.mark(hit.Kind, val)) != nil {
			continue
		}
		b.WriteString(raw[last:s])
		b.WriteString(strings.TrimSpace(enc.String()))
		last = e
	}
	b.WriteString(raw[last:])
	return json.RawMessage(b.String())
}

var jsonString = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)

func (f *Filter) strings(raw string) json.RawMessage {
	return json.RawMessage(jsonString.ReplaceAllStringFunc(raw, func(q string) string {
		var s string
		if json.Unmarshal([]byte(q), &s) != nil {
			return q
		}
		hid, found := f.Text(s)
		if !found {
			return q
		}
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		if e.Encode(hid) != nil {
			return q
		}
		return strings.TrimSpace(b.String())
	}))
}

// Embedder is next with the secrets of the texts hidden.
func (f *Filter) Embedder(next agent.Embedder) agent.Embedder {
	e := &embedder{f, next}
	if q, ok := next.(agent.QueryEmbedder); ok {
		return &queryEmbedder{e, q}
	}
	return e
}

type embedder struct {
	f    *Filter
	next agent.Embedder
}

func (e *embedder) Model() string { return e.next.Model() }

func (e *embedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	return e.next.Embed(ctx, e.f.texts(texts))
}

func (f *Filter) texts(list []string) []string {
	list = slices.Clone(list)
	for i := range list {
		list[i], _ = f.Text(list[i])
	}
	return list
}

type queryEmbedder struct {
	*embedder
	query agent.QueryEmbedder
}

func (e *queryEmbedder) EmbedQuery(ctx context.Context, queries []string) ([][]float32, error) {
	return e.query.EmbedQuery(ctx, e.f.texts(queries))
}
