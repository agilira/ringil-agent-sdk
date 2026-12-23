// replicate_test.go: Replicate's image models, against a server of the test
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package replicate

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

const schnell = "black-forest-labs/flux-schnell"

var png = []byte("\x89PNG\r\n\x1a\n0000")

// api is Replicate as the test wants it: each call to the API answers the
// next of says ("{host}" is its own address), the last again and again; a
// file is png, or missing.
type api struct {
	*httptest.Server
	mu    sync.Mutex
	calls []string
	input map[string]any
	keyed []string // the files asked with a key
	shaky int      // how many times shaky.png fails before it is given
}

func newAPI(t *testing.T, status int, says ...string) *api {
	t.Helper()
	a := &api{}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/files/") {
			a.file(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("%s: no key", r.URL.Path)
		}
		a.calls = append(a.calls, r.Method+" "+r.URL.Path)
		if strings.HasSuffix(r.URL.Path, "/cancel") {
			return
		}
		if r.Method == http.MethodPost {
			a.asked(t, r)
		}
		say := says[min(len(a.calls), len(says))-1]
		if code, body, ok := strings.Cut(say, "!"); ok { // "429!…": that status
			n, _ := strconv.Atoi(code)
			w.WriteHeader(n)
			say = body
		} else {
			w.WriteHeader(status)
		}
		_, _ = io.WriteString(w, strings.ReplaceAll(say, "{host}", a.URL))
	}))
	t.Cleanup(a.Close)
	return a
}

func (a *api) file(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "" {
		a.keyed = append(a.keyed, r.URL.Path)
	}
	switch {
	case strings.Contains(r.URL.Path, "missing"):
		w.WriteHeader(http.StatusNotFound)
	case strings.Contains(r.URL.Path, "shaky") && a.shaky > 0:
		a.shaky--
		w.WriteHeader(http.StatusServiceUnavailable)
	case strings.Contains(r.URL.Path, "page"):
		_, _ = io.WriteString(w, "<html>")
	case strings.Contains(r.URL.Path, "moved"):
		http.Redirect(w, r, "/files/a.png", http.StatusFound)
	default:
		_, _ = w.Write(png)
	}
}

