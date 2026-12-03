// gemini.go: provider for Google's Gemini models, on their own API
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package gemini is an [agent.Provider] for Google's Gemini models on the
// Gemini API's Interactions API (POST /v1beta/interactions), Google's
// main one: generateContent is its legacy API, and the OpenAI-compatible
// one has no speech, transcription or the model's own search (02/12).
// The same package gives an [agent.QueryEmbedder] (batchEmbedContents:
// embeddings are not in Interactions), an [agent.Synthesizer] and an
// [agent.Transcriber].
//
// Every call is stateless (store false): the whole conversation goes each
// time, as with the other providers, and Google keeps none of it. Gemini
// thinks before it answers: its thinking comes back as thought steps with
// a signature, kept as reasoning parts, and goes back with its turn, as
// the API wants. A tool call that another model made has no thought of
// Gemini's before it, which the API refuses: it gets the API's marker
// that skips the check (measured 02/12).
//
// Gemini takes no sampling parameters (its newer models ignore them, and
// will refuse them): a request's Temperature is not sent.
//
// Safe defaults, all configurable: HTTPS except towards loopback,
// redirects never followed, response bodies bounded, upstream error
// bodies never returned, streams that stall are cut, no retries of its
// own (provider/retry does it).
package gemini

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

// DefaultBaseURL is the Gemini API.
const DefaultBaseURL = "https://generativelanguage.googleapis.com/v1beta"

// DefaultStallTimeout is how long a response body may stay silent before
// the call is treated as interrupted.
const DefaultStallTimeout = 5 * time.Minute

// Config configures the providers of this package.
type Config struct {
	// Model is the model ID, e.g. gemini-3.8-flash.
	Model string
	// BaseURL is the API root; empty is DefaultBaseURL.
	BaseURL string
	// APIKey is the key, sent as x-goog-api-key.
	APIKey string
	// KeyFunc, when set, is called for every request and wins over APIKey:
	// the hook for keyrings, vaults and rotating credentials.
	KeyFunc func(context.Context) (string, error)
	// ContextWindow is reported by Info, in tokens; zero means unknown.
	ContextWindow int
	// MaxTokens is used when a request does not set its own; zero leaves
	// the model's own limit.
	MaxTokens int
	// Effort is how much the model thinks: minimal, low, medium, high or
	// xhigh (each model takes some); empty is the model's default.
	Effort string
	// AllowHTTP permits plain HTTP towards any host. Without it plain HTTP
	// is accepted only towards loopback.
	AllowHTTP bool
	// Client is the HTTP client to use. It is copied and its copy never
	// follows redirects, so a redirect cannot carry the key elsewhere.
	Client *http.Client
	// Dimensions asks embeddings of this many dimensions (128 to 3072);
	// zero is the model's own. Only NewEmbedder uses it.
	Dimensions int
	// StallTimeout cuts a response body that stays silent for this long.
	// Zero means DefaultStallTimeout; negative disables the check.
	StallTimeout time.Duration
}

var efforts = map[string]bool{"": true, "minimal": true, "low": true, "medium": true, "high": true, "xhigh": true}

// client is what every provider of the package shares: where, with
// which key, and how.
type client struct {
	cfg   Config
	base  string
	http  *http.Client
	stall time.Duration
	// service names the API in the reasoning parts' source (google,
	// vertex); home is its default address.
	service, home string
}

// provider talks to one Gemini model.
type provider struct {
	*client
	rounds *rounds[step]
}

var _ agent.Provider = (*provider)(nil)

// New validates cfg and returns a provider.
func New(cfg Config) (agent.Provider, error) {
	c, err := newClient(cfg, "google", DefaultBaseURL)
	if err != nil {
		return nil, err
	}
	return &provider{client: c, rounds: newRounds[step]()}, nil
}

// Info implements [agent.Provider].
func (p *provider) Info() agent.ModelInfo {
	return agent.ModelInfo{Name: p.cfg.Model, ContextWindow: p.cfg.ContextWindow, OwnSearch: OwnSearch(p.cfg.Model)}
}

func newClient(cfg Config, service, home string) (*client, error) {
	if err := checkSettings(cfg); err != nil {
		return nil, err
	}
	base, err := baseURL(cmpOr(cfg.BaseURL, home), cfg.AllowHTTP)
	if err != nil {
		return nil, err
	}
	stall := cfg.StallTimeout
	if stall == 0 {
		stall = DefaultStallTimeout
	}
	return &client{cfg: cfg, base: base, http: noRedirectClient(cfg.Client), stall: stall, service: service, home: home}, nil
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func configError(msg string) error { return errors.New(agent.ErrProviderConfig, msg) }

func checkSettings(cfg Config) error {
	switch {
	case strings.TrimSpace(cfg.Model) == "" || strings.ContainsAny(cfg.Model, "/?#:% ") || !validHeaderValue(cfg.Model):
		return configError("model is required, a name without / ? # : % or spaces")
	case !inRange(cfg.MaxTokens, cfg.ContextWindow, cfg.Dimensions, maxDims-cfg.Dimensions):
		return configError("max tokens, context window and dimensions cannot be negative (nor dimensions too many)")
	case !efforts[cfg.Effort]:
		return configError("effort is minimal, low, medium, high or xhigh")
	case !validHeaderValue(cfg.APIKey):
		return configError("API key contains control characters")
	case cfg.APIKey == "" && cfg.KeyFunc == nil:
		return configError("an API key or a KeyFunc is required")
	}
	return nil
}

// inRange: none of ns is negative.
func inRange(ns ...int) bool {
	for _, n := range ns {
		if n < 0 {
			return false
		}
	}
	return true
}

func baseURL(raw string, allowHTTP bool) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", configError("base URL does not parse")
	}
	if u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return "", configError("base URL needs a host and no credentials, query or fragment")
	}
	if err := checkScheme(u, allowHTTP); err != nil {
		return "", err
	}
	u.RawPath = ""
	return strings.TrimRight(u.String(), "/"), nil
}

func checkScheme(u *url.URL, allowHTTP bool) error {
	switch {
	case u.Scheme == "https":
		return nil
	case u.Scheme == "http" && (allowHTTP || isLoopback(u.Hostname())):
		return nil
	case u.Scheme == "http":
		return configError("plain HTTP to a non-loopback host needs AllowHTTP")
	}
	return configError("base URL scheme must be http or https")
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func validHeaderValue(value string) bool {
	for _, r := range value {
		if r < ' ' && r != '\t' || r == 0x7f {
			return false
		}
	}
	return true
}

func noRedirectClient(base *http.Client) *http.Client {
	c := &http.Client{}
	if base != nil {
		copied := *base
		c = &copied
	}
	// A redirect would resend the prompt, and the key, to a host the
	// operator never configured.
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}

// apiKey is the key for one request.
func (c *client) apiKey(ctx context.Context) (string, error) {
	if c.cfg.KeyFunc == nil {
		return c.cfg.APIKey, nil
	}
	key, err := c.cfg.KeyFunc(ctx)
	switch {
	case err != nil:
		return "", errors.Wrap(err, agent.ErrProviderAuth, "key source failed")
	case key == "":
		return "", errors.New(agent.ErrProviderAuth, "key source returned no key")
	case !validHeaderValue(key):
		return "", errors.New(agent.ErrProviderAuth, "key source returned control characters")
	}
	return key, nil
}

// source marks the reasoning parts this model made, at this endpoint:
// thinking goes back only to the model and the service that wrote it.
func (c *client) source() string {
	if c.base == c.home {
		return c.service + ":" + c.cfg.Model
	}
	return c.service + ":" + c.cfg.Model + "@" + c.base
}
