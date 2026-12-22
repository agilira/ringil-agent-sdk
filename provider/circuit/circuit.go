// circuit.go: stop calling a provider that keeps failing
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package circuit stops sending calls to a provider that keeps failing, so
// an outage costs one fast error per call instead of a timeout per call.
//
// After Failures consecutive health failures (server errors, cut streams)
// the circuit opens: calls fail at once with [ErrOpen] for OpenFor. Then
// one call goes through as a probe; its success closes the circuit, its
// failure opens it again. Errors that prove the server is up (a refused
// request, a bad key) do not count, and neither does a cancelled call.
//
// Refusing a call is worth it when another model can answer instead. When
// none can, ask with [Anyway]: provider/fallback does, once every model of
// its list was tried.
//
// ErrOpen is retryable and carries the remaining wait, so the retry
// decorator wrapped around the breaker waits for the probe on its own.
package circuit

import (
	"context"
	"sync"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

// ErrOpen is returned without contacting the provider while the circuit is
// open.
const ErrOpen errors.ErrorCode = "CIRCUIT_OPEN"

// Defaults applied to zero fields of [Config].
const (
	DefaultFailures = 5
	DefaultOpenFor  = 30 * time.Second
)

// probeWait is the retry hint given to calls that arrive while the probe
// is in flight.
const probeWait = time.Second

// probeHold is how long a probe keeps the other calls waiting: a server
// that is down mostly says so at once, and one that answers may take
// minutes to finish (audit 22/12: every chat but one failed meanwhile).
const probeHold = 3 * time.Second

// forcedCooldown limits how often sequential Anyway probes hit an open
// circuit after a failed forced probe (single-provider mitigation).
const forcedCooldown = probeWait

type anyway struct{}

// Anyway is ctx for a call to be made even with the circuit open. Its
// outcome counts: an answer closes the circuit.
func Anyway(ctx context.Context) context.Context { return context.WithValue(ctx, anyway{}, true) }

// Config controls when the circuit opens and for how long.
type Config struct {
	Failures int
	OpenFor  time.Duration
}

// State is the breaker's current state.
type State string

// States.
const (
	Closed   State = "closed"
	Open     State = "open"
	HalfOpen State = "half_open"
)

// Breaker guards the providers it wraps. Wrap several providers with one
// breaker only when they share the same upstream.
type Breaker interface {
	Wrap(p agent.Provider) agent.Provider
	// Check reports whether a call may proceed without claiming a probe slot.
	Check(ctx context.Context) error
	// Begin asks for one call of any kind; ErrOpen when it is not to be
	// made. Every Call it gives is ended or dropped, once.
	Begin(ctx context.Context) (Call, error)
	State() State
}

// Call is one call let through.
type Call interface {
	// End records the call's outcome, by its error.
	End(ctx context.Context, err error)
	// Drop says the server was never asked, or did not get to answer.
	Drop()
}

// New returns a closed breaker.
func New(cfg Config) (Breaker, error) {
	if cfg.Failures < 0 || cfg.OpenFor < 0 {
		return nil, errors.New(agent.ErrProviderConfig, "circuit settings cannot be negative")
	}
	if cfg.Failures == 0 {
		cfg.Failures = DefaultFailures
	}
	if cfg.OpenFor == 0 {
		cfg.OpenFor = DefaultOpenFor
	}
	return &breaker{cfg: cfg, now: time.Now}, nil
}

type breaker struct {
	cfg Config
	now func() time.Time

	mu         sync.Mutex
	failures   int
	until      time.Time // zero while closed
	probing    bool
	probeAt    time.Time
	probeID    uint64
	probeDone  chan struct{}
	lastForced time.Time
	// generation changes whenever the circuit opens or closes, so a call
	// that started under an old state cannot decide the new one.
	generation uint64
}

type permit struct {
	generation uint64
	probe      bool
	forced     bool // let through by Anyway: coalesces concurrent callers
	probeID    uint64
}

func (b *breaker) Wrap(p agent.Provider) agent.Provider { return &provider{next: p, breaker: b} }

func (b *breaker) Check(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	switch {
	case b.until.IsZero():
		return nil
	case ctx.Value(anyway{}) == nil:
		return b.refusal(now)
	case b.held(now):
		return nil // coalesced in Begin
	}
	return b.cooling(now)
}

// held: a probe young enough to wait for is in flight; b.mu held.
func (b *breaker) held(now time.Time) bool { return b.probing && now.Sub(b.probeAt) < probeHold }

// refusal is why an open circuit refuses a call, nil when the call is to
// be its probe; b.mu held.
func (b *breaker) refusal(now time.Time) error {
	if wait := b.until.Sub(now); wait > 0 {
		return openError(wait)
	}
	if b.held(now) {
		return openError(probeWait)
	}
	return nil
}

// cooling is why an open circuit refuses even a call made anyway: one just
// failed; b.mu held.
func (b *breaker) cooling(now time.Time) error {
	if b.lastForced.IsZero() {
		return nil
	}
	if wait := forcedCooldown - now.Sub(b.lastForced); wait > 0 {
		return openError(wait)
	}
	return nil
}

func (b *breaker) Begin(ctx context.Context) (Call, error) {
	p, err := b.acquire(ctx, ctx.Value(anyway{}) != nil)
	if err != nil {
		return nil, err
	}
	return &started{breaker: b, permit: p}, nil
}

type started struct {
	breaker *breaker
	permit  permit
	once    sync.Once
}

func (c *started) End(ctx context.Context, err error) { c.finish(classify(ctx, err)) }
func (c *started) Drop()                              { c.finish(abandoned) }

func (c *started) finish(o outcome) { c.once.Do(func() { c.breaker.finish(c.permit, o) }) }

func (b *breaker) State() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case b.until.IsZero():
		return Closed
	case b.probing || !b.now().Before(b.until):
		return HalfOpen
	default:
		return Open
	}
}

