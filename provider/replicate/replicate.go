// replicate.go: images made by the models Replicate runs
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package replicate is an [agent.ImageMaker] for the image models
// Replicate runs (POST /v1/models/{owner}/{name}/predictions). Each model
// there has an input of its own: the package makes images with those it
// knows ([Models]), and refuses the others.
//
// Replicate says no call's cost: it charges these models by the image, at
// the price of their page, and nothing for a call that fails. The result's
// Usage.Cost is that price for the images made; and for those asked, when
// how it ended is not known (stopped, no answer any more): they may be
// charged, and a budget had better count one too many.
//
// Safe defaults: HTTPS except towards loopback, redirects never followed,
// response bodies bounded, the key sent to the API alone and never to
// where the images are. Those are wherever the API says, over HTTPS and on
// the public internet: replicate.delivery in its documentation, a storage
// of Cloudflare's for flux-schnell (23/12), so no host is counted on.
package replicate

import (
	"bytes"
	"context"
	"encoding/json"
	stderrors "errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/httpcall"
	"github.com/agilira/ringil-agent-sdk/internal/safehttp"
)

// DefaultBaseURL is Replicate's API.
const DefaultBaseURL = "https://api.replicate.com/v1"

const (
	// maxReply bounds a prediction, maxImage an image.
	maxReply = 1 << 20
	maxImage = 32 << 20
	// makeTimeout is how long a call's images may take; the API is told to
	// stop then too (its Cancel-After).
	makeTimeout = 3 * time.Minute
	cancelAfter = "3m"
	// tries is how many times in a row a free question (how it goes, a
	// file made) is asked when it fails in passing.
	tries = 5
	// cancelTime is the most a cancel may take.
	cancelTime = 3 * time.Second
)

// pollEvery is how often the images are asked after, a variable for the
// tests. The API is never asked to hold the request open for them (its
// Prefer: wait): it answers at once, with the id to cancel by.
var pollEvery = time.Second

// Config configures an ImageMaker.
type Config struct {
	// Model is the model, one of Models ("black-forest-labs/flux-schnell").
	Model string
	// BaseURL is the API root; empty is DefaultBaseURL.
	BaseURL string
	// KeyFunc gives the API token, for every request.
	KeyFunc func(context.Context) (string, error)
	// AllowHTTP permits plain HTTP towards any host; without it, towards
	// loopback only.
	AllowHTTP bool
	// Client is the HTTP client to use. It is copied, and its copy never
	// follows redirects.
	Client *http.Client
}

// model is how a model of Replicate's is asked, and paid.
type model struct {
	// perImage is an image's price in US dollars, from the model's page.
	perImage float64
	// aspects are the shapes it takes.
	aspects []string
	// input is its input for req, checked already.
	input func(req agent.ImageRequest) map[string]any
}

// models are those known, from their schemas (23/12).
var models = map[string]model{
	"black-forest-labs/flux-schnell": {perImage: 0.003, aspects: agent.ImageAspects, input: func(req agent.ImageRequest) map[string]any {
		in := map[string]any{"prompt": req.Prompt, "num_outputs": req.Images(), "output_format": "png"}
		if req.Aspect != "" {
			in["aspect_ratio"] = req.Aspect
		}
		return in
	}},
	// its one image to start from is a person's face to keep, not an image
	// to change: not offered as one
	"minimax/image-01": {perImage: 0.01, aspects: []string{"1:1", "16:9", "4:3", "3:2", "2:3", "3:4", "9:16", "21:9"}, input: func(req agent.ImageRequest) map[string]any {
		in := map[string]any{"prompt": req.Prompt, "number_of_images": req.Images()}
		if req.Aspect != "" {
			in["aspect_ratio"] = req.Aspect
		}
		return in
	}},
}

