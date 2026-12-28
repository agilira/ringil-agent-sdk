// wire.go: translation between agent types and the OpenAI wire format
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package openai

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
)

type wireRequest struct {
	Model          string          `json:"model"`
	Messages       []wireMessage   `json:"messages"`
	Tools          []wireTool      `json:"tools,omitempty"`
	ToolChoice     string          `json:"tool_choice,omitempty"`
	MaxTokens      int             `json:"max_tokens,omitempty"`
	MaxCompletion  int             `json:"max_completion_tokens,omitempty"`
	Effort         string          `json:"reasoning_effort,omitempty"`
	Temperature    *float64        `json:"temperature,omitempty"`
	Stream         bool            `json:"stream,omitempty"`
	StreamOptions  *streamOptions  `json:"stream_options,omitempty"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
}

// responseFormat is structured output: the answer in JSON of a schema;
// strict where every field is required, as the API's strict mode wants.
type responseFormat struct {
	Type       string     `json:"type"`
	JSONSchema jsonSchema `json:"json_schema"`
}

type jsonSchema struct {
	Name   string          `json:"name"`
	Schema json.RawMessage `json:"schema"`
	Strict bool            `json:"strict,omitempty"`
}

// withFormatInWords is req with its Format asked in the system prompt, for
// a server without structured output: no message of its own, which would
// break templates that want user and assistant turns in alternation.
func withFormatInWords(req *agent.Request) *agent.Request {
	c := *req
	ask := "Your final answer is one JSON object and nothing else, no prose and no code fence, valid against this JSON Schema:\n" + string(req.Format.Schema)
	if c.System != "" {
		ask = c.System + "\n\n" + ask
	}
	c.System = ask
	return &c
}

// formatOf is req's Format as the API takes it, nil for none.
func formatOf(f *agent.Format) *responseFormat {
	if f == nil {
		return nil
	}
	return &responseFormat{Type: "json_schema", JSONSchema: jsonSchema{Name: f.Name, Schema: f.Schema, Strict: f.Strict}}
}

type streamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type wireMessage struct {
	Role       string         `json:"role"`
	Content    any            `json:"content"` // *string, or []wirePart for a user message with images
	ToolCalls  []wireToolCall `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
	Thinking   string         `json:"reasoning_content,omitempty"`
	Reasoning  string         `json:"reasoning,omitempty"`
}

type wireToolCall struct {
	Index    *int         `json:"index,omitempty"`
	ID       string       `json:"id,omitempty"`
	Type     string       `json:"type,omitempty"`
	Function wireFunction `json:"function"`
}

type wireFunction struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments"`
}

type wireTool struct {
	Type     string      `json:"type"`
	Function wireToolDef `json:"function"`
}

type wireToolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
}

type wireUsage struct {
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
	Cost             float64 `json:"cost"`
	Details          *struct {
		CachedTokens int `json:"cached_tokens"`
		// CacheWriteTokens: the models that charge for writing the
		// cache (GPT-5.6 and later) report it.
		CacheWriteTokens int `json:"cache_write_tokens"`
	} `json:"prompt_tokens_details"`
}

var emptySchema = json.RawMessage(`{"type":"object","properties":{}}`)

func (p *provider) encode(req *agent.Request, stream bool) ([]byte, error) {
	return p.encodeWith(req, stream, p.formatFlag(req).Load())
}

// encodeWith is the request's body; inWords asks the Format's schema in the
// system prompt instead of response_format, for a server without one.
func (p *provider) encodeWith(req *agent.Request, stream, inWords bool) ([]byte, error) {
	format := formatOf(req.Format)
	if inWords && format != nil {
		req = withFormatInWords(req)
		format = nil
	}
	messages := p.encodeMessages(req)
	if p.cfg.CacheMarks {
		markCache(messages)
	}
	wire := wireRequest{
		Model:       p.cfg.Model,
		Messages:    messages,
		Tools:       encodeTools(req.Tools),
		ToolChoice:  string(req.ToolChoice),
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
		Stream:      stream,

		ResponseFormat: format,
	}
	if wire.MaxTokens == 0 {
		wire.MaxTokens = p.cfg.MaxTokens
	}
	if p.cfg.MaxCompletionTokens {
		wire.MaxCompletion, wire.MaxTokens = wire.MaxTokens, 0
	}
	wire.Effort = p.cfg.ReasoningEffort
	if stream {
		wire.StreamOptions = &streamOptions{IncludeUsage: true}
	}
	body, err := json.Marshal(wire)
	if err != nil || len(p.cfg.Extra) == 0 {
		return body, err
	}
	return withExtra(body, p.cfg.Extra, ownFields, req.Format != nil)
}

