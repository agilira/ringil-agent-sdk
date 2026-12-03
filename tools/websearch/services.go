// services.go: Tavily, Brave, Exa, Perplexity and SerpApi, as their docs say them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package websearch

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/httpcall"
	"github.com/agilira/ringil-agent-sdk/internal/safehttp"
)

// The services' own addresses (docs read 03/12/2026).
const (
	TavilyURL     = "https://api.tavily.com"
	BraveURL      = "https://api.search.brave.com"
	ExaURL        = "https://api.exa.ai"
	PerplexityURL = "https://api.perplexity.ai"
	SerpAPIURL    = "https://serpapi.com"
)

// service is one search service: how its request is made and its answer
// read.
type service struct {
	name    string
	base    string
	key     func(ctx context.Context) (string, error)
	client  *http.Client
	timeout time.Duration
	// request is the search's request, the key in its header
	request func(ctx context.Context, base, key, query string, max int) (*http.Request, error)
	parse   func(body []byte) ([]Result, error)
	// refused is the service's own word for a key refused or a quota
	// spent, in an answer that is not 2xx; nil when it says it with the
	// usual statuses
	refused func(status int, body []byte) error
	// verify checks the key; nil: a search of one result
	verify func(ctx context.Context, s *service) error
}

func newService(name, base string, cfg Config) (*service, error) {
	base = strings.TrimRight(cmp.Or(cfg.BaseURL, base), "/")
	if err := safehttp.CheckURL(base, cfg.AllowHTTP); err != nil {
		return nil, errors.Wrap(err, ErrConfig, name+": bad address")
	}
	if cfg.Key == nil {
		return nil, errors.New(ErrConfig, name+": no key")
	}
	return &service{name: name, base: base, key: cfg.Key, client: safehttp.Client(cfg.Client, nil, maxBody, false),
		timeout: cmp.Or(cfg.Timeout, DefaultTimeout)}, nil
}

func (s *service) Name() string { return s.name }

func (s *service) Search(ctx context.Context, query string, max int) ([]Result, error) {
	if max <= 0 {
		max = DefaultResults
	}
	body, err := s.call(ctx, func(ctx context.Context, key string) (*http.Request, error) {
		return s.request(ctx, s.base, key, query, max)
	})
	if err != nil {
		return nil, err
	}
	results, err := s.parse(body)
	if err != nil {
		return nil, errors.Wrap(err, agent.ErrProviderResponse, s.name+": answer not understood").
			WithUserMessage("The search service gave an answer that is not understood.")
	}
	if len(results) > max {
		results = results[:max]
	}
	return results, nil
}

