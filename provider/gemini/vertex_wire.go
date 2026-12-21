// vertex_wire.go: translation between agent types and generateContent
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"encoding/base64"
	"encoding/json"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
)

// The roles of generateContent: the model's turns and everything else,
// tool results included.
const (
	roleUser  = "user"
	roleModel = "model"
)

type vertexRequest struct {
	Contents          []content       `json:"contents"`
	SystemInstruction *content        `json:"systemInstruction,omitempty"`
	Tools             []vertexTools   `json:"tools,omitempty"`
	ToolConfig        *toolConfig     `json:"toolConfig,omitempty"`
	GenerationConfig  vertexGenConfig `json:"generationConfig"`
}

type content struct {
	Role  string `json:"role,omitempty"`
	Parts []part `json:"parts"`
}

// part is one part of a turn, of any kind: each kind uses its own field.
// A thought carries Thought; the model's signature rides on the part it
// came with.
type part struct {
	Text             string        `json:"text,omitempty"`
	Thought          bool          `json:"thought,omitempty"`
	ThoughtSignature string        `json:"thoughtSignature,omitempty"`
	InlineData       *inlineData   `json:"inlineData,omitempty"`
	FunctionCall     *functionCall `json:"functionCall,omitempty"`
	FunctionResponse *functionResp `json:"functionResponse,omitempty"`
}

// MarshalJSON sends a part with no call, result or data as text, even
// empty: a part that carries a signature alone must still have its data
// field, which the API wants ({"text": "", "thoughtSignature": …}).
func (p part) MarshalJSON() ([]byte, error) {
	type plain part
	if p.FunctionCall != nil || p.FunctionResponse != nil || p.InlineData != nil || p.Text != "" {
		return json.Marshal(plain(p))
	}
	return json.Marshal(struct {
		Text string `json:"text"`
		plain
	}{"", plain(p)})
}

type inlineData struct {
	MIMEType string `json:"mimeType"`
	Data     string `json:"data"`
}

type functionCall struct {
	ID   string          `json:"id,omitempty"`
	Name string          `json:"name"`
	Args json.RawMessage `json:"args,omitempty"`
}

type functionResp struct {
	ID       string         `json:"id,omitempty"`
	Name     string         `json:"name"`
	Response map[string]any `json:"response"`
}

type vertexTools struct {
	FunctionDeclarations []functionDecl `json:"functionDeclarations,omitempty"`
	GoogleSearch         *struct{}      `json:"googleSearch,omitempty"`
}

type functionDecl struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parametersJsonSchema"`
}

type toolConfig struct {
	FunctionCalling struct {
		Mode string `json:"mode"`
	} `json:"functionCallingConfig"`
}

type vertexGenConfig struct {
	MaxOutputTokens    int             `json:"maxOutputTokens,omitempty"`
	ThinkingConfig     *thinkingConfig `json:"thinkingConfig,omitempty"`
	ResponseMIMEType   string          `json:"responseMimeType,omitempty"`
	ResponseJSONSchema json.RawMessage `json:"responseJsonSchema,omitempty"`
}

type thinkingConfig struct {
	IncludeThoughts bool   `json:"includeThoughts"`
	ThinkingLevel   string `json:"thinkingLevel,omitempty"`
}

// vertexThinkingLevels maps Config.Effort to Vertex's enum (which stops at HIGH).
var vertexThinkingLevels = map[string]string{
	"minimal": "MINIMAL", "low": "LOW", "medium": "MEDIUM", "high": "HIGH", "xhigh": "HIGH",
}

// levelFor is effort for model: "" for the models before Gemini 3, which
// take a thinking budget, not a level (one sent is refused).
func levelFor(model, effort string) string {
	m := strings.ToLower(model)
	if strings.HasPrefix(m, "gemini-1") || strings.HasPrefix(m, "gemini-2") {
		return ""
	}
	return effort
}

