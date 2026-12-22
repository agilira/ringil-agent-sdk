// guard.go: one breaker and one pace for whatever calls a provider
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package guard puts a circuit breaker (provider/circuit) and a rate
// limiter (provider/ratelimit) around every kind of call a provider takes:
// a model's answers, speech heard and spoken, embeddings, images, and
// anything else with [Guard.Do].
//
// One [Guards] serves a whole process, so that calls made in different
// places know of each other. The pace is an account's, as a provider's
// quota is. The breaker and the calls in flight are a model's of that
// account: a gateway serves many models, and one of them down, or hanging
// with every call it was given, says nothing of the one standing in for it.
//
// Inside a fallback chain a model whose breaker is open is passed at once,
// and asked anyway when no other answers ([circuit.Anyway]).
// Methods of a nil Guards or Guard guard nothing.
package guard

import (
	"context"
	stderrors "errors"
	"io"
	"sync"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/circuit"
	"github.com/agilira/ringil-agent-sdk/provider/ratelimit"
)

// Config is what each breaker and each limiter is made with: of Rate,
// MaxConcurrent is each model's, the rest each account's.
type Config struct {
	Circuit circuit.Config
	Rate    ratelimit.Config
}

// Guards are a process's breakers and limiters, made as they are asked for.
type Guards struct {
	cfg      Config
	mu       sync.Mutex
	models   map[[2]string]*Guard
	accounts map[string]ratelimit.Limiter
}

// New returns an empty Guards.
func New(cfg Config) (*Guards, error) {
	if _, err := circuit.New(cfg.Circuit); err != nil {
		return nil, err
	}
	if _, err := ratelimit.New(cfg.Rate); err != nil {
		return nil, err
	}
	return &Guards{cfg: cfg, models: map[[2]string]*Guard{}, accounts: map[string]ratelimit.Limiter{}}, nil
}

// For is the guard of model at account: the provider's address and which
// key is used there, never the key itself. The same names give the same
// breaker and the same pace.
func (g *Guards) For(account, model string) *Guard {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	at := [2]string{account, model}
	if m, ok := g.models[at]; ok {
		return m
	}
	pace, ok := g.accounts[account]
	if !ok {
		pace, _ = ratelimit.New(ratelimit.Config{RequestsPerMinute: g.cfg.Rate.RequestsPerMinute, Burst: g.cfg.Rate.Burst}) // checked in New
		g.accounts[account] = pace
	}
	m := &Guard{pace: pace}
	m.breaker, _ = circuit.New(g.cfg.Circuit)
	m.slots, _ = ratelimit.New(ratelimit.Config{MaxConcurrent: g.cfg.Rate.MaxConcurrent})
	g.models[at] = m
	return m
}

// Guard guards the calls to one model.
type Guard struct {
	breaker circuit.Breaker
	slots   ratelimit.Limiter // the model's calls in flight
	pace    ratelimit.Limiter // the account's
}

// State is the breaker's.
func (g *Guard) State() circuit.State {
	if g == nil {
		return circuit.Closed
	}
	return g.breaker.State()
}

// begin lets one call through. The breaker is asked before the wait for a
// turn, so that a call not to be made takes none, and after it, as the
// server may have gone down meanwhile.
func (g *Guard) begin(ctx context.Context) (circuit.Call, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if err := g.breaker.Check(ctx); err != nil {
		return nil, nil, err
	}
	release, err := g.turn(ctx)
	if err != nil {
		return nil, nil, err
	}
	call, err := g.breaker.Begin(ctx)
	if err != nil {
		release()
		return nil, nil, err
	}
	return call, release, nil
}