// Models are the names of the models the package makes images with.
func Models() []string {
	out := make([]string, 0, len(models))
	for name := range models {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

type imageMaker struct {
	cfg  Config
	base string
	how  model
	http *http.Client
	// files takes the images made, from the public internet alone.
	files *http.Client
}

// NewImageMaker returns an ImageMaker for cfg.Model.
func NewImageMaker(cfg Config) (agent.ImageMaker, error) {
	how, ok := models[cfg.Model]
	switch {
	case !ok:
		return nil, errors.New(agent.ErrProviderConfig, "the model is one of "+strings.Join(Models(), ", "))
	case cfg.KeyFunc == nil:
		return nil, errors.New(agent.ErrProviderConfig, "a KeyFunc is required")
	}
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = DefaultBaseURL
	}
	if err := safehttp.CheckURL(base, cfg.AllowHTTP); err != nil {
		return nil, errors.Wrap(err, agent.ErrProviderConfig, "bad base URL")
	}
	client := safehttp.Client(cfg.Client, nil, maxImage+1, false)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &imageMaker{cfg: cfg, base: base, how: how, http: client, files: safehttp.PublicClient()}, nil
}

// Model implements [agent.ImageMaker].
func (m *imageMaker) Model() string { return m.cfg.Model }

// MakeImages implements [agent.ImageMaker].
func (m *imageMaker) MakeImages(ctx context.Context, req agent.ImageRequest) (*agent.ImageResult, error) {
	if err := m.check(req); err != nil {
		return nil, err
	}
	ctx, cancel := httpcall.WithTimeout(ctx, makeTimeout)
	defer cancel()
	if ctx.Err() != nil {
		return nil, context.Cause(ctx) // stopped before anything was asked
	}
	at, charged, err := m.made(ctx, req)
	switch {
	case err != nil && charged:
		return m.paid(req.Images()), err
	case err != nil:
		return nil, err
	}
	// paid from here on, whether or not the images can be had
	at = at[:min(len(at), req.Images())]
	return m.take(ctx, at)
}

// made asks for req's images and waits for them: their addresses; with an
// error, whether they may be charged all the same.
func (m *imageMaker) made(ctx context.Context, req agent.ImageRequest) (at []string, charged bool, err error) {
	p, err := m.start(ctx, m.how.input(req))
	if err != nil {
		return nil, !notStarted(err), err
	}
	if p, err = m.finish(ctx, p); err != nil {
		return nil, true, err
	}
	at, err = p.files()
	// failed and aborted are the two ends that are not charged
	return at, p.Status != "failed" && p.Status != "aborted", err
}

// take is the images at the addresses, with their price: those that could
// be had, and an error when none could.
func (m *imageMaker) take(ctx context.Context, at []string) (*agent.ImageResult, error) {
	out := m.paid(len(at))
	var failed error
	for _, u := range at {
		img, err := patiently(ctx, func() (agent.Part, error) { return m.image(ctx, u) })
		if err != nil {
			failed = err
			if ctx.Err() != nil {
				break
			}
			continue
		}
		out.Images = append(out.Images, img)
	}
	if len(out.Images) == 0 {
		return out, failed
	}
	return out, nil // some made: those, and what all cost
}

// notStarted: err, the start's, says for certain that nothing is being
// made: the API refused, or was never reached. With any other (the answer
// lost or broken, a server error) it may be, and be charged.
func notStarted(err error) bool {
	var op *net.OpError
	if stderrors.As(err, &op) && op.Op == "dial" {
		return true
	}
	return slices.ContainsFunc([]errors.ErrorCode{agent.ErrProviderAuth, agent.ErrProviderRate, agent.ErrProviderNotFound,
		agent.ErrProviderContext, agent.ErrProviderInput, agent.ErrProviderConfig}, func(c errors.ErrorCode) bool { return errors.HasCode(err, c) })
}

// paid is a result with the price of n images, and none in it yet.
func (m *imageMaker) paid(n int) *agent.ImageResult {
	return &agent.ImageResult{Model: m.cfg.Model, Usage: agent.Usage{Cost: m.how.perImage * float64(n)}}
}

// check says what of req the model cannot do.
func (m *imageMaker) check(req agent.ImageRequest) error {
	if err := req.Check(); err != nil {
		return err
	}
	switch {
	case len(req.References) > 0:
		return errors.New(agent.ErrMedia, "this model makes images from words alone: it cannot start from an image")
	case req.Aspect != "" && !slices.Contains(m.how.aspects, req.Aspect):
		return errors.New(agent.ErrMedia, "this model's shapes are "+strings.Join(m.how.aspects, ", "))
	case req.Size != "" && req.Size != "1K":
		return errors.New(agent.ErrMedia, "this model makes images of 1K alone")
	}
	return nil
}

// prediction is a call as the API says it.
type prediction struct {
	ID     string          `json:"id"`
	Status string          `json:"status"`
	Output json.RawMessage `json:"output"`
	Error  json.RawMessage `json:"error"`
}

// idRE is a prediction's id: it goes in an address.
var idRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// start asks for the images, once: asked again, they would be paid twice.
func (m *imageMaker) start(ctx context.Context, input map[string]any) (prediction, error) {
	body, err := json.Marshal(map[string]any{"input": input})
	if err != nil {
		return prediction{}, errors.Wrap(err, agent.ErrProviderInput, "request does not encode")
	}
	p, err := m.call(ctx, http.MethodPost, "/models/"+m.cfg.Model+"/predictions", body)
	if err == nil && !idRE.MatchString(p.ID) {
		return p, errors.New(agent.ErrProviderResponse, "the reply is not a prediction")
	}
	return p, err
}

// finish waits for p to end; one no longer waited for is canceled.
func (m *imageMaker) finish(ctx context.Context, p prediction) (prediction, error) {
	id := p.ID
	for p.Status == "starting" || p.Status == "processing" {
		err := pause(ctx, pollEvery)
		if err == nil {
			p, err = patiently(ctx, func() (prediction, error) { return m.call(ctx, http.MethodGet, "/predictions/"+id, nil) })
		}
		if err != nil {
			m.cancel(ctx, id)
			return p, err
		}
	}
	return p, nil
}

// cancel stops the prediction id, though ctx has ended; one that cannot
// be is stopped by its Cancel-After.
func (m *imageMaker) cancel(ctx context.Context, id string) {
	ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), cancelTime)
	defer stop()
	_, _ = m.call(ctx, http.MethodPost, "/predictions/"+id+"/cancel", nil)
}

