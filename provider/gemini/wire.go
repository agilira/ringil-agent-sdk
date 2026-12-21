// wire.go: translation between agent types and the Interactions API
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"encoding/base64"
	"encoding/json"
	"slices"

	agent "github.com/agilira/ringil-agent-sdk"
)

// skipSignature is the API's marker for a tool call that no thought of
// this model's comes before (another model's, after a fallback): without
// a thought step the API refuses the request (400, "Function call is
// missing a thought_signature"); with this one it takes it (02/12).
const skipSignature = "skip_thought_signature_validator"

// Step types of the API.
const (
	stepUser     = "user_input"
	stepOutput   = "model_output"
	stepThought  = "thought"
	stepCall     = "function_call"
	stepResult   = "function_result"
	blockText    = "text"
	blockImage   = "image"
	blockDoc     = "document"
	blockAudio   = "audio"
	blockVideo   = "video"
	reminderOpen = "<system-reminder>\n"
	reminderEnd  = "\n</system-reminder>"
)

type wireRequest struct {
	Model             string          `json:"model"`
	Input             []step          `json:"input"`
	SystemInstruction string          `json:"system_instruction,omitempty"`
	Tools             []any           `json:"tools,omitempty"` // wireTool, or googleSearch
	GenerationConfig  *genConfig      `json:"generation_config,omitempty"`
	ResponseFormat    *responseFormat `json:"response_format,omitempty"`
	// Store is always sent, false: Google keeps nothing of the call.
	Store  bool `json:"store"`
	Stream bool `json:"stream,omitempty"`
}

type genConfig struct {
	MaxOutputTokens   int           `json:"max_output_tokens,omitempty"`
	ThinkingLevel     string        `json:"thinking_level,omitempty"`
	ThinkingSummaries string        `json:"thinking_summaries,omitempty"`
	ToolChoice        string        `json:"tool_choice,omitempty"`
	SpeechConfig      []speechVoice `json:"speech_config,omitempty"`
}

type speechVoice struct {
	Voice string `json:"voice"`
}

type responseFormat struct {
	Type     string          `json:"type"`
	MIMEType string          `json:"mime_type,omitempty"`
	Schema   json.RawMessage `json:"schema,omitempty"`
	// an image's shape and size (ImageMaker)
	AspectRatio string `json:"aspect_ratio,omitempty"`
	ImageSize   string `json:"image_size,omitempty"`
}

type wireTool struct {
	Type        string          `json:"type"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
}

// step is one step of the conversation, of any type: each type uses its
// own fields.
type step struct {
	Type      string          `json:"type"`
	Content   []block         `json:"content,omitempty"`
	Signature string          `json:"signature,omitempty"`
	Summary   []block         `json:"summary,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	CallID    string          `json:"call_id,omitempty"`
	Result    any             `json:"result,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
}

type block struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"`
	MIMEType string `json:"mime_type,omitempty"`
}

var toolChoices = map[agent.ToolChoice]string{
	agent.ToolChoiceAuto: "auto", agent.ToolChoiceNone: "none", agent.ToolChoiceRequired: "any",
}

// request is the API's request for req.
func (p *provider) request(req *agent.Request) wireRequest {
	req = searchFor(p.cfg.Model, req)
	out := wireRequest{
		Model:             p.cfg.Model,
		Input:             p.encodeMessages(fitImagesFor(req.Messages, takes), agent.OwnSearch(req)),
		SystemInstruction: req.System,
		Tools:             encodeTools(agent.SearchTools(req), agent.OwnSearch(req)), // its own search in place of the host's
		Stream:            true,
		GenerationConfig: &genConfig{
			MaxOutputTokens:   cmpInt(req.MaxTokens, p.cfg.MaxTokens),
			ThinkingLevel:     levelFor(p.cfg.Model, p.cfg.Effort),
			ThinkingSummaries: "auto",
			ToolChoice:        toolChoices[req.ToolChoice],
		},
	}
	if req.Format != nil { // structured output: the answer in JSON of the schema
		out.ResponseFormat = &responseFormat{Type: blockText, MIMEType: "application/json", Schema: req.Format.Schema}
	}
	return out
}

func cmpInt(a, b int) int {
	if a > 0 {
		return a
	}
	return b
}