func (g *Guard) turn(ctx context.Context) (func(), error) {
	release, err := g.slots.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := g.pace.Acquire(ctx); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

// Do makes one call of any kind. Its errors carry the agent's provider
// codes, by which the breaker knows a server that is down.
func (g *Guard) Do(ctx context.Context, do func() error) error {
	if g == nil {
		return do()
	}
	call, release, err := g.begin(ctx)
	if err != nil {
		return err
	}
	defer release()
	defer call.Drop() // a panic; after End it does nothing
	err = do()
	call.End(ctx, err)
	return err
}

// Provider guards a model's answers.
func (g *Guard) Provider(p agent.Provider) agent.Provider {
	if g == nil {
		return p
	}
	return &provider{g, p}
}

type provider struct {
	g    *Guard
	next agent.Provider
}

func (p *provider) Info() agent.ModelInfo { return p.next.Info() }

func (p *provider) Generate(ctx context.Context, req *agent.Request, sink agent.TextSink) (resp *agent.Response, err error) {
	err = p.g.Do(ctx, func() error {
		var err error
		resp, err = p.next.Generate(ctx, req, sink)
		return err
	})
	return resp, err
}

// Transcriber guards a model that hears.
func (g *Guard) Transcriber(t agent.Transcriber) agent.Transcriber {
	if g == nil {
		return t
	}
	return &transcriber{g, t}
}

type transcriber struct {
	g    *Guard
	next agent.Transcriber
}

func (t *transcriber) Transcribe(ctx context.Context, audio []byte, mime string) (text string, err error) {
	err = t.g.Do(ctx, func() error {
		var err error
		text, err = t.next.Transcribe(ctx, audio, mime)
		return err
	})
	return text, err
}

// Warm implements [agent.Warmer]: a connection opened is no call.
func (t *transcriber) Warm(ctx context.Context) { agent.Warm(ctx, t.next) }

// Synthesizer guards a model that speaks.
func (g *Guard) Synthesizer(s agent.Synthesizer) agent.Synthesizer {
	if g == nil {
		return s
	}
	return &synthesizer{g, s}
}

type synthesizer struct {
	g    *Guard
	next agent.Synthesizer
}

func (s *synthesizer) Synthesize(ctx context.Context, text string) (audio []byte, mime string, err error) {
	err = s.g.Do(ctx, func() error {
		var err error
		audio, mime, err = s.next.Synthesize(ctx, text)
		return err
	})
	return audio, mime, err
}

// SynthesizeStream implements [agent.SpeechStreamer]: the call lasts until
// its audio is closed, and one cut off halfway is a failure.
func (s *synthesizer) SynthesizeStream(ctx context.Context, text string) (io.ReadCloser, string, error) {
	call, release, err := s.g.begin(ctx)
	if err != nil {
		return nil, "", err
	}
	started := false
	defer func() {
		if !started {
			call.Drop()
			release()
		}
	}()
	audio, mime, err := agent.SpeechStream(ctx, s.next, text)
	if err != nil {
		call.End(ctx, err)
		return nil, "", err
	}
	started = true
	return &stream{ReadCloser: audio, ctx: ctx, call: call, release: release}, mime, nil
}

func (s *synthesizer) Warm(ctx context.Context) { agent.Warm(ctx, s.next) }

// stream is speech being made: its call ends with it.
type stream struct {
	io.ReadCloser
	ctx     context.Context
	call    circuit.Call
	release func()
	once    sync.Once
}

func (s *stream) Read(p []byte) (int, error) {
	n, err := s.ReadCloser.Read(p)
	if err != nil && !stderrors.Is(err, io.EOF) {
		s.call.End(s.ctx, err)
	}
	return n, err
}

// Close ends the call: a listener who stops early heard a server that
// answers; a cancelled context drops it without closing an open circuit.
func (s *stream) Close() error {
	err := s.ReadCloser.Close()
	s.once.Do(func() {
		switch {
		case err != nil:
			s.call.End(s.ctx, err)
		case s.ctx.Err() != nil:
			s.call.Drop()
		default:
			s.call.End(s.ctx, nil)
		}
		s.release()
	})
	return err
}

// Embedder guards an embedding model; it stays an [agent.QueryEmbedder]
// when e is one.
func (g *Guard) Embedder(e agent.Embedder) agent.Embedder {
	if g == nil {
		return e
	}
	guarded := &embedder{g, e}
	if q, ok := e.(agent.QueryEmbedder); ok {
		return &queryEmbedder{guarded, q}
	}
	return guarded
}

type embedder struct {
	g    *Guard
	next agent.Embedder
}

func (e *embedder) Model() string { return e.next.Model() }

func (e *embedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	return e.embed(ctx, texts, e.next.Embed)
}

func (e *embedder) embed(ctx context.Context, texts []string, do func(context.Context, []string) ([][]float32, error)) (vectors [][]float32, err error) {
	err = e.g.Do(ctx, func() error {
		var err error
		vectors, err = do(ctx, texts)
		return err
	})
	return vectors, err
}

type queryEmbedder struct {
	*embedder
	query agent.QueryEmbedder
}

func (e *queryEmbedder) EmbedQuery(ctx context.Context, queries []string) ([][]float32, error) {
	return e.embed(ctx, queries, e.query.EmbedQuery)
}

// ImageMaker guards a model that makes images.
func (g *Guard) ImageMaker(m agent.ImageMaker) agent.ImageMaker {
	if g == nil {
		return m
	}
	return &imageMaker{g, m}
}

type imageMaker struct {
	g    *Guard
	next agent.ImageMaker
}

func (m *imageMaker) Model() string { return m.next.Model() }

// MakeImages returns the result with an error too: it says what was paid.
func (m *imageMaker) MakeImages(ctx context.Context, req agent.ImageRequest) (res *agent.ImageResult, err error) {
	err = m.g.Do(ctx, func() error {
		var err error
		res, err = m.next.MakeImages(ctx, req)
		return err
	})
	return res, err
}
