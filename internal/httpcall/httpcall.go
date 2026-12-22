// httpcall.go: what every HTTP model provider shares
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package httpcall classifies the failures of an HTTP call to a model API
// and guards its body: upstream bodies are read to classify and are never
// returned (they may echo the prompt or a credential); of a request
// refused, only the provider's own message is kept, short and cleaned
// ([Said]), apart ([agent.ProviderSaid]) for whoever runs the app to
// diagnose (its log), never for a model; a body that stays silent is cut;
// server-sent events are split with bounds.
package httpcall

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

// maxErrorBody bounds what is read of an error body. The body is
// inspected for classification and never returned: it may echo the
// prompt; only its message goes on ([Said]).
const maxErrorBody = 64 << 10

var contextMarkers = [][]byte{
	[]byte("context_length_exceeded"),
	[]byte("maximum context length"),
	[]byte("context window"),
	[]byte("context length"),
	[]byte("prompt is too long"),
	[]byte("too many tokens"),
	[]byte("exceeds the context"),
}

// StatusError classifies a response that is not 2xx.
func StatusError(resp *http.Response) error {
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	code := resp.StatusCode
	if err := knownStatus(resp, bytes.ToLower(body)); err != nil {
		return WithSecondary(WithSaid(err, body), readErr)
	}
	n := strconv.Itoa(code)
	if code == http.StatusRequestTimeout || code >= 500 && code != http.StatusNotImplemented {
		err := agent.WithRetryAfter(errors.New(agent.ErrProviderUnavailable, "server error ("+n+")"), RetryAfter(resp))
		return WithSecondary(WithSaid(err.AsRetryable().WithUserMessage("The provider did not answer ("+n+")."), body), readErr)
	}
	err := errors.New(agent.ErrProviderInput, "request refused ("+n+")").WithContext("status", code).
		WithUserMessage("The provider refused the request (" + n + ").")
	return WithSecondary(agent.WithProviderSaid(err, Said(body)), readErr)
}

// WithSaid keeps the provider's words of body on err, when it is coded
// ([Said], [agent.ProviderSaid]): for the log, never the message.
func WithSaid(err error, body []byte) error {
	var e *errors.Error
	if stderrors.As(err, &e) {
		return agent.WithProviderSaid(e, Said(body))
	}
	return err
}

func knownStatus(resp *http.Response, body []byte) error {
	switch code := resp.StatusCode; {
	case keyRefused(code, body):
		return errors.New(agent.ErrProviderAuth, "credential refused ("+strconv.Itoa(code)+")").
			WithUserMessage("The provider refused the key (" + strconv.Itoa(code) + ").")
	case code == http.StatusPaymentRequired:
		// The account has no credit or plan for this model: waiting does
		// not fix it, another model may answer (02/12: Google's image model
		// on a key without billing failed the run).
		return errors.New(agent.ErrProviderRate, "payment required (402)").
			WithUserMessage("The provider asks for payment: its account has no credit or plan for this model (402).")
	case code == http.StatusTooManyRequests:
		return rateError(resp, body)
	case code == http.StatusRequestEntityTooLarge || isContextError(code, body):
		return errors.New(agent.ErrProviderContext, "request exceeds the model context").
			WithUserMessage("The conversation is too long for this model.")
	case code == http.StatusNotFound:
		return errors.New(agent.ErrProviderNotFound, "endpoint or model not found (404)").
			WithUserMessage("The provider has no such model, or its address is wrong (404).")
	}
	return nil
}

// badKeyMarkers are a 400's words for a key refused (xAI's, Google's).
var badKeyMarkers = []string{
	"incorrect api key",
	"invalid api key",
	"api key not valid",
	"api key expired",
	"api_key_invalid",
	"api_key_expired",
}

