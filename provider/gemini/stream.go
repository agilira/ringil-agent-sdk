// stream.go: the server-sent events of a streamed interaction
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/json"
	"io"
	"strings"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/httpcall"
)

// Bounds on a streamed response. They protect memory against a hostile or
// broken server and sit far above any real answer.
const (
	maxEvent    = 8 << 20
	maxStreamed = 64 << 20
	maxSteps    = 1024
)

// event is one event of the stream: its type says which fields it uses
// (measured 02/12: interaction.created, interaction.status_update,
// step.start, step.delta, step.stop, interaction.completed, error, then
// "[DONE]").
type event struct {
	Type        string          `json:"event_type"`
	Index       *int            `json:"index"`
	Step        json.RawMessage `json:"step"`
	Delta       json.RawMessage `json:"delta"`
	Status      string          `json:"status"`
	Interaction *interaction    `json:"interaction"`
	Error       *struct {
		Code string `json:"code"`
	} `json:"error"`
}

type interaction struct {
	Status string     `json:"status"`
	Usage  *wireUsage `json:"usage"`
	Errors []struct {
		Code string `json:"code"`
	} `json:"errors"`
}

type wireUsage struct {
	Input    int `json:"total_input_tokens"`
	Cached   int `json:"total_cached_tokens"`
	Output   int `json:"total_output_tokens"`
	Thoughts int `json:"total_thought_tokens"`
	ToolUse  int `json:"total_tool_use_tokens"`
	// the output by kind: an image's tokens are paid at their own price
	ByModality []struct {
		Modality string `json:"modality"`
		Tokens   int    `json:"tokens"`
	} `json:"output_tokens_by_modality"`
}

// images is the output's tokens that are images.
func (u wireUsage) images() int {
	n := 0
	for _, m := range u.ByModality {
		if strings.EqualFold(m.Modality, "image") { // "IMAGE" in generateContent
			n += max(m.Tokens, 0)
		}
	}
	return n
}

type delta struct {
	Type      string `json:"type"`
	Text      string `json:"text"`
	Signature string `json:"signature"`
	// a call's arguments: a piece of their text (arguments_delta), or a
	// search's, whole (google_search_call, live 03/12)
	Arguments json.RawMessage `json:"arguments"`
	Content   *block          `json:"content"`
	// a search's: its queries, its result, the pages a text cites
	Queries     []string         `json:"queries"`
	Result      any              `json:"result"`
	IsError     bool             `json:"is_error"`
	Annotations []wireAnnotation `json:"annotations"`
}

// partial is a step as it streams in.
type partial struct {
	typ, id, name                      string
	args                               json.RawMessage
	argsText, text, summary, signature strings.Builder
	search                             searchStep
}

type stream struct {
	sink      agent.TextSink
	writing   agent.CallSink
	source    string
	steps     []*partial
	byIndex   map[int]*partial
	status    string
	usage     agent.Usage
	blocked   bool
	completed bool
	size      int
	searches  int // the queries run, each paid
	calls     []searchCall
}

func newStream(sink agent.TextSink, writing agent.CallSink, source string) *stream {
	return &stream{sink: sink, writing: writing, source: source, byIndex: map[int]*partial{}}
}

func (s *stream) read(r io.Reader) error {
	return httpcall.Events(r, maxEvent, func(data []byte) (bool, error) {
		if string(bytes.TrimSpace(data)) == "[DONE]" {
			return true, nil
		}
		var e event
		if err := json.Unmarshal(data, &e); err != nil {
			return true, errors.New(agent.ErrProviderResponse, "stream event is not valid JSON")
		}
		return false, s.dispatch(e)
	})
}

func (s *stream) dispatch(e event) error {
	switch e.Type {
	case "step.start":
		return s.start(e)
	case "step.delta":
		return s.delta(e)
	case "interaction.status_update":
		s.status = e.Status
	case "interaction.completed":
		s.complete(e.Interaction)
	case "error":
		return streamError(e)
	}
	return nil
}

func (s *stream) start(e event) error {
	if e.Index == nil || len(s.steps) >= maxSteps {
		return errors.New(agent.ErrProviderResponse, "stream step without an index, or too many")
	}
	if err := s.grow(len(e.Step)); err != nil {
		return err
	}
	p, err := newPartial(e.Step)
	if err != nil {
		return err
	}
	s.steps = append(s.steps, p)
	s.byIndex[*e.Index] = p
	s.tell(p)
	if p.typ == stepOutput && p.text.Len() > 0 && s.sink != nil {
		return sinkErr(s.sink(p.text.String()))
	}
	return nil
}

