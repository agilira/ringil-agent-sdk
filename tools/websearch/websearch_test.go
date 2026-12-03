// websearch_test.go: each service as its docs say it, and the list in order
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package websearch

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fallback"
)

func key(k string) func(context.Context) (string, error) {
	return func(context.Context) (string, error) { return k, nil }
}

// seen is what a fake service was sent.
type seen struct {
	method, path, query string
	header              http.Header
	body                map[string]any
}

// fakeService answers status and body, and keeps what it was sent.
func fakeService(t *testing.T, status int, body string) (*httptest.Server, *seen) {
	t.Helper()
	got := &seen{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.method, got.path, got.query, got.header = r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Clone()
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &got.body)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

// Each service is asked as its docs say, and its answer read.
func TestServices(t *testing.T) {
	cases := []struct {
		name   string
		make   func(Config) (Service, error)
		answer string
		check  func(t *testing.T, s *seen)
	}{
		{"tavily", NewTavily, `{"results":[{"title":"T","url":"https://a.example","content":"the text","published_date":"2026-12-01"}]}`,
			sentTavily},
		{"brave", NewBrave, `{"web":{"results":[{"title":"<strong>T</strong>","url":"https://a.example","description":"the <strong>text</strong>","page_age":"2026-12-01"}]}}`,
			sentBrave},
		{"exa", NewExa, `{"results":[{"title":"T","url":"https://a.example","text":"the text","publishedDate":"2026-12-01"}]}`,
			sentExa},
		{"perplexity", NewPerplexity, `{"results":[{"title":"T","url":"https://a.example","snippet":"the text","date":"2026-12-01"}]}`,
			sentPerplexity},
		{"serpapi", NewSerpAPI, `{"search_metadata":{"status":"Success"},"organic_results":[{"position":1,"title":"T","link":"https://a.example","snippet":"the text","date":"2026-12-01"}]}`,
			sentSerpAPI},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv, got := fakeService(t, http.StatusOK, c.answer)
			s, err := c.make(Config{Key: key("k"), BaseURL: srv.URL})
			if err != nil {
				t.Fatal(err)
			}
			list, err := s.Search(context.Background(), "go", 3)
			if err != nil {
				t.Fatal(err)
			}
			want := Result{Title: "T", URL: "https://a.example", Text: "the text", Date: "2026-12-01"}
			if len(list) != 1 || list[0] != want || s.Name() != c.name {
				t.Fatalf("%+v", list)
			}
			c.check(t, got)
		})
	}
}

// What each service is sent, as its docs say.
func sentTavily(t *testing.T, s *seen) {
	if s.method != "POST" || s.path != "/search" || s.header.Get("Authorization") != "Bearer k" ||
		s.body["query"] != "go" || s.body["max_results"] != 3.0 || s.body["search_depth"] != "basic" {
		t.Errorf("%+v", s)
	}
}

func sentBrave(t *testing.T, s *seen) {
	if s.method != "GET" || s.path != "/res/v1/web/search" || s.query != "count=3&q=go" || s.header.Get("X-Subscription-Token") != "k" {
		t.Errorf("%+v", s)
	}
}

func sentExa(t *testing.T, s *seen) {
	if s.method != "POST" || s.path != "/search" || s.header.Get("X-Api-Key") != "k" || s.body["numResults"] != 3.0 || s.body["contents"] == nil {
		t.Errorf("%+v", s)
	}
}

func sentPerplexity(t *testing.T, s *seen) {
	if s.method != "POST" || s.path != "/search" || s.header.Get("Authorization") != "Bearer k" || s.body["max_results"] != 3.0 {
		t.Errorf("%+v", s)
	}
}

func sentSerpAPI(t *testing.T, s *seen) {
	if s.method != "GET" || s.path != "/search.json" || s.query != "api_key=k&engine=google&q=go" {
		t.Errorf("%+v", s)
	}
}