func legacyNoThinking(model string) bool {
	m := strings.ToLower(model)
	return (strings.HasPrefix(m, "gemini-1.5-") || strings.HasPrefix(m, "gemini-2.0-")) && !strings.Contains(m, "thinking")
}

var vertexModes = map[agent.ToolChoice]string{
	agent.ToolChoiceAuto: "AUTO", agent.ToolChoiceNone: "NONE", agent.ToolChoiceRequired: "ANY",
}

// request is generateContent's request for req.
func (v *vertex) request(req *agent.Request) vertexRequest {
	req = searchFor(v.cfg.Model, req)
	out := vertexRequest{
		Contents: v.encodeContents(fitImagesFor(req.Messages, vertexTakes)),
		GenerationConfig: vertexGenConfig{
			MaxOutputTokens: cmpInt(req.MaxTokens, v.cfg.MaxTokens),
		},
	}
	if !legacyNoThinking(v.cfg.Model) {
		out.GenerationConfig.ThinkingConfig = &thinkingConfig{
			IncludeThoughts: true,
			ThinkingLevel:   vertexThinkingLevels[levelFor(v.cfg.Model, v.cfg.Effort)],
		}
	}
	if req.System != "" {
		out.SystemInstruction = &content{Parts: []part{{Text: req.System}}}
	}
	out.Tools = vertexToolsOf(req)
	// a mode for the functions, only with functions (Google's search
	// alone takes none, audit 03/12)
	if mode := vertexModes[req.ToolChoice]; mode != "" && len(out.Tools) > 0 && out.Tools[0].GoogleSearch == nil {
		out.ToolConfig = &toolConfig{}
		out.ToolConfig.FunctionCalling.Mode = mode
	}
	if req.Format != nil { // structured output: the answer in JSON of the schema
		out.GenerationConfig.ResponseMIMEType = "application/json"
		out.GenerationConfig.ResponseJSONSchema = req.Format.Schema
	}
	return out
}

// encodeContents turns the conversation into turns: the model's, and the
// user's, where consecutive messages that are not the model's (the
// user's, the tools' results, the reminders) go in one turn, as the API
// wants the results of one turn's calls together.
func (v *vertex) encodeContents(msgs []agent.Message) []content {
	var out []content
	names := map[string]string{}
	for _, m := range msgs {
		switch m.Role {
		case agent.RoleAssistant:
			for _, c := range m.Calls {
				names[c.ID] = c.Name
			}
			if parts := v.encodeModel(m); len(parts) > 0 {
				out = append(out, content{Role: roleModel, Parts: parts})
			}
		case agent.RoleTool:
			if m.Result != nil {
				out = addUserParts(out, resultParts(*m.Result, names[m.Result.CallID]))
			}
		case agent.RoleSystem:
			out = addUserParts(out, []part{{Text: reminderOpen + m.ModelText() + reminderEnd}})
		default:
			out = addUserParts(out, userParts(m.Parts))
		}
	}
	return out
}

func addUserParts(turns []content, parts []part) []content {
	if len(parts) == 0 {
		return turns
	}
	if n := len(turns); n > 0 && turns[n-1].Role == roleUser {
		turns[n-1].Parts = append(turns[n-1].Parts, parts...)
		return turns
	}
	return append(turns, content{Role: roleUser, Parts: parts})
}

// vertexTakes says Vertex takes p: every known sound format, M4A too,
// never an unknown MIME.
func vertexTakes(p agent.Part) bool {
	return p.Type != agent.PartAudio || agent.AudioFormat(p.MIME) != ""
}

// userParts are text and attachments in their order: Vertex takes every
// known sound a message holds, M4A too; anything else is named in a note.
func userParts(parts []agent.Part) []part {
	out := make([]part, 0, len(parts))
	var unseen agent.Unseen
	for _, p := range parts {
		switch {
		case (p.Type == agent.PartText || p.Type == agent.PartContext) && p.Text != "":
			out = append(out, part{Text: p.Text})
		case p.Attached() && vertexTakes(p):
			out = append(out, inline(p))
		default:
			unseen.Add(p)
		}
	}
	if note := agent.UnseenNote(unseen); note != "" {
		out = append(out, part{Text: note})
	}
	return out
}

