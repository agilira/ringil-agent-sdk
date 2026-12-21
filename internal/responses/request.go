// request.go: a request in the Responses API's shape
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package responses is OpenAI's Responses API on the wire: the request a
// provider sends and the stream it reads back. ChatGPT's subscription
// backend and OpenAI's own API speak it; each provider keeps its own
// sign-in, address and errors.
//
// Nothing is stored at OpenAI (store: false): a reasoning model's
// thinking comes back encrypted and is sent back with the conversation.
package responses

import (
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"slices"

	agent "github.com/agilira/ringil-agent-sdk"
)

// Options are what differs between the APIs that speak Responses.
type Options struct {
	// Model is sent with every request.
	Model string
	// Reasons: the model reasons; its thinking is asked encrypted and
	// sent back on the next turns. A model that does not reason refuses
	// the reasoning fields.
	Reasons bool
	// Effort is the thinking's level (minimal, low, medium, high, xhigh);
	// empty leaves the model's default. Only with Reasons.
	Effort string
	// Summary asks a summary of the thinking (the thinking itself stays
	// encrypted). Only with Reasons.
	Summary bool
	// Documents sends PDFs as files; without it they are named, not sent.
	Documents bool
	// NoImages: the model does not see images; they are named, not sent.
	NoImages bool
	// Audio are the formats of the sounds the model hears ("wav", "mp3":
	// [agent.AudioFormat]), sent as input_audio with a data URL (OpenAI:
	// GPT-6.3 Astra only, 21/12); a sound of another format, or any
	// without Audio, is named, not sent.
	Audio []string
	// Limits: the API takes an output limit (max_output_tokens) and, for
	// a model that does not reason, a temperature: OpenAI's API does, the
	// subscription's backend refuses both.
	Limits bool
	// MaxTokens bounds the answer when the request sets none; zero sends
	// none. Only with Limits.
	MaxTokens int
	// Source marks the reasoning this model made: only its own goes back.
	Source string
	// OwnSearch: the API searches the web itself (the subscription's
	// backend): with Request.WebSearch its search replaces the host's.
	// Without it the host's search tool goes as any tool.
	OwnSearch bool
}

type wireRequest struct {
	Model             string         `json:"model"`
	Instructions      string         `json:"instructions,omitempty"`
	Input             []wireItem     `json:"input"`
	Tools             []any          `json:"tools,omitempty"` // wireTool, or webSearchTool
	ToolChoice        string         `json:"tool_choice"`
	ParallelToolCalls bool           `json:"parallel_tool_calls"`
	Reasoning         *wireReasoning `json:"reasoning,omitempty"`
	Store             bool           `json:"store"`
	Stream            bool           `json:"stream"`
	Include           []string       `json:"include,omitempty"`
	PromptCacheKey    string         `json:"prompt_cache_key,omitempty"`
	MaxOutputTokens   int            `json:"max_output_tokens,omitempty"`
	Temperature       *float64       `json:"temperature,omitempty"`
	Text              *wireText      `json:"text,omitempty"`
}

// wireText is structured output in the Responses API: the answer in JSON
// of a schema, strict where every field is required.
type wireText struct {
	Format wireFormat `json:"format"`
}

type wireFormat struct {
	Type   string          `json:"type"`
	Name   string          `json:"name"`
	Schema json.RawMessage `json:"schema"`
	Strict bool            `json:"strict,omitempty"`
}

type wireReasoning struct {
	Effort  string `json:"effort,omitempty"`
	Summary string `json:"summary,omitempty"`
}

type wireTool struct {
	Type        string          `json:"type"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
	Strict      bool            `json:"strict"`
}

// wireItem is one input item: a message, a call, its output, or
// reasoning; the fields of the others stay empty.
type wireItem struct {
	Type    string        `json:"type"`
	Role    string        `json:"role,omitempty"`
	Content []wireContent `json:"content,omitempty"`
	// function_call and function_call_output
	CallID    string          `json:"call_id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Arguments string          `json:"arguments,omitempty"`
	Output    json.RawMessage `json:"output,omitempty"` // a string or content, "" included
	// reasoning, sent back without its id: nothing is stored at OpenAI
	Summary          *[]wireSummary `json:"summary,omitempty"`
	EncryptedContent string         `json:"encrypted_content,omitempty"`
}

