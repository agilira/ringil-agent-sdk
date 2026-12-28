// generate.go: one interaction, streamed, and the API's failures
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	stderrors "errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/httpcall"
)

// maxErrorBody bounds what is read of an error body, to classify it.
const maxErrorBody = 64 << 10

// Generate implements [agent.Provider]. The call always streams, so that a
// long answer meets no HTTP timeout; a non-nil sink gets the text as it
// comes.
func (p *provider) Generate(ctx context.Context, req *agent.Request, sink agent.TextSink) (*agent.Response, error) {
	if req == nil {
		return nil, errors.New(agent.ErrProviderInput, "nil request")
	}
	body, err := json.Marshal(p.request(req))
	if err != nil {
		return nil, errors.Wrap(err, agent.ErrProviderInput, "request does not encode")
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	resp, err := p.post(ctx, "/interactions", body, cancel)
	if err != nil {
		return httpcall.Finish(ctx, nil, err)
	}
	reader := httpcall.NewStallReader(resp.Body, p.stall, cancel)
	s := newStream(sink, req.Writing, p.source())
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
		p.rounds.keep(calls[0].ID, turn)
	}
	return out, nil
}

// post sends body to the API's path; a server that takes the request and
// sends no answer for the stall timeout is cut, as a silent body is.
func (c *client) post(ctx context.Context, path string, body []byte, cancel context.CancelCauseFunc) (*http.Response, error) {
	key, err := c.apiKey(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, errors.Wrap(err, agent.ErrProviderConfig, "request cannot be built")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("x-goog-api-key", key)
	if c.stall > 0 && cancel != nil {
		t := time.AfterFunc(c.stall, func() { cancel(httpcall.ErrStalled) })
		defer t.Stop()
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, httpcall.NetworkError(ctx, err)
	}
	if resp.StatusCode/100 != 2 {
		return nil, statusError(resp)
	}
	return resp, nil
}

// apiError is the API's error body, in its two forms: the Interactions
// API's ({"code": "not_found"}) and Google's older one ({"code": 400,
// "status": ..., "details": [{"reason": "API_KEY_INVALID"}]}).
type apiError struct {
	Error struct {
		Code    json.RawMessage `json:"code"`
		Status  string          `json:"status"`
		Message string          `json:"message"`
		Details []struct {
			Reason string `json:"reason"`
		} `json:"details"`
	} `json:"error"`
}

// statusError classifies a response that is not 2xx: what the Gemini API
// says its own way first (a key it does not know is a 400 there), the
// rest as every HTTP provider does. The body is never returned.
func statusError(resp *http.Response) error {
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	closeErr := httpcall.CloseError(resp)
	e := decodeAPIError(body)
	if err := geminiError(resp.StatusCode, e); err != nil {
		return httpcall.WithSecondary(httpcall.WithSaid(err, body), closeErr)
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	err := httpcall.StatusError(resp)
	return httpcall.WithSecondary(httpcall.WithSecondary(err, readErr), closeErr)
}

// decodeAPIError reads the error body in either shape: an object, or
// Vertex's array of one ([{"error": …}], measured 02/12).
func decodeAPIError(body []byte) apiError {
	var e apiError
	if trimmed := bytes.TrimSpace(body); len(trimmed) > 0 && trimmed[0] == '[' {
		var list []apiError
		if json.Unmarshal(trimmed, &list) == nil && len(list) > 0 {
			e = list[0]
		}
		return e
	}
	_ = json.Unmarshal(body, &e)
	return e
}

func geminiError(status int, e apiError) error {
	code := codeOf(e)
	n := strconv.Itoa(status)
	switch {
	case code == "authentication" || hasReason(e, "API_KEY_INVALID") || hasReason(e, "API_KEY_EXPIRED"):
		return errors.New(agent.ErrProviderAuth, "credential refused ("+n+")").
			WithUserMessage("The provider refused the key (" + n + ").")
	case code == "quota_exceeded":
		return errors.New(agent.ErrProviderRate, "daily quota exhausted").
			WithUserMessage("The provider's quota is exhausted for today.")
	case status == http.StatusBadRequest && tooLong(e.Error.Message):
		return errors.New(agent.ErrProviderContext, "request exceeds the model context").
			WithUserMessage("The conversation is too long for this model.")
	}
	return nil
}

// codeOf is the error's code when it is a name ("not_found"); Google's
// older errors have a number there.
func codeOf(e apiError) string {
	var s string
	if json.Unmarshal(e.Error.Code, &s) == nil {
		return s
	}
	return ""
}

func hasReason(e apiError, reason string) bool {
	for _, d := range e.Error.Details {
		if d.Reason == reason {
			return true
		}
	}
	return false
}

// tooLong: the API says the prompt does not fit, in its words ("The input
// token count (N) exceeds the maximum number of tokens allowed (M)").
func tooLong(msg string) bool {
	return bytes.Contains(bytes.ToLower([]byte(msg)), []byte("exceeds the maximum number of tokens"))
}