// withExtra adds the host's own fields to the request body; a field the
// provider sets itself is never replaced. When the request asked a Format,
// Extra["response_format"] is suppressed even during an in-words fallback.
func withExtra(body []byte, extra map[string]any, own map[string]bool, hasFormat bool) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil, err
	}
	for k, v := range extra {
		if _, set := fields[k]; set || own[k] || hasFormat && (k == "response_format" || k == "text") {
			continue
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		fields[k] = raw
	}
	return json.Marshal(fields)
}

// ownFields are the body's fields only the provider writes, set or not.
var ownFields = map[string]bool{"model": true, "messages": true, "tools": true, "tool_choice": true, "stream": true,
	"stream_options": true, "max_tokens": true, "max_completion_tokens": true}

// maxAttached bounds the raw bytes of attachments sent in one chat request
// (22 MiB raw ≈ 29 MiB base64, leaving room for text and JSON framing).
const maxAttached = 22 << 20

// thought is a reply's reasoning, by either of the names servers give it:
// DeepSeek's reasoning_content, OpenRouter's and vLLM's reasoning. Left
// unread, a model called back after a tool had forgotten what it thought
// and thought it all again (24/12).
type thought struct {
	Thinking  *string         `json:"reasoning_content"`
	Reasoning json.RawMessage `json:"reasoning"`
}

// asReasoning is the Signature of a thought that came named reasoning: it
// goes back by the name it had, the other refused by some servers (Groq,
// Cerebras; audit 24/12).
const asReasoning = "reasoning"

// said is the reasoning, once when a server sends it under both names, and
// its Signature; "" for none, and for one that is no text.
func (t thought) said() (text, signature string) {
	if t.Thinking != nil && *t.Thinking != "" {
		return *t.Thinking, ""
	}
	if json.Unmarshal(t.Reasoning, &text) != nil {
		return "", ""
	}
	return text, asReasoning
}

// encodeMessages is the conversation in the API's messages. The model's
// reasoning goes back to it only within the current round of tool calls,
// and only to the model that made it: that is what servers that send it
// want (DeepSeek's thinking mode with tools), and others refuse it after.
func (p *provider) encodeMessages(req *agent.Request) []wireMessage {
	can := p.reads()
	msgs := agent.FitBytes(req.Messages, maxAttached, can.takes)
	out := make([]wireMessage, 0, len(msgs)+1)
	if req.System != "" {
		out = append(out, wireMessage{Role: "system", Content: text(req.System)})
	}
	round := currentRound(msgs)
	var pending []agent.Part // images of the tool results just sent
	for i, msg := range msgs {
		if msg.Role != agent.RoleTool && len(pending) > 0 {
			out, pending = append(out, p.toolImages(pending)), nil
		}
		out = append(out, p.encodeTurn(msg, i >= round))
		if msg.Role == agent.RoleTool && msg.Result != nil {
			pending = append(pending, msg.Result.Images...)
		}
	}
	if len(pending) > 0 {
		out = append(out, p.toolImages(pending))
	}
	return out
}

// encodeTurn is msg; in the current round, an assistant message carries
// its reasoning back.
func (p *provider) encodeTurn(msg agent.Message, inRound bool) wireMessage {
	wire := encodeMessage(msg, p.reads())
	if inRound && msg.Role == agent.RoleAssistant {
		parts := msg.Reasoning(p.source())
		if len(parts) > 0 && parts[0].Signature == asReasoning {
			wire.Reasoning = joinReasoning(parts)
		} else {
			wire.Thinking = joinReasoning(parts)
		}
	}
	return wire
}

// toolImages is the images and documents tool results returned, as a
// user message after them: the API's tool messages carry text only. What
// the model cannot read is named, not sent (the tools sent it, not the
// user: audit 21/11).
func (p *provider) toolImages(parts []agent.Part) wireMessage {
	return encodeUser(agent.UserMessage("[What the tool results above returned.]", parts...), p.reads())
}

// reads is what the model reads beside text.
func (p *provider) reads() reads {
	return reads{images: p.cfg.Images, documents: p.cfg.Documents, videos: p.cfg.Videos, audio: p.cfg.Audio}
}

// reads is what a model reads beside text: audio, the formats of the
// sounds it hears.
type reads struct {
	images, documents, videos bool
	audio                     []string
}

// currentRound is where the current round of tool calls starts: after the
// last message the user wrote.
func currentRound(msgs []agent.Message) int {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == agent.RoleUser {
			return i + 1
		}
	}
	return 0
}