// acquire lets a call through or refuses it. One forced waits for a probe
// in flight, then asks again.
func (b *breaker) acquire(ctx context.Context, force bool) (permit, error) {
	for {
		p, probe, wait, err := b.try(force)
		if probe == nil {
			return p, err
		}
		if err := await(ctx, probe, wait); err != nil {
			return permit{}, err
		}
	}
}

// try is one go at acquire; probe, when not nil, is the one to wait for,
// at most wait.
func (b *breaker) try(force bool) (p permit, probe <-chan struct{}, wait time.Duration, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	switch {
	case b.until.IsZero():
		return permit{generation: b.generation}, nil, 0, nil
	case !force:
		err = b.refusal(now)
	case b.held(now):
		return permit{}, b.probeDone, probeHold - now.Sub(b.probeAt), nil
	default:
		err = b.cooling(now)
	}
	if err != nil {
		return permit{}, nil, 0, err
	}
	return b.startProbe(now, force), nil, 0, nil
}

// await returns when done is closed or d has passed; an error when ctx
// ends first.
func await(ctx context.Context, done <-chan struct{}, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

func (b *breaker) startProbe(now time.Time, forced bool) permit {
	if b.probeDone != nil {
		close(b.probeDone)
	}
	b.probeID++
	b.probing, b.probeAt, b.probeDone = true, now, make(chan struct{})
	return permit{generation: b.generation, probe: true, forced: forced, probeID: b.probeID}
}

func (b *breaker) endProbe() {
	b.probing = false
	if b.probeDone != nil {
		close(b.probeDone)
		b.probeDone = nil
	}
}

func openError(wait time.Duration) error {
	return agent.WithRetryAfter(errors.New(ErrOpen, "circuit open; no request sent"), wait).AsRetryable().
		WithUserMessage("The provider has not been answering: ringil tries it again shortly.")
}

// finish records a call's outcome.
func (b *breaker) finish(p permit, outcome outcome) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if p.generation != b.generation {
		return
	}
	switch outcome {
	case abandoned:
		if p.probe && p.probeID == b.probeID {
			b.endProbe()
		}
	case healthy:
		b.close()
	case unhealthy:
		if p.forced {
			b.lastForced = b.now()
		}
		b.fail(p.probe)
	}
}

func (b *breaker) close() {
	if !b.until.IsZero() {
		b.generation++
	}
	b.failures, b.until, b.lastForced = 0, time.Time{}, time.Time{}
	b.endProbe()
}

func (b *breaker) fail(probe bool) {
	b.failures++
	if probe || b.failures >= b.cfg.Failures {
		b.failures = 0
		b.until = b.now().Add(b.cfg.OpenFor)
		b.generation++
		b.endProbe()
	}
}

type outcome int

const (
	healthy outcome = iota
	unhealthy
	abandoned
)

// classify decides whether a result says anything about the server's
// health. Only failures that point at the server count; rate limits are
// neutral so they neither trip nor reset the breaker.
func classify(ctx context.Context, err error) outcome {
	switch {
	case err == nil:
		return healthy
	case ctx.Err() != nil:
		return abandoned
	case errors.HasCode(err, agent.ErrProviderUnavailable),
		errors.HasCode(err, agent.ErrProviderInterrupted),
		errors.HasCode(err, agent.ErrProviderResponse):
		return unhealthy
	case errors.HasCode(err, agent.ErrProviderRate):
		return abandoned
	default:
		return healthy
	}
}

type provider struct {
	next    agent.Provider
	breaker *breaker
}

func (p *provider) Info() agent.ModelInfo { return p.next.Info() }

func (p *provider) Generate(ctx context.Context, req *agent.Request, sink agent.TextSink) (*agent.Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	call, err := p.breaker.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer call.Drop() // a panic: the probe is not held for ever
	resp, err := p.next.Generate(ctx, req, sink)
	call.End(ctx, err)
	return resp, err
}