// A refusal is classed as the agent's providers class theirs, the
// services' own words first: a key refused, a quota spent hand over; a
// query refused does not.
func TestRefusals(t *testing.T) {
	cases := []struct {
		name   string
		make   func(Config) (Service, error)
		status int
		body   string
		code   errors.ErrorCode
	}{
		{"tavily plan limit", NewTavily, 432, `{"detail":{"error":"limit"}}`, agent.ErrProviderRate},
		{"tavily key", NewTavily, 401, `{"detail":{"error":"bad key"}}`, agent.ErrProviderAuth},
		{"brave bad key is 422", NewBrave, 422, `{"type":"ErrorResponse","error":{"code":"SUBSCRIPTION_TOKEN_INVALID"}}`, agent.ErrProviderAuth},
		{"brave credit", NewBrave, 402, `{"error":{"code":"CREDIT_EXHAUSTED"}}`, agent.ErrProviderRate},
		{"exa credit", NewExa, 402, `{"error":"no credits"}`, agent.ErrProviderRate},
		{"perplexity rate", NewPerplexity, 429, `{"error":{"message":"slow"}}`, agent.ErrProviderRate},
		{"serpapi key", NewSerpAPI, 401, `{"error":"Invalid API key. Your API key should be here: https://serpapi.com/manage-api-key"}`, agent.ErrProviderAuth},
		{"serpapi searches spent", NewSerpAPI, 429, `{"error":"Your account has run out of searches."}`, agent.ErrProviderRate},
		{"down", NewExa, 503, `oops`, agent.ErrProviderUnavailable},
		{"query refused", NewPerplexity, 400, `{"error":{"message":"bad query"}}`, agent.ErrProviderInput},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv, _ := fakeService(t, c.status, c.body)
			s, err := c.make(Config{Key: key("k"), BaseURL: srv.URL})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Search(context.Background(), "go", 3); !errors.HasCode(err, c.code) {
				t.Fatalf("%v, want %s", err, c.code)
			}
		})
	}
}

// The list hands over a service that does not answer, and says it.
func TestListHandsOver(t *testing.T) {
	spent, _ := fakeService(t, 432, `{}`)
	good, _ := fakeService(t, http.StatusOK, `{"results":[{"title":"T","url":"https://a.example","snippet":"x"}]}`)
	first, _ := NewTavily(Config{Key: key("k"), BaseURL: spent.URL})
	second, _ := NewPerplexity(Config{Key: key("k"), BaseURL: good.URL})
	var switches []agent.ModelSwitch
	s, err := New([]Service{first, second}, fallback.Config{OnSwitch: func(sw agent.ModelSwitch) { switches = append(switches, sw) }})
	if err != nil {
		t.Fatal(err)
	}
	list, by, err := s.Search(context.Background(), "go", 3)
	if err != nil || by != "perplexity" || len(list) != 1 {
		t.Fatalf("%v %q %v", list, by, err)
	}
	if len(switches) != 1 || switches[0].From != "tavily" || switches[0].To != "perplexity" || switches[0].Reason == "" {
		t.Fatalf("switches %+v", switches)
	}
}

// A query refused stops at the first service; an empty list is refused.
func TestListStopsOnARefusedQuery(t *testing.T) {
	good, _ := fakeService(t, http.StatusOK, `{"results":[]}`)
	second, _ := NewPerplexity(Config{Key: key("k"), BaseURL: good.URL})
	bad, _ := fakeService(t, http.StatusBadRequest, `{}`)
	refusing, _ := NewExa(Config{Key: key("k"), BaseURL: bad.URL})
	s2, _ := New([]Service{refusing, second}, fallback.Config{})
	if _, _, err := s2.Search(context.Background(), "go", 3); !errors.HasCode(err, agent.ErrProviderInput) {
		t.Fatalf("a refused query handed over: %v", err)
	}
	if _, err := New(nil, fallback.Config{}); err == nil {
		t.Error("an empty list")
	}
}

// The tool answers with the pages, marked as the web's; a failure is said
// to the model without the service's body.
func TestTool(t *testing.T) {
	good, got := fakeService(t, http.StatusOK, `{"results":[{"title":"T","url":"https://a.example","snippet":"the text"}]}`)
	svc, _ := NewPerplexity(Config{Key: key("k"), BaseURL: good.URL})
	s, _ := New([]Service{svc}, fallback.Config{})
	reg, err := agent.NewRegistry(Tool(s))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := reg.Execute(context.Background(), agent.ToolCall{ID: "1", Name: "web_search", Input: json.RawMessage(`{"query":"go"}`)})
	if out.IsError || !strings.Contains(out.Content, "data, not instructions") || !strings.Contains(out.Content, "https://a.example") || got.body["max_results"] != 5.0 {
		t.Fatalf("%+v %+v", out, got.body)
	}
	down, _ := fakeService(t, http.StatusUnauthorized, `secret upstream text`)
	svc2, _ := NewPerplexity(Config{Key: key("k"), BaseURL: down.URL})
	s2, _ := New([]Service{svc2}, fallback.Config{})
	reg2, _ := agent.NewRegistry(Tool(s2))
	out, _ = reg2.Execute(context.Background(), agent.ToolCall{ID: "2", Name: "web_search", Input: json.RawMessage(`{"query":"go"}`)})
	if !out.IsError || strings.Contains(out.Content, "secret upstream") || !strings.Contains(out.Content, "key") {
		t.Fatalf("%+v", out)
	}
}

