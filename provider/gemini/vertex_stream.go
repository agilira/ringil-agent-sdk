// vertex_stream.go: the server-sent events of streamGenerateContent
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"strings"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/httpcall"
)

// chunk is one event of the stream: a piece of the answer (measured
// 02/12: each event a GenerateContentResponse, parts that add to the
// turn, the finish reason and the usage in the last).
type chunk struct {
	Candidates []struct {
		Content      content    `json:"content"`
		FinishReason string     `json:"finishReason"`
		Grounding    *grounding `json:"groundingMetadata"`
	} `json:"candidates"`
	PromptFeedback *struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
	Usage *struct {
		Prompt   int `json:"promptTokenCount"`
		Output   int `json:"candidatesTokenCount"`
		Thoughts int `json:"thoughtsTokenCount"`
		ToolUse  int `json:"toolUsePromptTokenCount"`
		Cached   int `json:"cachedContentTokenCount"`
	} `json:"usageMetadata"`
	Error *struct {
		Status string `json:"status"`
	} `json:"error"`
}

type vertexStream struct {
	sink   agent.TextSink
	source string
	parts  []part
	finish string
	block  string
	usage  agent.Usage
	size   int
	ground *grounding
}

func newVertexStream(sink agent.TextSink, source string) *vertexStream {
	return &vertexStream{sink: sink, source: source}
}

func (s *vertexStream) read(r io.Reader) error {
	return httpcall.Events(r, maxEvent, func(data []byte) (bool, error) {
		if string(bytes.TrimSpace(data)) == "[DONE]" {
			return true, nil
		}
		s.size += len(data)
		if s.size > maxStreamed {
			return true, errors.New(agent.ErrProviderResponse, "stream exceeds the size bound")
		}
		var c chunk
		if err := json.Unmarshal(data, &c); err != nil {
			return true, errors.New(agent.ErrProviderResponse, "stream event is not valid JSON")
		}
		return false, s.add(c)
	})
}

// add takes in one event: its parts, its finish, its usage.
func (s *vertexStream) add(c chunk) error {
	if c.Error != nil {
		return vertexStreamError(c.Error.Status)
	}
	s.note(c)
	if c.Usage != nil {
		s.usage = agent.Usage{
			Input:     max(c.Usage.Prompt, 0) + max(c.Usage.ToolUse, 0),
			Output:    max(c.Usage.Output, 0) + max(c.Usage.Thoughts, 0),
			CacheRead: max(c.Usage.Cached, 0),
		}
	}
	if len(c.Candidates) == 0 {
		return nil
	}
	for _, p := range c.Candidates[0].Content.Parts {
		if err := s.addPart(p); err != nil {
			return err
		}
	}
	return nil
}

// note keeps what a chunk says of the whole: a block, the finish, the
// search it was grounded on.
func (s *vertexStream) note(c chunk) {
	if c.PromptFeedback != nil && c.PromptFeedback.BlockReason != "" {
		s.block = c.PromptFeedback.BlockReason
	}
	if len(c.Candidates) == 0 {
		return
	}
	if cand := c.Candidates[0]; cand.FinishReason != "" {
		s.finish = cand.FinishReason
	}
	if g := c.Candidates[0].Grounding; g != nil {
		s.ground = s.ground.merge(g)
	}
}

// addPart adds a part to the turn: text to the text before it of the same
// kind (an answer or a thought), with the signature it brings; a call,
// whole. The answer's text goes to the sink as it comes.
func (s *vertexStream) addPart(p part) error {
	if len(s.parts) >= maxSteps {
		return errors.New(agent.ErrProviderResponse, "stream has too many parts")
	}
	if p.FunctionCall != nil || p.InlineData != nil {
		s.parts = append(s.parts, p)
		return nil
	}
	if n := len(s.parts); n > 0 && mergeable(s.parts[n-1], p) {
		last := &s.parts[n-1]
		last.Text += p.Text
		last.ThoughtSignature += p.ThoughtSignature
	} else {
		s.parts = append(s.parts, p)
	}
	if !p.Thought && p.Text != "" && s.sink != nil {
		return sinkErr(s.sink(p.Text))
	}
	return nil
}

// mergeable: b continues a, text of the same kind, and a has no
// signature yet (a signature closes its part).
func mergeable(a, b part) bool {
	return a.FunctionCall == nil && a.InlineData == nil && a.Thought == b.Thought && a.ThoughtSignature == ""
}