type wireContent struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	ImageURL string `json:"image_url,omitempty"`
	AudioURL string `json:"audio_url,omitempty"`
	Filename string `json:"filename,omitempty"`
	FileData string `json:"file_data,omitempty"`
}

type wireSummary struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// maxAttached bounds the raw bytes of attachments sent in one Responses request
// (22 MiB raw ≈ 29 MiB base64, leaving room for text and JSON framing).
const maxAttached = 22 << 20

// Encode is req as a streamed Responses request.
func Encode(req *agent.Request, o Options) ([]byte, error) {
	msgs := agent.FitBytes(req.Messages, maxAttached, o.takes)
	w := wireRequest{
		Model: o.Model, Instructions: req.System, Input: o.items(msgs),
		ToolChoice: "auto", ParallelToolCalls: true, Store: false, Stream: true,
		PromptCacheKey: CacheKey(req),
	}
	o.limits(&w, req)
	if o.Reasons {
		w.Include = []string{"reasoning.encrypted_content"}
		w.Reasoning = &wireReasoning{Effort: o.Effort}
		if o.Summary {
			w.Reasoning.Summary = "auto"
		}
	}
	if req.ToolChoice != "" {
		w.ToolChoice = string(req.ToolChoice)
	}
	if f := req.Format; f != nil {
		w.Text = &wireText{Format: wireFormat{Type: "json_schema", Name: f.Name, Schema: f.Schema, Strict: f.Strict}}
	}
	w.Tools = o.tools(req)
	return json.Marshal(w)
}

// limits sets the output limit and the temperature where the API takes
// them; a reasoning model takes no temperature.
func (o Options) limits(w *wireRequest, req *agent.Request) {
	if !o.Limits {
		return
	}
	w.MaxOutputTokens = cmp.Or(req.MaxTokens, o.MaxTokens)
	if !o.Reasons {
		w.Temperature = req.Temperature
	}
}