// call sends the request made with the key and returns the body of a 2xx,
// in the service's time: past it, the service is unavailable (the run's
// own end stays the run's).
func (s *service) call(parent context.Context, make func(ctx context.Context, key string) (*http.Request, error)) ([]byte, error) {
	ctx, cancel := context.WithTimeout(parent, s.timeout)
	defer cancel()
	key, err := s.key(ctx)
	if err != nil || key == "" {
		return nil, errors.New(agent.ErrProviderAuth, s.name+": no key").
			WithUserMessage("The search service has no key: set it in Settings.")
	}
	req, err := make(ctx, key)
	if err != nil {
		return nil, errors.Wrap(withoutQuery(err), agent.ErrProviderConfig, s.name+": request not built")
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, httpcall.NetworkError(parent, withoutQuery(err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return nil, s.statusError(resp)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, httpcall.NetworkError(parent, withoutQuery(err))
	}
	return body, nil
}

// withoutQuery is err without its address's query: a service that takes
// its key there (SerpApi) never has it in an error, nor in a log.
func withoutQuery(err error) error {
	ue, ok := err.(*url.Error)
	if !ok {
		return err
	}
	c := *ue
	c.URL = ""
	if u, perr := url.Parse(ue.URL); perr == nil {
		u.RawQuery, u.Fragment = "", ""
		c.URL = u.String()
	}
	return &c
}

// statusError is a refusal, the service's own words first.
func (s *service) statusError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if s.refused != nil {
		if err := s.refused(resp.StatusCode, body); err != nil {
			return err
		}
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	return httpcall.StatusError(resp)
}

// Verify checks a service's key: its free check where it has one, else a
// search of one result (its smallest price).
func Verify(ctx context.Context, s Service) error {
	if sv, ok := s.(*service); ok && sv.verify != nil {
		return sv.verify(ctx, sv)
	}
	_, err := s.Search(ctx, "weather", 1)
	return err
}

func keyRefused(name string) error {
	return errors.New(agent.ErrProviderAuth, name+": key refused").WithUserMessage("The search service refused the key.")
}

func quotaSpent(name string) error {
	return errors.New(agent.ErrProviderRate, name+": quota spent").
		WithUserMessage("The search service's credit or plan limit is spent.")
}

func jsonRequest(ctx context.Context, endpoint string, body any, header http.Header) (*http.Request, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header = header
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	return req, nil
}

func bearer(key string) http.Header { return http.Header{"Authorization": {"Bearer " + key}} }

// NewTavily is Tavily's search: POST /search, basic depth (one credit).
func NewTavily(cfg Config) (Service, error) {
	s, err := newService("tavily", TavilyURL, cfg)
	if err != nil {
		return nil, err
	}
	s.request = func(ctx context.Context, base, key, query string, max int) (*http.Request, error) {
		return jsonRequest(ctx, base+"/search", map[string]any{"query": query, "max_results": max,
			"search_depth": "basic", "include_published_date": true}, bearer(key))
	}
	s.parse = func(body []byte) ([]Result, error) {
		var out struct {
			Results []struct {
				Title, URL, Content string
				PublishedDate       string `json:"published_date"`
			} `json:"results"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			return nil, err
		}
		list := make([]Result, 0, len(out.Results))
		for _, r := range out.Results {
			list = append(list, Result{Title: r.Title, URL: r.URL, Text: r.Content, Date: r.PublishedDate})
		}
		return list, nil
	}
	s.refused = func(status int, _ []byte) error {
		if status >= 432 && status <= 434 { // key, pay-as-you-go or flex limit
			return quotaSpent(s.name)
		}
		return nil
	}
	s.verify = func(ctx context.Context, s *service) error { // GET /usage: free
		_, err := s.call(ctx, func(ctx context.Context, key string) (*http.Request, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/usage", nil)
			if err == nil {
				req.Header = bearer(key)
			}
			return req, err
		})
		return err
	}
	return s, nil
}

// markup is Brave's highlight of the words searched; the rest of the text
// is the page's, its entities escaped.
var markup = regexp.MustCompile(`(?i)</?(strong|b|em)>`)

func braveText(s string) string { return html.UnescapeString(markup.ReplaceAllString(s, "")) }

// NewBrave is Brave's web search: GET /res/v1/web/search.
func NewBrave(cfg Config) (Service, error) {
	s, err := newService("brave", BraveURL, cfg)
	if err != nil {
		return nil, err
	}
	s.request = func(ctx context.Context, base, key, query string, max int) (*http.Request, error) {
		q := url.Values{"q": {query}, "count": {strconv.Itoa(max)}}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/res/v1/web/search?"+q.Encode(), nil)
		if err == nil {
			req.Header = http.Header{"X-Subscription-Token": {key}, "Accept": {"application/json"}}
		}
		return req, err
	}
	s.parse = func(body []byte) ([]Result, error) {
		var out struct {
			Web struct {
				Results []struct {
					Title, URL, Description string
					Extra                   []string `json:"extra_snippets"`
					PageAge                 string   `json:"page_age"`
				} `json:"results"`
			} `json:"web"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			return nil, err
		}
		list := make([]Result, 0, len(out.Web.Results))
		for _, r := range out.Web.Results {
			text := strings.Join(append([]string{r.Description}, r.Extra...), "\n")
			list = append(list, Result{Title: braveText(r.Title), URL: r.URL, Text: braveText(text), Date: r.PageAge})
		}
		return list, nil
	}
	s.refused = func(_ int, body []byte) error { // its code says it, whatever the status (422 for a bad key)
		var out struct {
			Error struct{ Code string } `json:"error"`
		}
		_ = json.Unmarshal(body, &out)
		switch out.Error.Code {
		case "SUBSCRIPTION_TOKEN_INVALID", "SUBSCRIPTION_NOT_FOUND":
			return keyRefused(s.name)
		case "QUOTA_LIMITED", "USAGE_LIMIT_EXCEEDED", "CREDIT_EXHAUSTED":
			return quotaSpent(s.name)
		}
		return nil
	}
	return s, nil
}

// NewExa is Exa's search: POST /search, its text cut to what is read.
func NewExa(cfg Config) (Service, error) {
	s, err := newService("exa", ExaURL, cfg)
	if err != nil {
		return nil, err
	}
	s.request = func(ctx context.Context, base, key, query string, max int) (*http.Request, error) {
		return jsonRequest(ctx, base+"/search", map[string]any{"query": query, "numResults": max, "type": "auto",
			"contents": map[string]any{"text": map[string]any{"maxCharacters": maxText}}}, http.Header{"X-Api-Key": {key}})
	}
	s.parse = func(body []byte) ([]Result, error) {
		var out struct {
			Results []struct{ Title, URL, Text, PublishedDate string } `json:"results"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			return nil, err
		}
		list := make([]Result, 0, len(out.Results))
		for _, r := range out.Results {
			list = append(list, Result{Title: r.Title, URL: r.URL, Text: r.Text, Date: r.PublishedDate})
		}
		return list, nil
	}
	return s, nil
}

// NewPerplexity is Perplexity's Search API: POST /search.
func NewPerplexity(cfg Config) (Service, error) {
	s, err := newService("perplexity", PerplexityURL, cfg)
	if err != nil {
		return nil, err
	}
	s.request = func(ctx context.Context, base, key, query string, max int) (*http.Request, error) {
		return jsonRequest(ctx, base+"/search", map[string]any{"query": query, "max_results": max}, bearer(key))
	}
	s.parse = func(body []byte) ([]Result, error) {
		var out struct {
			Results []struct{ Title, URL, Snippet, Date string } `json:"results"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			return nil, err
		}
		list := make([]Result, 0, len(out.Results))
		for _, r := range out.Results {
			list = append(list, Result{Title: r.Title, URL: r.URL, Text: r.Snippet, Date: r.Date})
		}
		return list, nil
	}
	return s, nil
}

// NewSerpAPI is SerpApi's Google search: GET /search.json, its key in the
// address as its docs want (never in an error: withoutQuery); its own
// count of searches, GET /account.json, is free (docs read 03/12).
func NewSerpAPI(cfg Config) (Service, error) {
	s, err := newService("serpapi", SerpAPIURL, cfg)
	if err != nil {
		return nil, err
	}
	s.request = func(ctx context.Context, base, key, query string, _ int) (*http.Request, error) {
		q := url.Values{"engine": {"google"}, "q": {query}, "api_key": {key}}
		return getJSON(ctx, base+"/search.json?"+q.Encode())
	}
	s.parse = func(body []byte) ([]Result, error) {
		var out struct {
			Organic []struct{ Title, Link, Snippet, Date string } `json:"organic_results"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			return nil, err
		}
		list := make([]Result, 0, len(out.Organic))
		for _, r := range out.Organic {
			list = append(list, Result{Title: r.Title, URL: r.Link, Text: r.Snippet, Date: r.Date})
		}
		return list, nil
	}
	s.refused = serpRefused
	s.verify = serpVerify
	return s, nil
}

// serpRefused is SerpApi's own word: a key refused, its searches spent
// (429 also says the hour's limit, waited out as any).
func serpRefused(status int, body []byte) error {
	var out struct{ Error string }
	_ = json.Unmarshal(body, &out)
	switch {
	case status == http.StatusUnauthorized || strings.Contains(out.Error, "Invalid API key"):
		return keyRefused("serpapi")
	case strings.Contains(out.Error, "run out of searches"):
		return quotaSpent("serpapi")
	}
	return nil
}

// serpVerify reads the account, free: the key is good, its searches may
// be spent, which is said (audit 03/12).
func serpVerify(ctx context.Context, s *service) error {
	body, err := s.call(ctx, func(ctx context.Context, key string) (*http.Request, error) {
		return getJSON(ctx, s.base+"/account.json?"+url.Values{"api_key": {key}}.Encode())
	})
	if err != nil {
		return err
	}
	var acct struct {
		Left *int `json:"total_searches_left"`
	}
	if json.Unmarshal(body, &acct) == nil && acct.Left != nil && *acct.Left <= 0 {
		return quotaSpent(s.name)
	}
	return nil
}

func getJSON(ctx context.Context, endpoint string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err == nil {
		req.Header = http.Header{"Accept": {"application/json"}}
	}
	return req, err
}