// errorWords are the provider's own words in an error body: its message,
// code, status and reasons, not the rest, which may echo the request (a
// prompt about an "invalid API key" is not a key refused: audit 03/12).
func errorWords(body []byte) string {
	if trimmed := bytes.TrimSpace(body); len(trimmed) > 0 && trimmed[0] == '[' {
		var list []json.RawMessage
		if json.Unmarshal(trimmed, &list) == nil && len(list) > 0 {
			body = list[0]
		}
	}
	var e struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
	}
	if json.Unmarshal(body, &e) != nil {
		return ""
	}
	var said string
	var inner struct {
		Message string `json:"message"`
		Status  string `json:"status"`
		Code    any    `json:"code"`
		Details []struct {
			Reason string `json:"reason"`
		} `json:"details"`
	}
	switch {
	case json.Unmarshal(e.Error, &said) == nil:
	case json.Unmarshal(e.Error, &inner) == nil:
		said = inner.Message + " " + inner.Status + " " + fmt.Sprint(inner.Code)
		for _, d := range inner.Details {
			said += " " + d.Reason
		}
	}
	return strings.ToLower(said + " " + e.Message)
}

// keyRefused: 401, 403; a 400 whose own words say so (xAI and Google
// refuse a key with 400: 03/12).
func keyRefused(code int, body []byte) bool {
	return code == http.StatusUnauthorized || code == http.StatusForbidden || code == http.StatusBadRequest && badKey(body)
}

// badKey: body's own words say the key is refused.
func badKey(body []byte) bool {
	words := errorWords(body)
	for _, marker := range badKeyMarkers {
		if strings.Contains(words, marker) {
			return true
		}
	}
	return false
}

func isContextError(code int, body []byte) bool {
	if code != http.StatusBadRequest && code != http.StatusUnprocessableEntity {
		return false
	}
	for _, marker := range contextMarkers {
		if bytes.Contains(body, marker) {
			return true
		}
	}
	return false
}

// rateError separates "slow down" from "out of credit": waiting does not
// fix an exhausted quota, nor a subscription's usage cap (ChatGPT's
// usage_limit_reached, reset after hours), so those are not retryable.
func rateError(resp *http.Response, body []byte) error {
	if bytes.Contains(body, []byte("insufficient_quota")) || bytes.Contains(body, []byte("usage_limit_reached")) {
		return errors.New(agent.ErrProviderRate, "quota or usage limit exhausted").
			WithUserMessage("The provider's quota or usage limit is exhausted.")
	}
	return agent.WithRetryAfter(errors.New(agent.ErrProviderRate, "rate limited"), RetryAfter(resp)).AsRetryable().
		WithUserMessage("The provider asked to slow down.")
}

// RetryAfter is the wait a response asks for, if any.
func RetryAfter(resp *http.Response) time.Duration {
	value := strings.TrimSpace(resp.Header.Get("Retry-After"))
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		return time.Duration(max(seconds, 0)) * time.Second
	}
	if at, err := http.ParseTime(value); err == nil {
		return max(time.Until(at), 0)
	}
	return 0
}

// WithSecondary keeps a second failure without hiding the first one's code.
// errors.HasCode follows single-error chains only, so a joined error would
// lose the classification callers branch on; the secondary failure goes into
// the coded error's context instead.
func WithSecondary(err, secondary error) error {
	if secondary == nil {
		return err
	}
	if err == nil {
		return secondary
	}
	var coded *errors.Error
	if stderrors.As(err, &coded) {
		return coded.WithContext("secondary", secondary.Error())
	}
	return stderrors.Join(err, secondary)
}

// Finish turns a body error into the right classification: the caller's
// cancellation stays a context error, a stall becomes an interruption.
func Finish(ctx context.Context, resp *agent.Response, err error) (*agent.Response, error) {
	if err == nil {
		return resp, nil
	}
	if context.Cause(ctx) == ErrStalled {
		return nil, errors.New(agent.ErrProviderInterrupted, "response stalled").AsRetryable()
	}
	if ctxErr := context.Cause(ctx); ctxErr != nil {
		return nil, ctxErr
	}
	return nil, err
}

// CloseError closes resp's body; a failure means the connection broke.
func CloseError(resp *http.Response) error {
	if err := resp.Body.Close(); err != nil {
		return Interrupted(err)
	}
	return nil
}

// NetworkError: no response came; the caller's cancellation stays its own.
func NetworkError(ctx context.Context, err error) error {
	if ctxErr := context.Cause(ctx); ctxErr != nil {
		return ctxErr
	}
	return errors.Wrap(err, agent.ErrProviderUnavailable, "request failed before a response").AsRetryable()
}