// tell tells of a call as it is written.
func (s *stream) tell(p *partial) {
	if p.typ == stepCall {
		s.writing.Tell(p.id, p.name, cmp.Or(p.argsText.String(), string(p.args)))
	}
}

// newPartial is a step as it starts: whole for some (a call), empty for
// most.
func newPartial(raw json.RawMessage) (*partial, error) {
	var st step
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, errors.New(agent.ErrProviderResponse, "stream step is not valid JSON")
	}
	p := &partial{typ: st.Type, id: st.ID, name: st.Name, args: st.Arguments,
		search: searchStep{callID: st.CallID, result: st.Result, isError: st.IsError}}
	p.signature.WriteString(st.Signature)
	for _, b := range st.Content {
		p.text.WriteString(b.Text)
	}
	for _, b := range st.Summary {
		p.summary.WriteString(b.Text)
	}
	return p, nil
}

func (s *stream) delta(e event) error {
	if e.Index == nil || s.byIndex[*e.Index] == nil {
		return errors.New(agent.ErrProviderResponse, "stream delta for no step")
	}
	var d delta
	if err := json.Unmarshal(e.Delta, &d); err != nil {
		var kind struct {
			Type string `json:"type"`
		}
		_ = json.Unmarshal(e.Delta, &kind)
		return errors.New(agent.ErrProviderResponse, "stream delta is not in the expected form ("+safeType(kind.Type)+")")
	}
	if err := s.grow(len(e.Delta)); err != nil {
		return err
	}
	p := s.byIndex[*e.Index]
	defer s.tell(p)
	if shown := p.apply(d); shown != "" && s.sink != nil {
		return sinkErr(s.sink(shown))
	}
	return nil
}

// apply adds a delta to the step; it returns the answer's text it added,
// to show as it comes.
func (p *partial) apply(d delta) string {
	switch d.Type {
	case "text":
		p.text.WriteString(d.Text)
		if p.typ == stepOutput {
			return d.Text
		}
	case "thought_summary":
		p.summary.WriteString(d.Text)
		if d.Content != nil {
			p.summary.WriteString(d.Content.Text)
		}
	case "thought_signature":
		p.signature.WriteString(d.Signature)
	case "arguments_delta":
		var piece string
		_ = json.Unmarshal(d.Arguments, &piece)
		p.argsText.WriteString(piece)
	case stepSearchCall, stepSearchResult, "text_annotation_delta":
		p.signature.WriteString(d.Signature)
		p.search.apply(d)
	}
	return ""
}

// sinkError carries the sink's own error out of the stream, to be
// returned as is.
type sinkError struct{ err error }

func (e sinkError) Error() string { return e.err.Error() }
func (e sinkError) Unwrap() error { return e.err }

func sinkErr(err error) error {
	if err == nil {
		return nil
	}
	return sinkError{err}
}

func (s *stream) grow(n int) error {
	s.size += n
	if s.size > maxStreamed {
		return errors.New(agent.ErrProviderResponse, "stream exceeds the size bound")
	}
	return nil
}

// blockCodes are the errors of an answer the provider withheld.
var blockCodes = map[string]bool{
	"safety": true, "recitation": true, "prohibited_content": true, "spii": true,
	"blocklist": true, "image_safety": true, "content_blocked": true, "language": true,
}

func (s *stream) complete(i *interaction) {
	s.completed = true
	if i == nil {
		return
	}
	if i.Status != "" {
		s.status = i.Status
	}
	if i.Usage != nil {
		s.usage = decodeUsage(*i.Usage)
	}
	for _, e := range i.Errors {
		s.blocked = s.blocked || blockCodes[e.Code]
	}
}

// decodeUsage counts as agent.Usage does: the prompt whole, the cached
// part in it; the thinking is output, as it is billed.
func decodeUsage(u wireUsage) agent.Usage {
	return agent.Usage{
		Input:       max(u.Input, 0) + max(u.ToolUse, 0),
		Output:      max(u.Output, 0) + max(u.Thoughts, 0),
		CacheRead:   max(u.Cached, 0),
		ImageOutput: u.images(),
	}
}