func (a *api) asked(t *testing.T, r *http.Request) {
	var body struct {
		Input map[string]any `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || r.Header.Get("Prefer") != "" || r.Header.Get("Cancel-After") != "3m" {
		t.Errorf("%v %v", err, r.Header)
	}
	a.input = body.Input
}

func (a *api) make(t *testing.T, req agent.ImageRequest) (*agent.ImageResult, error) {
	t.Helper()
	m, err := NewImageMaker(Config{Model: schnell, BaseURL: a.URL, KeyFunc: func(context.Context) (string, error) { return "k", nil }})
	if err != nil {
		t.Fatal(err)
	}
	return m.MakeImages(t.Context(), req)
}

func done(files ...string) string {
	for i, f := range files {
		if strings.HasPrefix(f, "/") {
			files[i] = "{host}" + f
		}
	}
	b, _ := json.Marshal(map[string]any{"id": "p1", "status": "succeeded", "output": files})
	return string(b)
}

func costs(res *agent.ImageResult, usd float64) bool {
	return res != nil && math.Abs(res.Usage.Cost-usd) < 1e-12
}

// The images are waited for, taken without the key, and paid by the image.
func TestImagesMade(t *testing.T) {
	pollEvery = time.Millisecond
	a := newAPI(t, http.StatusCreated, `{"id":"p1","status":"starting"}`, `{"id":"p1","status":"processing"}`, done("/files/a.png", "/files/b.png"))
	res, err := a.make(t, agent.ImageRequest{Prompt: "un forno", Aspect: "9:16", Count: 2})
	if err != nil || len(res.Images) != 2 || res.Images[0].MIME != "image/png" || res.Model != schnell || !costs(res, 0.006) {
		t.Fatalf("%+v %v", res, err)
	}
	if got := strings.Join(a.calls, ", "); got != "POST /models/"+schnell+"/predictions, GET /predictions/p1, GET /predictions/p1" {
		t.Error(got)
	}
	if got, _ := json.Marshal(a.input); string(got) != `{"aspect_ratio":"9:16","num_outputs":2,"output_format":"png","prompt":"un forno"}` {
		t.Errorf("%s", got)
	}
	if len(a.keyed) != 0 {
		t.Errorf("the key went to %v", a.keyed)
	}
}

// What was made is paid, and given, though not all of it can be had.
func TestImagesPaidThoughLost(t *testing.T) {
	pollEvery = time.Millisecond
	a := newAPI(t, http.StatusOK, done("/files/missing.png", "/files/a.png"))
	if res, err := a.make(t, agent.ImageRequest{Prompt: "x", Count: 2}); err != nil || len(res.Images) != 1 || !costs(res, 0.006) {
		t.Errorf("%+v %v", res, err)
	}
	for _, file := range []string{"/files/missing.png", "/files/page.png", "/files/moved.png", "https://127.0.0.1:1/a.png", "https://localhost:1/a.png", "https://169.254.169.254/a.png",
		"http://replicate.delivery/a.png", "https://u:p@replicate.delivery/a.png", "file:///etc/passwd", "data:image/png;base64,c2VjcmV0", "::"} {
		a := newAPI(t, http.StatusOK, done(file))
		if res, err := a.make(t, agent.ImageRequest{Prompt: "x"}); err == nil || !costs(res, 0.003) {
			t.Errorf("%s: %+v %v", file, res, err)
		} else if strings.Contains(err.Error(), "c2VjcmV0") || strings.Contains(err.Error(), "u:p") {
			t.Errorf("the address is told: %v", err)
		}
	}
}

// A call that fails or is refused is not paid, one whose end is not known
// is counted; it says why: a refusal of what was asked
// apart from the provider's failure.
func TestImagesNotMade(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		says   string
		code   errors.ErrorCode
		said   string
		cost   float64 // may be charged
	}{
		"refused":   {201, `{"id":"p","status":"failed","error":"NSFW content detected in all outputs"}`, agent.ErrMedia, "", 0},
		"failed":    {201, `{"id":"p","status":"failed","error":"E8765 health check"}`, agent.ErrProviderUnavailable, "E8765 health check", 0},
		"no reason": {201, `{"id":"p","status":"failed","error":null}`, agent.ErrProviderUnavailable, "", 0},
		"canceled":  {201, `{"id":"p","status":"canceled"}`, agent.ErrProviderUnavailable, "", 0.003},
		"flagged":   {201, `{"id":"p","status":"failed","error":"The input or output was flagged"}`, agent.ErrMedia, "", 0},
		"server":    {504, `{}`, agent.ErrProviderUnavailable, "", 0.003},
		"aborted":   {201, `{"id":"p","status":"aborted"}`, agent.ErrProviderUnavailable, "", 0},
		"unknown":   {201, `{"id":"p","status":"successful"}`, agent.ErrProviderUnavailable, "", 0.003},
		"none":      {201, `{"id":"p","status":"succeeded","output":null}`, agent.ErrProviderResponse, "", 0.003},
		"too many":  {201, done("/a", "/b", "/c", "/d", "/e"), agent.ErrProviderResponse, "", 0.003},
		"bad id":    {201, `{"id":"../account","status":"starting"}`, agent.ErrProviderResponse, "", 0.003},
		"no JSON":   {200, `<html>`, agent.ErrProviderResponse, "", 0.003},
		"too large": {200, strings.Repeat(" ", maxReply+1), agent.ErrProviderResponse, "", 0.003},
		"key":       {401, `{"title":"Unauthenticated","detail":"You did not pass a valid authentication token","status":401}`, agent.ErrProviderAuth, "You did not pass a valid authentication token", 0},
		"credit":    {402, `{"detail":"Insufficient credit"}`, agent.ErrProviderRate, "Insufficient credit", 0},
		"slow down": {429, `{"detail":"Request was throttled."}`, agent.ErrProviderRate, "Request was throttled.", 0},
		"input":     {422, `{"detail":[{"loc":["x"]}]}`, agent.ErrProviderInput, "", 0},
	} {
		a := newAPI(t, c.status, c.says)
		res, err := a.make(t, agent.ImageRequest{Prompt: "x"})
		if (c.cost == 0) != (res == nil) || c.cost > 0 && !costs(res, c.cost) || !errors.HasCode(err, c.code) || agent.ProviderSaid(err) != c.said {
			t.Errorf("%s: %+v, %v, said %q", name, res, err, agent.ProviderSaid(err))
		}
	}
}

// What the model cannot do is refused before anything is asked.
func TestImagesNotAsked(t *testing.T) {
	a := newAPI(t, http.StatusOK, done("/files/a.png"))
	for name, req := range map[string]agent.ImageRequest{
		"no words":   {},
		"from image": {Prompt: "x", References: []agent.Part{{Type: agent.PartImage, MIME: "image/png", Data: png}}},
		"size":       {Prompt: "x", Size: "4K"},
	} {
		if _, err := a.make(t, req); !errors.HasCode(err, agent.ErrMedia) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(a.calls) != 0 {
		t.Error(a.calls)
	}
}

// What fails in passing while they are made is asked again, never the
// images themselves.
func TestImagesThroughTrouble(t *testing.T) {
	pollEvery = time.Millisecond
	going := `{"id":"p1","status":"processing","output":null}`
	for name, c := range map[string]struct {
		says  []string
		calls int
	}{
		"slow down, server error": {[]string{going, `429!{"detail":"Request was throttled."}`, `502!`, going, done("/files/a.png")}, 5},
		"a file at the second":    {[]string{done("/files/shaky.png")}, 1},
	} {
		a := newAPI(t, http.StatusOK, c.says...)
		a.shaky = 2
		res, err := a.make(t, agent.ImageRequest{Prompt: "x"})
		if err != nil || len(res.Images) != 1 || !costs(res, 0.003) || len(a.calls) != c.calls {
			t.Errorf("%s: %+v %v %v", name, res, err, a.calls)
		}
	}
}

// Images no longer waited for are canceled, and counted: they may be
// charged.
func TestImagesGivenUp(t *testing.T) {
	pollEvery = time.Millisecond
	a := newAPI(t, http.StatusCreated, `{"id":"p1","status":"starting"}`, `503!`)
	res, err := a.make(t, agent.ImageRequest{Prompt: "x", Count: 2})
	if !errors.HasCode(err, agent.ErrProviderUnavailable) || !costs(res, 0.006) || len(a.calls) != 1+tries+1 || a.calls[tries+1] != "POST /predictions/p1/cancel" {
		t.Errorf("%+v %v %v", res, err, a.calls)
	}
}

// So are those of one who stops waiting.
func TestImagesStopped(t *testing.T) {
	pollEvery = time.Hour
	defer func() { pollEvery = time.Millisecond }()
	a := newAPI(t, http.StatusCreated, `{"id":"p1","status":"starting"}`)
	m, err := NewImageMaker(Config{Model: schnell, BaseURL: a.URL, KeyFunc: func(context.Context) (string, error) { return "k", nil }})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	res, err := m.MakeImages(ctx, agent.ImageRequest{Prompt: "x"})
	if !stderrors.Is(err, context.DeadlineExceeded) || !costs(res, 0.003) || len(a.calls) != 2 || a.calls[1] != "POST /predictions/p1/cancel" {
		t.Errorf("%+v %v %v", res, err, a.calls)
	}
}

func TestNewImageMaker(t *testing.T) {
	key := func(context.Context) (string, error) { return "k", nil }
	for i, c := range []struct {
		cfg Config
		ok  bool
	}{
		{Config{Model: schnell, KeyFunc: key}, true},
		{Config{Model: "someone/else", KeyFunc: key}, false},
		{Config{Model: schnell}, false},
		{Config{Model: schnell, KeyFunc: key, BaseURL: "http://example.com"}, false},
		{Config{Model: schnell, KeyFunc: key, BaseURL: "http://example.com", AllowHTTP: true}, true},
	} {
		if m, err := NewImageMaker(c.cfg); (err == nil) != c.ok || c.ok && m.Model() != schnell {
			t.Error(strconv.Itoa(i), err)
		}
	}
}

// 23/12: flux-schnell's images are at a storage no page of Replicate's
// names: any HTTPS address is taken, by the client that reaches the
// public internet alone and has no key.
func TestImagesWhereverTheyAre(t *testing.T) {
	m := &imageMaker{base: DefaultBaseURL, http: &http.Client{}, files: &http.Client{}}
	for _, u := range []string{"https://replicate.delivery/a.png", "https://ai-gateway-outputs.0d37.r2.cloudflarestorage.com/a?X-Amz-Signature=s"} {
		if by, ok := m.clientFor(u); !ok || by != m.files {
			t.Errorf("%s refused", u)
		}
	}
}

// Each model has its own input, price and shapes.
func TestImagesOfMiniMax(t *testing.T) {
	a := newAPI(t, http.StatusCreated, done("/files/a.png", "/files/b.png"))
	m, err := NewImageMaker(Config{Model: "minimax/image-01", BaseURL: a.URL, KeyFunc: func(context.Context) (string, error) { return "k", nil }})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.MakeImages(t.Context(), agent.ImageRequest{Prompt: "x", Aspect: "4:5"}); !errors.HasCode(err, agent.ErrMedia) || len(a.calls) != 0 {
		t.Errorf("a shape it has not: %v %v", err, a.calls)
	}
	res, err := m.MakeImages(t.Context(), agent.ImageRequest{Prompt: "x", Aspect: "3:4", Count: 2})
	if err != nil || len(res.Images) != 2 || !costs(res, 0.02) {
		t.Fatalf("%+v %v", res, err)
	}
	if got, _ := json.Marshal(a.input); string(got) != `{"aspect_ratio":"3:4","number_of_images":2,"prompt":"x"}` {
		t.Errorf("%s", got)
	}
}

// An answer that never comes back may be to images being made: counted.
// With the API not reached, none is.
func TestImagesAnswerLost(t *testing.T) {
	drop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if c, _, err := w.(http.Hijacker).Hijack(); err == nil {
			_ = c.Close()
		}
	}))
	defer drop.Close()
	if res, err := (&api{Server: drop}).make(t, agent.ImageRequest{Prompt: "x"}); err == nil || !costs(res, 0.003) {
		t.Errorf("answer lost: %+v %v", res, err)
	}
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	if res, err := (&api{Server: gone}).make(t, agent.ImageRequest{Prompt: "x"}); err == nil || res != nil {
		t.Errorf("not reached: %+v %v", res, err)
	}
}

// Stopped before anything is asked, nothing is asked nor counted.
func TestImagesStoppedBefore(t *testing.T) {
	a := newAPI(t, http.StatusOK, done("/files/a.png"))
	m, err := NewImageMaker(Config{Model: schnell, BaseURL: a.URL, KeyFunc: func(context.Context) (string, error) { return "k", nil }})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if res, err := m.MakeImages(ctx, agent.ImageRequest{Prompt: "x"}); !stderrors.Is(err, context.Canceled) || res != nil || len(a.calls) != 0 {
		t.Errorf("stopped before: %+v %v", res, err)
	}
}

// The storage's refusal is told as its own, never as the key's or the
// model's; one inside this network is not tried twice.
func TestImageNotTaken(t *testing.T) {
	pollEvery = time.Hour // a second try would hang
	defer func() { pollEvery = time.Millisecond }()
	for _, file := range []string{"/files/missing.png", "https://10.0.0.1/a.png"} {
		a := newAPI(t, http.StatusOK, done(file))
		_, err := a.make(t, agent.ImageRequest{Prompt: "x"})
		if !errors.HasCode(err, agent.ErrProviderResponse) || !strings.Contains(err.Error(), "the image was made") {
			t.Errorf("%s: %v", file, err)
		}
	}
}

// Regression: extra URLs beyond req.Count are neither downloaded nor charged,
// and non-web image formats (BMP) are refused.
func TestImagesCappedAndAllowedMIME(t *testing.T) {
	a := newAPI(t, http.StatusOK, done("/files/a.png", "/files/b.png", "/files/c.png"))
	res, err := a.make(t, agent.ImageRequest{Prompt: "x", Count: 1})
	if err != nil || len(res.Images) != 1 || !costs(res, 0.003) {
		t.Fatalf("got %d images cost=%v err=%v", len(res.Images), res.Usage.Cost, err)
	}
	bmp := append([]byte("BM"), make([]byte, 32)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/files/a.bmp" {
			_, _ = w.Write(bmp)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, done("/files/a.bmp"))
	}))
	defer srv.Close()
	if _, err := (&api{Server: srv}).make(t, agent.ImageRequest{Prompt: "x"}); !errors.HasCode(err, agent.ErrProviderResponse) {
		t.Fatalf("BMP accepted: %v", err)
	}
}