// inline is an attachment as inline data: a video's and a sound's MIME
// as the API names it (video/mov, audio/mp3).
func inline(p agent.Part) part {
	mime := p.MIME
	switch p.Type {
	case agent.PartVideo:
		mime = agent.ModelVideoMIME(mime)
	case agent.PartAudio:
		mime = agent.ModelAudioMIME(mime)
	}
	return part{InlineData: &inlineData{MIMEType: mime, Data: base64.StdEncoding.EncodeToString(p.Data)}}
}

// resultParts are a tool's result: its text as the function's response
// (output, or error when it failed), and its images after it.
func resultParts(res agent.ToolResult, name string) []part {
	key := "output"
	if res.IsError {
		key = "error"
	}
	out := []part{{FunctionResponse: &functionResp{ID: res.CallID, Name: name, Response: map[string]any{key: res.Content}}}}
	var unseen agent.Unseen
	for _, p := range res.Images {
		if p.Attached() && vertexTakes(p) {
			out = append(out, inline(p))
		} else {
			unseen.Add(p)
		}
	}
	if note := agent.UnseenNote(unseen); note != "" {
		out = append(out, part{Text: note})
	}
	return out
}

// encodeModel is the turn as the model made it, when this provider kept
// it (a round of tool calls); else its signed thinking (this model's),
// its text and its calls. Calls with no signed thought of this model's
// before them carry the marker that skips the check (measured on Vertex
// 02/12).
func (v *vertex) encodeModel(m agent.Message) []part {
	if len(m.Calls) > 0 {
		if turn := v.rounds.turn(m.Calls[0].ID); samePartCalls(turn, m.Calls) {
			return turn
		}
	}
	var out []part
	for _, r := range m.Reasoning(v.source()) {
		if r.Signature != "" {
			out = append(out, part{Thought: true, Text: r.Text, ThoughtSignature: r.Signature})
		}
	}
	signed := len(out) > 0
	if text := m.AnswerText(); text != "" {
		out = append(out, part{Text: text})
	}
	calls := callParts(m.Calls)
	if len(calls) > 0 && !signed {
		calls[0].ThoughtSignature = skipSignature
	}
	return append(out, calls...)
}

func callParts(calls []agent.ToolCall) []part {
	out := make([]part, 0, len(calls))
	for _, c := range calls {
		args := c.Input
		if len(args) == 0 {
			args = json.RawMessage("{}")
		}
		out = append(out, part{FunctionCall: &functionCall{ID: c.ID, Name: c.Name, Args: args}})
	}
	return out
}

// samePartCalls: turn holds exactly calls, in order.
func samePartCalls(turn []part, calls []agent.ToolCall) bool {
	if turn == nil {
		return false
	}
	i := 0
	for _, p := range turn {
		if p.FunctionCall == nil {
			continue
		}
		if i >= len(calls) || p.FunctionCall.ID != calls[i].ID {
			return false
		}
		i++
	}
	return i == len(calls)
}

// vertexToolsOf are req's tools as Vertex takes them. Vertex takes Google
// Search with no other tool (docs read 03/12): its own when the host's
// web_search is the only one, else the host's.
func vertexToolsOf(req *agent.Request) []vertexTools {
	if agent.OwnSearch(req) && len(agent.SearchTools(req)) == 0 {
		return []vertexTools{{GoogleSearch: &struct{}{}}}
	}
	if len(req.Tools) == 0 {
		return nil
	}
	decls := make([]functionDecl, 0, len(req.Tools))
	for _, t := range encodeTools(req.Tools, false) {
		w := t.(wireTool)
		decls = append(decls, functionDecl{Name: w.Name, Description: w.Description, Parameters: w.Parameters})
	}
	return []vertexTools{{FunctionDeclarations: decls}}
}