// streamError is an error the API sent mid-stream, by its code.
func streamError(e event) error {
	code := ""
	if e.Error != nil {
		code = e.Error.Code
	}
	switch code {
	case "rate_limit_exceeded", "too_many_requests":
		return errors.New(agent.ErrProviderRate, "rate limited mid-stream").AsRetryable()
	case "quota_exceeded":
		return errors.New(agent.ErrProviderRate, "daily quota exhausted")
	case "invalid_request", "failed_precondition", "parameter_unknown", "missing_thought_signature":
		return errors.New(agent.ErrProviderInput, "request refused mid-stream ("+code+")")
	}
	return errors.New(agent.ErrProviderUnavailable, "server reported an error mid-stream").AsRetryable()
}

// result is the answer, and the turn as the model made it (kept for the
// round its calls open). A stream that ended before the interaction did
// was cut.
func (s *stream) result() (*agent.Response, []step, error) {
	if !s.completed {
		return nil, nil, errors.New(agent.ErrProviderInterrupted, "stream ended before the interaction did").AsRetryable()
	}
	if s.status == "failed" && !s.blocked {
		return nil, nil, errors.New(agent.ErrProviderUnavailable, "the interaction failed").AsRetryable()
	}
	msg := agent.Message{Role: agent.RoleAssistant}
	var text strings.Builder
	turn := make([]step, 0, len(s.steps))
	for _, p := range s.steps {
		st, ok := s.decodeStep(p, &msg, &text)
		if ok {
			turn = append(turn, st)
		}
	}
	if text.Len() > 0 {
		msg.Parts = append(msg.Parts, agent.Part{Type: agent.PartText, Text: text.String()})
	}
	usage := s.usage
	usage.Searches = s.searches
	return &agent.Response{Message: msg, Usage: usage, Stop: s.stop(len(msg.Calls))}, turn, nil
}

// decodeStep adds what a step holds to msg (its text to text); the step,
// as it goes back to the API, when it is one to send back.
func (s *stream) decodeStep(p *partial, msg *agent.Message, text *strings.Builder) (step, bool) {
	switch p.typ {
	case stepThought:
		sig := p.signature.String()
		msg.Parts = append(msg.Parts, agent.Part{Type: agent.PartReasoning, Text: p.summary.String(), Signature: sig, Source: s.source})
		return thoughtStep(sig, p.summary.String()), true
	case stepSearchCall, stepSearchResult:
		return s.searchStep(p, msg), true
	case stepOutput:
		text.WriteString(agent.CiteAt(p.text.String(), found(msg, p.search.cites)))
		return step{Type: stepOutput, Content: []block{{Type: blockText, Text: p.text.String()}}}, p.text.Len() > 0
	case stepCall:
		call := decodeCall(p)
		msg.Calls = append(msg.Calls, call)
		return callStep(call), true
	}
	return step{}, false
}

// decodeCall keeps the model's arguments as they came; arguments that are
// not a JSON object are the model's mistake to correct, so they become
// BadInput.
func decodeCall(p *partial) agent.ToolCall {
	input := p.args
	if p.argsText.Len() > 0 {
		input = json.RawMessage(p.argsText.String())
	}
	id := p.id
	if id == "" {
		id = "call_" + rand.Text()
	}
	call := agent.ToolCall{ID: id, Name: p.name, Input: input}
	var object map[string]json.RawMessage
	if len(input) == 0 || json.Unmarshal(input, &object) != nil || object == nil {
		call.Input, call.BadInput = json.RawMessage("{}"), len(input) > 0 && string(input) != "{}"
	}
	return call
}

func (s *stream) stop(calls int) agent.StopReason {
	switch {
	case calls > 0:
		return agent.StopToolUse
	case s.blocked:
		return agent.StopFiltered
	case s.status == "incomplete":
		return agent.StopMaxTokens
	}
	return agent.StopEnd
}

// safeType is a delta's type fit for an error: a short name, else "?".
func safeType(t string) string {
	if len(t) > 40 || strings.ContainsFunc(t, func(r rune) bool { return !(r == '_' || r == '.' || r >= 'a' && r <= 'z') }) {
		return "?"
	}
	return t
}