// encodeTools sends each tool's schema as it is; none is an empty object.
func encodeTools(specs []agent.ToolSpec, search bool) []any {
	out := make([]any, 0, len(specs)+1)
	for _, s := range specs {
		params := s.InputSchema
		if len(params) == 0 {
			params = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		out = append(out, wireTool{Type: "function", Name: s.Name, Description: s.Description, Parameters: params})
	}
	if search {
		out = append(out, googleSearch{Type: "google_search"})
	}
	return out
}

// encodeMessages turns the conversation into the API's steps. A tool's
// result names its call's tool, which the API wants: the names come from
// the calls before it.
// A turn kept with its search steps goes back whole only while the search
// is on: else as its parts (audit 03/12, as Claude's).
func (p *provider) encodeMessages(msgs []agent.Message, search bool) []step {
	var out []step
	names := map[string]string{}
	for _, m := range msgs {
		switch m.Role {
		case agent.RoleAssistant:
			for _, c := range m.Calls {
				names[c.ID] = c.Name
			}
			out = append(out, p.encodeAssistant(m, search)...)
		case agent.RoleTool:
			if m.Result != nil {
				out = append(out, toolResult(*m.Result, names[m.Result.CallID]))
			}
		case agent.RoleSystem:
			out = addUser(out, []block{{Type: blockText, Text: reminderOpen + m.ModelText() + reminderEnd}})
		default:
			out = addUser(out, userBlocks(m.Parts))
		}
	}
	return out
}

// addUser adds the user's blocks, to the user's step before when the
// last is one.
func addUser(steps []step, blocks []block) []step {
	if len(blocks) == 0 {
		return steps
	}
	if n := len(steps); n > 0 && steps[n-1].Type == stepUser {
		steps[n-1].Content = append(steps[n-1].Content, blocks...)
		return steps
	}
	return append(steps, step{Type: stepUser, Content: blocks})
}

// userBlocks are text and attachments in their order; one the API does
// not take is named in a note.
func userBlocks(parts []agent.Part) []block {
	out := make([]block, 0, len(parts))
	var unseen agent.Unseen
	for _, part := range parts {
		switch {
		case (part.Type == agent.PartText || part.Type == agent.PartContext) && part.Text != "":
			out = append(out, block{Type: blockText, Text: part.Text})
		case part.Attached() && takes(part):
			out = append(out, media(part))
		default:
			unseen.Add(part)
		}
	}
	if note := agent.UnseenNote(unseen); note != "" {
		out = append(out, block{Type: blockText, Text: note})
	}
	return out
}

// takes says the API takes p: its audio formats are WAV, MP3, AIFF, AAC,
// Ogg and FLAC, never M4A (Vertex's are more) or an unknown MIME.
func takes(p agent.Part) bool {
	return p.Type != agent.PartAudio || (agent.AudioFormat(p.MIME) != "" && p.MIME != "audio/mp4")
}

// media is an attachment as its block: a video's and a sound's MIME as
// the API names it (video/mov, audio/mp3).
func media(part agent.Part) block {
	kind, mime := blockImage, part.MIME
	switch part.Type {
	case agent.PartDocument:
		kind = blockDoc
	case agent.PartVideo:
		kind, mime = blockVideo, agent.ModelVideoMIME(part.MIME)
	case agent.PartAudio:
		kind, mime = blockAudio, agent.ModelAudioMIME(part.MIME)
	}
	return block{Type: kind, MIMEType: mime, Data: base64.StdEncoding.EncodeToString(part.Data)}
}

// toolResult is a tool's result: its text, and its attachments after it;
// one the API does not take is named in a note.
func toolResult(res agent.ToolResult, name string) step {
	out := step{Type: stepResult, CallID: res.CallID, Name: name, IsError: res.IsError, Result: res.Content}
	if len(res.Images) == 0 {
		return out
	}
	blocks := make([]block, 0, len(res.Images)+1)
	if res.Content != "" {
		blocks = append(blocks, block{Type: blockText, Text: res.Content})
	}
	var unseen agent.Unseen
	for _, part := range res.Images {
		if part.Attached() && takes(part) {
			blocks = append(blocks, media(part))
		} else {
			unseen.Add(part)
		}
	}
	if note := agent.UnseenNote(unseen); note != "" {
		blocks = append(blocks, block{Type: blockText, Text: note})
	}
	out.Result = blocks
	return out
}

// encodeAssistant is the turn as the model made it, when this provider
// kept it (a round of tool calls); else its thinking (this model's, from
// the message), its text and its calls. Calls with no thought of this
// model's before them get the marker that skips the check.
func (p *provider) encodeAssistant(m agent.Message, search bool) []step {
	if turn := p.kept(m, search); turn != nil {
		return turn
	}
	var out []step
	for _, r := range m.Reasoning(p.source()) {
		if r.Signature != "" { // a thought goes back with its signature, or not at all
			out = append(out, thoughtStep(r.Signature, r.Text))
		}
	}
	if len(out) == 0 && len(m.Calls) > 0 {
		out = append(out, step{Type: stepThought, Signature: skipSignature})
	}
	if text := m.AnswerText(); text != "" {
		out = append(out, step{Type: stepOutput, Content: []block{{Type: blockText, Text: text}}})
	}
	for _, c := range m.Calls {
		out = append(out, callStep(c))
	}
	return out
}

func thoughtStep(signature, summary string) step {
	s := step{Type: stepThought, Signature: signature}
	if summary != "" {
		s.Summary = []block{{Type: blockText, Text: summary}}
	}
	return s
}

func callStep(c agent.ToolCall) step {
	args := c.Input
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	return step{Type: stepCall, ID: c.ID, Name: c.Name, Arguments: args}
}

// kept is m's turn as this provider kept it, when it can go back whole.
func (p *provider) kept(m agent.Message, search bool) []step {
	if len(m.Calls) == 0 {
		return nil
	}
	if turn := p.rounds.turn(m.Calls[0].ID); sameCalls(turn, m.Calls) && (search || !searched(turn)) {
		return turn
	}
	return nil
}

// searched: turn holds a search step.
func searched(turn []step) bool {
	return slices.ContainsFunc(turn, func(s step) bool { return s.Type == stepSearchCall || s.Type == stepSearchResult })
}

// sameCalls: turn holds exactly calls, in order.
func sameCalls(turn []step, calls []agent.ToolCall) bool {
	if turn == nil {
		return false
	}
	i := 0
	for _, s := range turn {
		if s.Type != stepCall {
			continue
		}
		if i >= len(calls) || s.ID != calls[i].ID {
			return false
		}
		i++
	}
	return i == len(calls)
}