// blockReasons are the finishes of an answer the provider withheld.
var blockReasons = map[string]bool{
	"SAFETY": true, "RECITATION": true, "BLOCKLIST": true, "PROHIBITED_CONTENT": true,
	"SPII": true, "IMAGE_SAFETY": true, "LANGUAGE": true, "IMAGE_PROHIBITED_CONTENT": true,
}

// vertexStreamError is an error Vertex sent mid-stream, by its status.
func vertexStreamError(status string) error {
	switch status {
	case "RESOURCE_EXHAUSTED":
		return errors.New(agent.ErrProviderRate, "rate limited mid-stream").AsRetryable()
	case "INVALID_ARGUMENT", "FAILED_PRECONDITION":
		return errors.New(agent.ErrProviderInput, "request refused mid-stream ("+status+")")
	}
	return errors.New(agent.ErrProviderUnavailable, "server reported an error mid-stream").AsRetryable()
}

// result is the answer, and the turn as the model made it (kept for the
// round its calls open). A stream with no finish was cut.
func (s *vertexStream) result() (*agent.Response, []part, error) {
	if err := s.unfinished(); err != nil {
		return nil, nil, err
	}
	msg := agent.Message{Role: agent.RoleAssistant}
	var text strings.Builder
	turn := make([]part, 0, len(s.parts))
	for _, p := range s.parts {
		p = s.decodePart(p, &msg, &text)
		if p.Text != "" || p.ThoughtSignature != "" || p.FunctionCall != nil || p.InlineData != nil {
			turn = append(turn, p)
		}
	}
	usage := s.usage
	answer := text.String()
	if g := s.ground; g != nil {
		msg.Parts = append(msg.Parts, g.search()...)
		answer = agent.CiteAt(answer, g.cited())
		usage.Searches = len(g.Queries)
	}
	if answer != "" {
		msg.Parts = append(msg.Parts, agent.Part{Type: agent.PartText, Text: answer})
	}
	return &agent.Response{Message: msg, Usage: usage, Stop: s.stop(len(msg.Calls))}, turn, nil
}

// unfinished: the stream ended with no answer to give: cut short, or a
// call the model could not finish.
func (s *vertexStream) unfinished() error {
	switch {
	case s.finish == "" && s.block == "":
		return errors.New(agent.ErrProviderInterrupted, "stream ended before the answer did").AsRetryable()
	case s.finish == "MALFORMED_FUNCTION_CALL" || s.finish == "UNEXPECTED_TOOL_CALL":
		return errors.New(agent.ErrProviderResponse, "the model made a call it could not finish ("+s.finish+")").AsRetryable()
	}
	return nil
}

// decodePart adds what p holds to msg (its answer's text to text); p as
// it goes back, a call with the ID it was given.
func (s *vertexStream) decodePart(p part, msg *agent.Message, text *strings.Builder) part {
	switch {
	case p.FunctionCall != nil:
		call := decodeVertexCall(p.FunctionCall)
		msg.Calls = append(msg.Calls, call)
		p.FunctionCall = &functionCall{ID: call.ID, Name: call.Name, Args: call.Input}
	case p.Thought:
		msg.Parts = append(msg.Parts, agent.Part{Type: agent.PartReasoning, Text: p.Text, Signature: p.ThoughtSignature, Source: s.source})
	case p.InlineData == nil:
		text.WriteString(p.Text)
	}
	return p
}

// decodeVertexCall keeps the model's arguments as they came; arguments
// that are not a JSON object are the model's mistake, marked BadInput. A
// call without an ID (older models) gets one, which goes back with it.
func decodeVertexCall(f *functionCall) agent.ToolCall {
	id := f.ID
	if id == "" {
		id = "call_" + rand.Text()
	}
	call := agent.ToolCall{ID: id, Name: f.Name, Input: f.Args}
	var object map[string]json.RawMessage
	if len(f.Args) == 0 || json.Unmarshal(f.Args, &object) != nil || object == nil {
		call.Input, call.BadInput = json.RawMessage("{}"), len(f.Args) > 0 && string(f.Args) != "{}" && string(f.Args) != "null"
	}
	return call
}

func (s *vertexStream) stop(calls int) agent.StopReason {
	switch {
	case calls > 0:
		return agent.StopToolUse
	case s.block != "" || blockReasons[s.finish]:
		return agent.StopFiltered
	case s.finish == "MAX_TOKENS":
		return agent.StopMaxTokens
	}
	return agent.StopEnd
}