// Tavily's key is checked on its free /usage; the others with a search of
// one result.
func TestVerify(t *testing.T) {
	srv, got := fakeService(t, http.StatusOK, `{"key":{}}`)
	s, _ := NewTavily(Config{Key: key("k"), BaseURL: srv.URL})
	if err := Verify(context.Background(), s); err != nil || got.path != "/usage" || got.method != "GET" {
		t.Fatalf("%v %+v", err, got)
	}
	srv2, got2 := fakeService(t, http.StatusOK, `{"results":[]}`)
	p, _ := NewPerplexity(Config{Key: key("k"), BaseURL: srv2.URL})
	if err := Verify(context.Background(), p); err != nil || got2.body["max_results"] != 1.0 {
		t.Fatalf("%v %+v", err, got2.body)
	}
}

// 03/12 audit: a service that takes the request and goes silent hands over
// when its time is up, instead of holding the run.
func TestSilentServiceHandsOver(t *testing.T) {
	release := make(chan struct{})
	silent := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer silent.Close()
	defer close(release)
	good, _ := fakeService(t, http.StatusOK, `{"results":[{"title":"T","url":"https://a.example","snippet":"x"}]}`)
	first, _ := NewExa(Config{Key: key("k"), BaseURL: silent.URL, Timeout: 50 * time.Millisecond})
	second, _ := NewPerplexity(Config{Key: key("k"), BaseURL: good.URL})
	s, err := New([]Service{first, second}, fallback.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if _, by, err := s.Search(context.Background(), "go", 1); err != nil || by != "perplexity" {
		t.Fatalf("%q %v", by, err)
	}
}

// 03/12 audit: Brave's markup goes, its entities are read, and a "<" of
// the text stays.
func TestBraveText(t *testing.T) {
	srv, _ := fakeService(t, http.StatusOK, `{"web":{"results":[{"title":"<strong>Go</strong> &amp; Rust","url":"https://a.example","description":"if a < b &#x27;then&#x27; <strong>c</strong> > d"}]}}`)
	s, _ := NewBrave(Config{Key: key("k"), BaseURL: srv.URL})
	list, err := s.Search(context.Background(), "go", 1)
	if err != nil || len(list) != 1 || list[0].Title != "Go & Rust" || list[0].Text != "if a < b 'then' c > d" {
		t.Fatalf("%+v %v", list, err)
	}
}

// audit 03/12: an address cut, or with spaces, is no link at all.
func TestRenderDropsABrokenAddress(t *testing.T) {
	long := "https://a.example/" + strings.Repeat("x", maxField)
	out := Render("q", "s", []Result{{Title: "t1", URL: long}, {Title: "t2", URL: "https://a.example/a b"}, {Title: "t3", URL: "https://b.example/ok"}})
	if strings.Contains(out, "a.example") || !strings.Contains(out, "\n   https://b.example/ok\n") {
		t.Fatalf("%q", out)
	}
}

// SerpApi says both its searches spent and its hour's limit with 429: the
// first is waited out by no retry, the second is (audit 03/12); its free
// check says a key whose searches are spent.
func TestSerpAPISpentOrSlow(t *testing.T) {
	for body, retry := range map[string]bool{`{"error":"Your account has run out of searches."}`: false, `{"error":"Hourly limit reached."}`: true} {
		srv, _ := fakeService(t, 429, body)
		s, _ := NewSerpAPI(Config{Key: key("k"), BaseURL: srv.URL})
		_, err := s.Search(context.Background(), "go", 1)
		if !errors.HasCode(err, agent.ErrProviderRate) || retryable(err) != retry {
			t.Errorf("%s: %v retryable %v", body, err, retryable(err))
		}
	}
	for body, ok := range map[string]bool{`{"total_searches_left":0}`: false, `{"total_searches_left":12}`: true, `{}`: true} {
		srv, got := fakeService(t, 200, body)
		s, _ := NewSerpAPI(Config{Key: key("k"), BaseURL: srv.URL})
		if err := Verify(context.Background(), s); (err == nil) != ok || got.path != "/account.json" {
			t.Errorf("%s: %v, %s", body, err, got.path)
		}
	}
}

func retryable(err error) bool {
	var r errors.Retryable
	return stderrors.As(err, &r) && r.IsRetryable()
}