// patiently is ask, asked again when it fails in passing: for what is free.
func patiently[T any](ctx context.Context, ask func() (T, error)) (T, error) {
	wait := pollEvery
	for n := 1; ; n++ {
		out, err := ask()
		var again errors.Retryable
		if err == nil || n == tries || !stderrors.As(err, &again) || !again.IsRetryable() {
			return out, err
		}
		asked, _ := agent.RetryAfter(err)
		if err := pause(ctx, max(wait, asked)); err != nil {
			return out, err
		}
		wait *= 2
	}
}

// pause waits for d, or says why ctx ended.
func pause(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-t.C:
		return nil
	}
}

// call is one request to the API, answered with a prediction.
func (m *imageMaker) call(ctx context.Context, method, path string, body []byte) (prediction, error) {
	key, err := m.cfg.KeyFunc(ctx)
	if err != nil {
		return prediction{}, errors.Wrap(err, agent.ErrProviderAuth, "the key cannot be read")
	}
	req, err := http.NewRequestWithContext(ctx, method, m.base+path, bytes.NewReader(body))
	if err != nil {
		return prediction{}, errors.Wrap(err, agent.ErrProviderConfig, "bad request")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cancel-After", cancelAfter)
	}
	data, err := read(ctx, m.http, req, maxReply)
	if err != nil {
		return prediction{}, err
	}
	var p prediction
	if json.Unmarshal(data, &p) != nil || p.Status == "" {
		return prediction{}, errors.New(agent.ErrProviderResponse, "the reply is not a prediction")
	}
	return p, nil
}