// tools are req's tools; with the API's own search, it replaces the
// host's.
func (o Options) tools(req *agent.Request) []any {
	specs := req.Tools
	if o.OwnSearch {
		specs = agent.SearchTools(req)
	}
	var out []any
	for _, t := range specs {
		schema := t.InputSchema
		if len(schema) == 0 {
			schema = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		out = append(out, wireTool{Type: "function", Name: t.Name, Description: t.Description, Parameters: schema})
	}
	if o.OwnSearch && agent.OwnSearch(req) {
		out = append(out, webSearchTool{Type: "web_search", Live: true})
	}
	return out
}

// CacheKey names the conversation for OpenAI's prompt cache, as Codex
// does with its conversation's id: the same system prompt and first
// message are the same conversation, turn after turn, so its cached
// prefix is reused (a subscription's quota counts what is not cached).
// A hash: nothing of the text itself.
func CacheKey(req *agent.Request) string {
	h := sha256.New()
	h.Write([]byte(req.System))
	h.Write([]byte{0})
	if len(req.Messages) > 0 {
		h.Write([]byte(req.Messages[0].ModelText()))
	}
	return "ringil-" + hex.EncodeToString(h.Sum(nil)[:16])
}

// items is the conversation as input items. The host's mid-conversation
// instructions go as developer messages, which the Responses API has for
// them.
func (o Options) items(msgs []agent.Message) []wireItem {
	out := make([]wireItem, 0, len(msgs))
	for _, m := range msgs {
		switch m.Role {
		case agent.RoleUser:
			out = append(out, wireItem{Type: "message", Role: "user", Content: o.userContent(m.ModelText(), m.Parts)})
		case agent.RoleSystem:
			out = append(out, wireItem{Type: "message", Role: "developer", Content: []wireContent{{Type: "input_text", Text: m.ModelText()}}})
		case agent.RoleAssistant:
			out = append(out, o.assistantItems(m)...)
		case agent.RoleTool:
			if m.Result != nil {
				out = append(out, wireItem{Type: "function_call_output", CallID: m.Result.CallID, Output: o.ToolOutput(*m.Result)})
			}
		}
	}
	return out
}

func (o Options) userContent(text string, parts []agent.Part) []wireContent {
	var c []wireContent
	if text != "" {
		c = append(c, wireContent{Type: "input_text", Text: text})
	}
	var unseen agent.Unseen
	for _, part := range parts {
		if sent, ok := o.part(part); ok {
			c = append(c, sent)
		} else {
			unseen.Add(part) // the Responses API takes no video
		}
	}
	if note := agent.UnseenNote(unseen); note != "" {
		c = append(c, wireContent{Type: "input_text", Text: note})
	}
	if len(c) == 0 {
		c = append(c, wireContent{Type: "input_text", Text: ""})
	}
	return c
}

// takes says the model takes attachment p: an image but with NoImages, a
// PDF with Documents, a sound of a format in Audio.
func (o Options) takes(p agent.Part) bool {
	switch p.Type {
	case agent.PartImage:
		return !o.NoImages
	case agent.PartDocument:
		return o.Documents
	case agent.PartAudio:
		f := agent.AudioFormat(p.MIME)
		return f != "" && slices.Contains(o.Audio, f)
	}
	return false
}

// part is an image, a PDF or a sound as content, or false when the model
// does not take it (or it is none of them).
func (o Options) part(p agent.Part) (wireContent, bool) {
	if !o.takes(p) {
		return wireContent{}, false
	}
	switch p.Type {
	case agent.PartImage:
		return image(p), true
	case agent.PartDocument:
		return document(p), true
	}
	return wireContent{Type: "input_audio", AudioURL: dataURL(p)}, true
}

func image(part agent.Part) wireContent {
	return wireContent{Type: "input_image", ImageURL: dataURL(part)}
}

func dataURL(part agent.Part) string {
	return "data:" + part.MIME + ";base64," + base64.StdEncoding.EncodeToString(part.Data)
}

func document(part agent.Part) wireContent {
	return wireContent{Type: "input_file", Filename: "document.pdf", FileData: "data:application/pdf;base64," + base64.StdEncoding.EncodeToString(part.Data)}
}

// assistantItems are the model's turn: its reasoning (this model's only,
// encrypted, as it gave it), its text, its calls.
func (o Options) assistantItems(m agent.Message) []wireItem {
	var out []wireItem
	for _, r := range m.Reasoning(o.Source) {
		if r.Signature == "" || !o.Reasons {
			continue
		}
		summary := []wireSummary{}
		if r.Text != "" {
			summary = append(summary, wireSummary{Type: "summary_text", Text: r.Text})
		}
		out = append(out, wireItem{Type: "reasoning", Summary: &summary, EncryptedContent: r.Signature})
	}
	if text := m.AnswerText(); text != "" {
		out = append(out, wireItem{Type: "message", Role: "assistant", Content: []wireContent{{Type: "output_text", Text: text}}})
	}
	for _, call := range m.Calls {
		args := string(call.Input)
		if args == "" {
			args = "{}"
		}
		out = append(out, wireItem{Type: "function_call", CallID: call.ID, Name: call.Name, Arguments: args})
	}
	return out
}

// ToolOutput is a tool's result: text, or text and images as content.
func (o Options) ToolOutput(r agent.ToolResult) json.RawMessage {
	text := r.Content
	if r.IsError && text == "" {
		text = "error"
	}
	var v any = text
	if len(r.Images) > 0 {
		v = o.userContent(text, r.Images)
	}
	data, _ := json.Marshal(v) // strings and content always encode
	return data
}