// errTimeout is the cause of a call ended by its own time limit
// ([WithTimeout]).
var errTimeout = errors.New(agent.ErrProviderUnavailable, "no answer in time").AsRetryable().
	WithUserMessage("The provider did not answer in time.")

// WithTimeout is context.WithTimeout for one call: past d the provider did
// not answer, which another model may; the caller's own end stays its own
// (audit 22/12: a voice that hung was never handed over).
func WithTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeoutCause(ctx, d, errTimeout)
}

// BodyError: the body could not be read to its end.
func BodyError(ctx context.Context, err error) error {
	if ctxErr := context.Cause(ctx); ctxErr != nil {
		return ctxErr
	}
	return Interrupted(err)
}

// Interrupted: the body broke mid-way; retryable.
func Interrupted(err error) error {
	return errors.Wrap(err, agent.ErrProviderInterrupted, "response body was cut").AsRetryable()
}

// StallReader cancels the request when the body stays silent too long. A
// stalled TCP connection otherwise blocks forever: the server is alive enough
// to keep it open and never sends another byte.
type StallReader struct {
	r     io.Reader
	timer *time.Timer
	d     time.Duration
	// events: read by Events, only an event with data counts as an
	// answer; a keep-alive comment does not (03/12: Bedrock sent ":"
	// every 15 s for a model that never answered, and the run hung).
	events bool
}

// ErrStalled is the cause a stalled request is cancelled with.
var ErrStalled = errors.New(agent.ErrProviderInterrupted, "response stalled")

// NewStallReader cuts r, by cancel, when it stays silent for d (0 or
// less: never).
func NewStallReader(r io.Reader, d time.Duration, cancel context.CancelCauseFunc) *StallReader {
	s := &StallReader{r: r, d: d}
	if d > 0 {
		s.timer = time.AfterFunc(d, func() { cancel(ErrStalled) })
	}
	return s
}

func (s *StallReader) Read(b []byte) (int, error) {
	n, err := s.r.Read(b)
	if n > 0 && !s.events {
		s.alive()
	}
	return n, err
}

// alive starts the silence over.
func (s *StallReader) alive() {
	if s.timer != nil {
		s.timer.Reset(s.d)
	}
}

// Stop disarms the timer.
func (s *StallReader) Stop() {
	if s.timer != nil {
		s.timer.Stop()
	}
}

// Events splits server-sent events: each event's data lines, joined, go
// to fn, which says when the stream is done. Comments and other fields
// are skipped. An event larger than maxEvent is refused. Read from a
// StallReader, only an event with data ends a silence: comments
// (keep-alives) and empty events do not.
func Events(r io.Reader, maxEvent int, fn func(data []byte) (done bool, err error)) error {
	if s, ok := r.(*StallReader); ok {
		s.events = true
		inner := fn
		fn = func(data []byte) (bool, error) {
			s.alive()
			return inner(data)
		}
	}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64<<10), maxEvent)
	var data []byte
	for scanner.Scan() {
		line := bytes.TrimSuffix(scanner.Bytes(), []byte("\r"))
		if len(line) == 0 {
			if done, err := dispatch(data, fn); done || err != nil {
				return err
			}
			data = nil
			continue
		}
		var err error
		if data, err = addData(data, line, maxEvent); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		if err == bufio.ErrTooLong {
			return errors.New(agent.ErrProviderResponse, "stream line exceeds the size bound")
		}
		return Interrupted(err)
	}
	_, err := dispatch(data, fn)
	return err
}

// addData adds a data line's value to the event's; other lines are
// skipped.
func addData(data, line []byte, maxEvent int) ([]byte, error) {
	field, value, _ := bytes.Cut(line, []byte(":"))
	if string(field) != "data" {
		return data, nil
	}
	value = bytes.TrimPrefix(value, []byte(" "))
	if data != nil {
		data = append(data, '\n')
	}
	if len(data)+len(value) > maxEvent {
		return nil, errors.New(agent.ErrProviderResponse, "stream event exceeds the size bound")
	}
	return append(data, value...), nil
}

func dispatch(data []byte, fn func([]byte) (bool, error)) (bool, error) {
	if data == nil {
		return false, nil
	}
	return fn(data)
}