// read is the body of req's answer, within limit bytes.
func read(ctx context.Context, by *http.Client, req *http.Request, limit int64) ([]byte, error) {
	resp, err := by.Do(req)
	if err != nil {
		return nil, httpcall.NetworkError(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, httpcall.StatusError(resp)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, httpcall.BodyError(ctx, err)
	}
	if int64(len(data)) > limit {
		return nil, errors.New(agent.ErrProviderResponse, "the reply is too large")
	}
	return data, nil
}

// files are the addresses of a finished prediction's images. One that
// failed is ErrMedia when the model refused what was asked (another model
// is not asked), else the provider's failure.
func (p prediction) files() ([]string, error) {
	if p.Status != "succeeded" {
		if p.refused() {
			return nil, errors.New(agent.ErrMedia, "the model refused what was asked: its safety check")
		}
		failed, _ := json.Marshal(map[string]json.RawMessage{"error": p.Error}) // no error: nothing said
		return nil, httpcall.WithSaid(errors.New(agent.ErrProviderUnavailable, "the images were not made ("+p.outcome()+")").
			WithUserMessage("The provider did not make the images."), failed)
	}
	var list []string
	if json.Unmarshal(p.Output, &list) != nil || len(list) == 0 || len(list) > agent.MaxImageCount {
		return nil, errors.New(agent.ErrProviderResponse, "the reply has no images")
	}
	for _, u := range list {
		if strings.TrimSpace(u) == "" {
			return nil, errors.New(agent.ErrProviderResponse, "the reply has no images")
		}
	}
	return list, nil
}

// refusals are the words of a model's safety check.
var refusals = []string{"nsfw", "sensitive", "safety", "flagged"}

// refused: p failed as its model's safety check did not pass it.
func (p prediction) refused() bool {
	said := strings.ToLower(string(p.Error))
	return slices.ContainsFunc(refusals, func(word string) bool { return strings.Contains(said, word) })
}

// outcome is p's status, when it is one the API has.
func (p prediction) outcome() string {
	switch p.Status {
	case "failed", "canceled", "aborted":
		return p.Status
	}
	return "unknown status"
}

// image takes the image at address, without the key: the address is
// enough, and it is not the API's.
func (m *imageMaker) image(ctx context.Context, address string) (agent.Part, error) {
	by, ok := m.clientFor(address)
	if !ok {
		return agent.Part{}, errors.New(agent.ErrProviderResponse, "the image is not at an HTTPS address, but at "+placeOf(address))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return agent.Part{}, errors.Wrap(err, agent.ErrProviderResponse, "the image's address is not one")
	}
	data, err := read(ctx, by, req, maxImage)
	if err != nil {
		return agent.Part{}, notTaken(ctx, err)
	}
	mime := http.DetectContentType(data)
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		return agent.Part{}, errors.New(agent.ErrProviderResponse, "the file made is not an image")
	}
	return agent.Part{Type: agent.PartImage, MIME: mime, Data: data}, nil
}

// notTaken says that an image was made and could not be taken from where
// it is: the storage's refusal is not the key's nor the model's (403 is
// an address that expired). In passing or not, as err is.
func notTaken(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	out := errors.New(agent.ErrProviderResponse, "the image was made, but could not be taken from where it is").
		WithUserMessage("The image was made, but could not be downloaded.")
	var again errors.Retryable
	if errors.HasCode(err, safehttp.ErrNotPublic) || !stderrors.As(err, &again) || !again.IsRetryable() {
		return out
	}
	if wait, ok := agent.RetryAfter(err); ok {
		out = agent.WithRetryAfter(out, wait)
	}
	return out.AsRetryable()
}

// placeOf is address's scheme and host, no more: the rest may be the
// image itself (data:) or a signature.
func placeOf(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return "no address"
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host}).String()
}

// clientFor is the client that takes the image at address: over HTTPS,
// the one of the public internet; at an API on this machine, that API's.
func (m *imageMaker) clientFor(address string) (*http.Client, bool) {
	u, err := url.Parse(address)
	switch {
	case err != nil || u.User != nil || u.Host == "":
		return nil, false
	case safehttp.Loopback(u.Hostname()) && safehttp.SameOrigin(address, m.base):
		return m.http, true
	}
	return m.files, u.Scheme == "https"
}