func joinReasoning(parts []agent.Part) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

func text(s string) *string { return &s }

func encodeMessage(msg agent.Message, can reads) wireMessage {
	switch msg.Role {
	case agent.RoleTool:
		return encodeResult(msg.Result)
	case agent.RoleAssistant:
		return encodeAssistant(msg)
	case agent.RoleUser:
		return encodeUser(msg, can)
	case agent.RoleSystem:
		// Many servers' chat templates take a system message only first:
		// the host's note goes as a marked user message, which every one
		// takes.
		return wireMessage{Role: "user", Content: text("<system-reminder>\n" + msg.ModelText() + "\n</system-reminder>")}
	default:
		return wireMessage{Role: string(msg.Role), Content: text(msg.ModelText())}
	}
}

type wirePart struct {
	Type     string   `json:"type"`
	Text     string   `json:"text,omitempty"`
	ImageURL *wireURL `json:"image_url,omitempty"`
	VideoURL *wireURL `json:"video_url,omitempty"`
	// InputAudio is a sound: its bytes in base64 and its format's word.
	InputAudio *wireAudio `json:"input_audio,omitempty"`
	File       *wireFile  `json:"file,omitempty"`
	Cache      *cacheMark `json:"cache_control,omitempty"`
}

// cacheMark says the prompt up to its part is to be kept in the cache.
type cacheMark struct {
	Type string `json:"type"`
}

// markCache marks the system prompt and the last message that is the
// user's or a tool's: the next request, longer, finds what comes before.
func markCache(messages []wireMessage) {
	if len(messages) > 0 && messages[0].Role == "system" {
		markMessage(&messages[0])
	}
	for i := len(messages) - 1; i >= 0; i-- {
		if m := &messages[i]; m.Role != "assistant" && m.Role != "system" && markMessage(m) {
			return
		}
	}
}

// markMessage marks m's last text; false when it has none.
func markMessage(m *wireMessage) bool {
	mark := &cacheMark{Type: "ephemeral"}
	switch c := m.Content.(type) {
	case *string:
		if c == nil || *c == "" {
			return false
		}
		m.Content = []wirePart{{Type: "text", Text: *c, Cache: mark}}
		return true
	case []wirePart:
		for i := len(c) - 1; i >= 0; i-- {
			if c[i].Type == "text" && c[i].Text != "" {
				c[i].Cache = mark
				return true
			}
		}
	}
	return false
}

// wireFile is a PDF sent inline, as OpenAI's Chat Completions take it.
type wireFile struct {
	Filename string `json:"filename"`
	FileData string `json:"file_data"`
}

type wireURL struct {
	URL string `json:"url"`
}

type wireAudio struct {
	Data   string `json:"data"`
	Format string `json:"format"`
}

// encodeUser sends a user message's images, in order with its text, as
// data URLs; to a model configured without images, a note in their place.
func encodeUser(msg agent.Message, can reads) wireMessage {
	if msg.Images() == 0 {
		return wireMessage{Role: "user", Content: text(msg.ModelText())}
	}
	parts := make([]wirePart, 0, len(msg.Parts))
	var unseen agent.Unseen
	for _, p := range msg.Parts {
		if w, ok := can.part(p); ok {
			parts = append(parts, w)
		} else {
			unseen.Add(p)
		}
	}
	if note := agent.UnseenNote(unseen); note != "" {
		parts = append(parts, wirePart{Type: "text", Text: note})
	}
	if unseen.Total() == msg.Images() { // nothing but text: as a string, for any server
		return wireMessage{Role: "user", Content: text(joinText(parts))}
	}
	return wireMessage{Role: "user", Content: parts}
}

// joinText is the text of parts, a line each.
func joinText(parts []wirePart) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String())
}

// part is p on the wire, or false when the model does not read it.
func (can reads) part(p agent.Part) (wirePart, bool) {
	if p.Type == agent.PartText || p.Type == agent.PartContext {
		return wirePart{Type: "text", Text: p.Text}, true
	}
	return can.attached(p)
}

// takes says the model takes attachment p: what reads says, a sound of a
// format it hears.
func (can reads) takes(p agent.Part) bool {
	switch p.Type {
	case agent.PartImage:
		return can.images
	case agent.PartDocument:
		return can.documents
	case agent.PartVideo:
		return can.videos
	case agent.PartAudio:
		f := agent.AudioFormat(p.MIME)
		return f != "" && slices.Contains(can.audio, f)
	}
	return false
}

