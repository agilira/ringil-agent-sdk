// httpcall_test.go: failure classification and the stall guard
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package httpcall

import (
	"context"
	stderrors "errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, stderrors.New("connection reset") }

// brokenBody serves content, then fails on Close like a broken connection.
type brokenBody struct {
	io.Reader
	closeErr error
}

func (b brokenBody) Close() error { return b.closeErr }

func TestRetryAfterIgnoresGarbage(t *testing.T) {
	for _, value := range []string{"", "soon", "-5", "Mon, 01 Jan 2001 00:00:00 GMT"} {
		resp := &http.Response{Header: http.Header{"Retry-After": {value}}}
		if got := RetryAfter(resp); got != 0 {
			t.Errorf("RetryAfter(%q) = %v", value, got)
		}
	}
}

func TestStallDisabled(t *testing.T) {
	s := NewStallReader(strings.NewReader("x"), -1, nil)
	defer s.Stop()
	if s.timer != nil {
		t.Fatal("negative stall timeout still armed a timer")
	}
	buf := make([]byte, 4)
	if n, err := s.Read(buf); err != nil || n != 1 {
		t.Fatal("read through the stall reader failed")
	}
}

func TestStatusErrorKeepsCodeWhenBodyFails(t *testing.T) {
	for status, code := range map[int]errors.ErrorCode{401: agent.ErrProviderAuth, 503: agent.ErrProviderUnavailable, 418: agent.ErrProviderInput} {
		resp := &http.Response{StatusCode: status, Header: http.Header{},
			Body: brokenBody{io.MultiReader(strings.NewReader("{"), errReader{}), nil}}
		if err := StatusError(resp); !errors.HasCode(err, code) {
			t.Errorf("status %d with broken body: %v", status, err)
		}
	}
	resp := &http.Response{StatusCode: 401, Header: http.Header{}, Body: brokenBody{strings.NewReader("{}"), stderrors.New("reset")}}
	if err := WithSecondary(StatusError(resp), CloseError(resp)); !errors.HasCode(err, agent.ErrProviderAuth) {
		t.Fatalf("close failure hid the status code: %v", err)
	}
}

func TestWithSecondary(t *testing.T) {
	primary := errors.New(agent.ErrProviderAuth, "x")
	second := stderrors.New("second")
	if WithSecondary(primary, nil) != error(primary) || WithSecondary(nil, second) != second {
		t.Fatal("nil cases")
	}
	got := WithSecondary(primary, second)
	if !errors.HasCode(got, agent.ErrProviderAuth) || primary.Context["secondary"] != "second" {
		t.Fatalf("coded primary: %v %v", got, primary.Context)
	}
	plain := stderrors.New("plain")
	joined := WithSecondary(plain, second)
	if !stderrors.Is(joined, plain) || !stderrors.Is(joined, second) {
		t.Fatalf("plain primary: %v", joined)
	}
}

// 402: no credit or plan for this model. Not the request's fault, and not
// fixed by waiting: another model may answer (02/12). Every refusal says
// what happened in a sentence the person can read.
func TestPaymentRequiredHandsOver(t *testing.T) {
	resp := &http.Response{StatusCode: 402, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":"billing"}`))}
	err := StatusError(resp)
	var e *errors.Error
	if !errors.HasCode(err, agent.ErrProviderRate) || errors.HasCode(err, agent.ErrProviderInput) || !stderrors.As(err, &e) ||
		e.IsRetryable() || !strings.Contains(e.UserMsg, "402") {
		t.Fatalf("%v", err)
	}
	for _, status := range []int{400, 401, 404, 429, 503} {
		resp := &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}"))}
		if !stderrors.As(StatusError(resp), &e) || e.UserMsg == "" {
			t.Errorf("%d: no message for the person", status)
		}
	}
}

// feed writes each line to w, wait apart, then closes it when stop is.
func feed(w *io.PipeWriter, line string, wait time.Duration, stop <-chan struct{}) {
	defer func() { _ = w.Close() }()
	for {
		select {
		case <-stop:
			return
		case <-time.After(wait):
			if _, err := io.WriteString(w, line); err != nil {
				return
			}
		}
	}
}

// stalled reads a stream of line, wait apart, through a stall guard of
// 60 ms for 300 ms: whether the guard cut it.
func stalled(t *testing.T, line string) bool {
	t.Helper()
	r, w := io.Pipe()
	stop := make(chan struct{})
	go feed(w, line, 10*time.Millisecond, stop)
	ctx, cancel := context.WithCancelCause(context.Background())
	s := NewStallReader(r, 60*time.Millisecond, cancel)
	defer s.Stop()
	go func() {
		select {
		case <-ctx.Done():
		case <-time.After(300 * time.Millisecond):
		}
		close(stop)
	}()
	_ = Events(s, 1<<10, func([]byte) (bool, error) { return false, nil })
	return stderrors.Is(context.Cause(ctx), ErrStalled)
}

// A stream of keep-alive comments is silence, cut by the stall guard;
// one of events with data is not.
func TestStallKeepAlivesAreSilence(t *testing.T) {
	if !stalled(t, ": keep-alive\n\n") {
		t.Fatal("keep-alives kept a silent stream open")
	}
	if stalled(t, "data: {}\n\n") {
		t.Fatal("a stream of data was cut")
	}
}

// 03/12: xAI and Google refuse a key with 400, in their own words; the key
// is refused as with 401 (the next model answers, the settings say it). A
// 400 of another kind stays the request's.
func TestBadKeyWith400(t *testing.T) {
	for body, code := range map[string]errors.ErrorCode{
		`{"code":"invalid-argument","error":"Incorrect API key provided. You can obtain an API key from https://console.x.ai."}`: agent.ErrProviderAuth,
		`{"error":{"code":400,"message":"API key not valid. Please pass a valid API key.","status":"INVALID_ARGUMENT"}}`:         agent.ErrProviderAuth,
		`{"error":{"message":"messages: required"}}`: agent.ErrProviderInput,
		`{"error":{"code":400,"message":"API key expired. Please renew the API key.","details":[{"reason":"API_KEY_EXPIRED"}]}}`: agent.ErrProviderAuth,
		// the request echoed: a prompt about a key is not the key refused
		`{"object":"error","message":"bad input","detail":[{"input":"why do I get Invalid API key from stripe?"}]}`: agent.ErrProviderInput,
		`{"error":{"message":"too long","param":"incorrect api key in your text"}}`:                                 agent.ErrProviderInput,
		`not json, incorrect api key`: agent.ErrProviderInput,
	} {
		resp := &http.Response{StatusCode: 400, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
		err := StatusError(resp)
		if !errors.HasCode(err, code) || code == agent.ErrProviderAuth && !strings.Contains(err.Error(), "credential refused (400)") {
			t.Errorf("%s: %v", body, err)
		}
	}
}

// Audit 22/12: a call past its own time is the provider's failure; the
// caller's end stays the caller's.
func TestATimeoutIsTheProviders(t *testing.T) {
	ctx, cancel := WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	<-ctx.Done()
	for _, err := range []error{NetworkError(ctx, io.ErrUnexpectedEOF), BodyError(ctx, io.ErrUnexpectedEOF)} {
		if !errors.HasCode(err, agent.ErrProviderUnavailable) {
			t.Errorf("past its time: %v", err)
		}
	}
	parent, stop := context.WithCancel(context.Background())
	ctx, cancel = WithTimeout(parent, time.Hour)
	defer cancel()
	stop()
	if err := BodyError(ctx, io.ErrUnexpectedEOF); !stderrors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	if err := BodyError(context.Background(), io.ErrUnexpectedEOF); !errors.HasCode(err, agent.ErrProviderInterrupted) {
		t.Errorf("cut: %v", err)
	}
}