// attached is an attachment on the wire, or false when the model does not
// take it.
func (can reads) attached(p agent.Part) (wirePart, bool) {
	if !can.takes(p) {
		return wirePart{}, false
	}
	data := base64.StdEncoding.EncodeToString(p.Data)
	switch p.Type {
	case agent.PartImage:
		return wirePart{Type: "image_url", ImageURL: &wireURL{URL: "data:" + p.MIME + ";base64," + data}}, true
	case agent.PartDocument:
		return wirePart{Type: "file", File: &wireFile{Filename: "document.pdf", FileData: "data:application/pdf;base64," + data}}, true
	case agent.PartVideo:
		return wirePart{Type: "video_url", VideoURL: &wireURL{URL: "data:" + agent.ModelVideoMIME(p.MIME) + ";base64," + data}}, true
	}
	return wirePart{Type: "input_audio", InputAudio: &wireAudio{Data: data, Format: agent.AudioFormat(p.MIME)}}, true
}

func encodeResult(result *agent.ToolResult) wireMessage {
	if result == nil {
		return wireMessage{Role: "tool", Content: text("")}
	}
	return wireMessage{Role: "tool", Content: text(result.Content), ToolCallID: result.CallID}
}

// encodeAssistant: its content is always a string, empty beside tool
// calls alone: null is OpenAI's, but stricter schemas refuse it
// (Cloudflare's Workers AI answered 400, 02/12).
func encodeAssistant(msg agent.Message) wireMessage {
	wire := wireMessage{Role: "assistant", Content: text(msg.AnswerText())}
	for _, call := range msg.Calls {
		args := string(call.Input)
		if args == "" {
			args = "{}"
		}
		wire.ToolCalls = append(wire.ToolCalls, wireToolCall{
			ID: call.ID, Type: "function", Function: wireFunction{Name: call.Name, Arguments: args},
		})
	}
	return wire
}

func encodeTools(specs []agent.ToolSpec) []wireTool {
	out := make([]wireTool, 0, len(specs))
	for _, spec := range specs {
		schema := spec.InputSchema
		if len(schema) == 0 {
			schema = emptySchema
		}
		out = append(out, wireTool{Type: "function", Function: wireToolDef{
			Name: spec.Name, Description: spec.Description, Parameters: schema,
		}})
	}
	return out
}

// decodeCall turns the model's raw arguments into an agent tool call. Models
// served by small runtimes regularly emit broken JSON; that is the model's
// mistake to correct, so it becomes BadInput rather than a failed call.
func decodeCall(id, name, args string) agent.ToolCall {
	if id == "" {
		id = "call_" + rand.Text()
	}
	call := agent.ToolCall{ID: id, Name: name, Input: json.RawMessage(args)}
	if args == "" {
		call.Input = json.RawMessage("{}")
	} else if !json.Valid(call.Input) {
		call.Input, call.BadInput = json.RawMessage("{}"), true
	}
	return call
}

func decodeUsage(u *wireUsage) agent.Usage {
	if u == nil {
		return agent.Usage{}
	}
	usage := agent.Usage{Input: max(u.PromptTokens, 0), Output: max(u.CompletionTokens, 0), Cost: u.Cost}
	if u.Details != nil {
		usage.CacheRead = max(u.Details.CachedTokens, 0)
		usage.CacheWrite = max(u.Details.CacheWriteTokens, 0)
	}
	return usage
}

func decodeStop(finish string, calls int) agent.StopReason {
	if calls > 0 {
		return agent.StopToolUse
	}
	switch finish {
	case "length":
		return agent.StopMaxTokens
	case "content_filter":
		return agent.StopFiltered
	default:
		return agent.StopEnd
	}
}

// assistant is the model's message: its reasoning first (thought.said),
// then its text.
func assistant(reasoning, signature, body string, calls []agent.ToolCall) agent.Message {
	msg := agent.Message{Role: agent.RoleAssistant, Calls: calls}
	if reasoning != "" {
		msg.Parts = append(msg.Parts, agent.Part{Type: agent.PartReasoning, Text: reasoning, Signature: signature})
	}
	if body != "" {
		msg.Parts = append(msg.Parts, agent.Part{Type: agent.PartText, Text: body})
	}
	return msg
}

// source marks the reasoning this provider's model made.
func (p *provider) source() string { return "openai:" + p.cfg.Model }

// stamp marks m's reasoning as this model's.
func (p *provider) stamp(m *agent.Message) {
	for i := range m.Parts {
		if m.Parts[i].Type == agent.PartReasoning {
			m.Parts[i].Source = p.source()
		}
	}
}
