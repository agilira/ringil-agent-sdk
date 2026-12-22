// fallback.go: another model when a provider does not answer
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package fallback answers with the next model when a provider does not
// answer: its server is down, it asks to slow down, its answer stops
// halfway or comes malformed, or it refuses the key. A request the first
// model refuses (too long, not valid) is returned as it is: another model
// would refuse it too, or answer what was not asked. A model standing in
// that cannot take a request (a smaller context, no tools) is passed, and
// when none answers the error returned is the one the retry decorator can
// wait out (the first model's 429 with its Retry-After), as with no
// fallback.
//
// A provider that failed is passed over for a cooldown, doubled at each
// failure in a row; then the next call tries it again, so the run goes
// back to the first model as soon as it answers. When every provider is
// cooling down they are tried anyway, in order: a call is never refused
// for lack of trying.
//
// With one provider and no shared Health, [New] returns it as it is:
// nothing changes.
//
// Each answer after a switch carries it (Response.Switched), so the agent
// keeps who stood in and why. Chains over the same providers (a router's,
// one for each need of a call) share their health through one [Health]:
// a provider down is down for all of them.
//
// Wrap each provider in its own price (and circuit, rate limit) and the
// fallback in the retry decorator: a provider that fails hands over at
// once, and the retry waits only when none answered.
//
//	chain, _ := fallback.New([]agent.Provider{a, b}, fallback.Config{})
//	model := retry.Wrap(chain, retry.Config{})
package fallback

import (
	"context"
	stderrors "errors"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/circuit"
)

// Defaults applied to zero fields of [Config].
const (
	DefaultCooldown    = time.Minute
	DefaultMaxCooldown = 15 * time.Minute
)

// Config controls the fallback. Zero fields take the defaults.
type Config struct {
	// Cooldown is how long a provider that failed is passed over; each
	// failure in a row doubles it, up to MaxCooldown.
	Cooldown, MaxCooldown time.Duration
	// OnRestart is called before handing over a call that had already
	// streamed text, so the host discards what it showed. Nil means such
	// a call is not handed over: its error is returned.
	OnRestart func()
	// OnSwitch is told when the model that answers changes: before the
	// next model is tried after a failure (Reason set: why), and when a
	// model answers again (Reason empty). From and To are the models'
	// ModelInfo.Name.
	OnSwitch func(agent.ModelSwitch)
	// Reason says why a model was left; default the error's text
	// (adapters never put a provider's body in it).
	Reason func(error) string
	// Health is where the providers' failures are kept; chains given the
	// same one share them. Nil, the chain's own.
	Health *Health
	// Now is the clock; default time.Now.
	Now func() time.Time
}

// Health is the models' failures, shared by the chains given it: by the
// model (a provider, a transcriber, a synthesizer).
type Health struct {
	mu    sync.Mutex
	links map[any]*link
}

// NewHealth returns an empty Health.
func NewHealth() *Health { return &Health{links: map[any]*link{}} }

// linkOf is key's health; h.mu held.
func (h *Health) linkOf(key any) *link {
	l, ok := h.links[key]
	if !ok {
		l = &link{}
		h.links[key] = l
	}
	return l
}

// ready is keys in order, those not cooling down first, then the others,
// the soonest back first (as indexes of keys).
func (h *Health) ready(keys []any, now time.Time) []int {
	h.mu.Lock()
	defer h.mu.Unlock()
	ready, cooling := make([]int, 0, len(keys)), []int{}
	until := make([]time.Time, len(keys))
	for i, k := range keys {
		until[i] = h.linkOf(k).until
		if now.Before(until[i]) {
			cooling = append(cooling, i)
		} else {
			ready = append(ready, i)
		}
	}
	slices.SortStableFunc(cooling, func(a, b int) int { return until[a].Compare(until[b]) })
	return append(ready, cooling...)
}

// fail passes key over for its cooldown, doubled at each failure in a
// row. Calls that fail together (workers in parallel) are one failure:
// one already cooling down is the same outage.
func (h *Health) fail(key any, now time.Time, cooldown, maxCooldown time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	l := h.linkOf(key)
	if now.Before(l.until) {
		return
	}
	l.failures++
	wait := cooldown
	for n := 1; n < l.failures && wait < maxCooldown; n++ {
		if wait > maxCooldown/2 {
			wait = maxCooldown
			break
		}
		wait *= 2
	}
	l.until = now.Add(min(wait, maxCooldown))
}

// heal records that key answered.
func (h *Health) heal(key any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	*h.linkOf(key) = link{}
}

// New returns a provider that tries providers in order. One passed over
// because its circuit is open is asked all the same when no other answers.
func New(providers []agent.Provider, cfg Config) (agent.Provider, error) {
	keys, err := keysOf(providers)
	if err != nil {
		return nil, err
	}
	return &chain{cfg: settle(cfg), providers: slices.Clone(providers), key: keys, current: -1, noSearch: make([]atomic.Int64, len(providers))}, nil
}

type chain struct {
	cfg       Config
	providers []agent.Provider
	key       []any // each provider as Health knows it

	mu      sync.Mutex
	current int // the one that answered last; -1 none yet
	// noSearch: until when (Unix nanoseconds) each provider is asked
	// without its own web search, having refused it; MaxCooldown, then
	// tried again (audit 03/12: a refusal by chance is not for ever)
	noSearch []atomic.Int64
}

// keyOf is m as a key of Health: itself (a pointer, mostly), or for a
// value that cannot be a map's key a key of its own, never shared.
func keyOf(m any) any {
	if v := reflect.ValueOf(m); v.IsValid() && v.Comparable() { // the value inside too: a struct holding a slice is not
		return m
	}
	return new(byte)
}

// link is a provider's health.
type link struct {
	failures int
	until    time.Time // passed over before this
}

// Info describes the model that would answer the next call: its name and
// context window are those the agent works with.
func (c *chain) Info() agent.ModelInfo { return c.providers[c.order()[0]].Info() }

// Generate tries the providers in order, passing over those cooling down.
func (c *chain) Generate(ctx context.Context, req *agent.Request, sink agent.TextSink) (*agent.Response, error) {
	var best error // what to say when none answers
	var switched []agent.ModelSwitch
	line := newLine(c.order())
	for i, ok := line.next(); ok; i, ok = line.next() {
		streamed, aborted, attempt := track(sink)
		resp, err := c.generate(line.ctx(ctx), i, req, attempt, streamed)
		if err == nil {
			c.answered(i, len(switched) > 0)
			if i == line.order[0] {
				switched = nil
			}
			resp.Switched = append(switched, resp.Switched...)
			return resp, nil
		}
		if *aborted {
			return nil, err
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if best, ok = c.goOn(line, i, best, err, *streamed); !ok {
			return nil, err
		}
		if s, ok := c.tell(i, line.rest(), err); ok {
			switched = append(switched, s)
		}
	}
	return nil, best
}

// goOn says whether the call goes on after i's err, and the error that
// counts so far. A model standing in that cannot take this request (too
// long for it, no tools, a key it refused) is passed: what counts is what
// the first model says, which the retry waits out.
func (c *chain) goOn(line *line, i int, best, err error, streamed bool) (error, bool) {
	if line.skipped(i, err) {
		return best, true
	}
	if !handOver(err) && !streamed && (best != nil || line.owes()) {
		return best, true
	}
	if !c.leave(i, err, streamed, len(line.rest()) > 0) {
		return best, false
	}
	return pick(best, err), true
}

// generate asks provider i. One with a search of its own that refuses it
// (a model or a gateway without it) is asked once more without, and not
// asked for it again for a while: a model that can answer is not passed
// for it (audit 03/12).
func (c *chain) generate(ctx context.Context, i int, req *agent.Request, sink agent.TextSink, streamed *bool) (*agent.Response, error) {
	if req.WebSearch && c.cfg.Now().UnixNano() < c.noSearch[i].Load() {
		req = withoutSearch(req)
	}
	resp, err := c.providers[i].Generate(ctx, req, sink)
	if err == nil || !req.WebSearch || *streamed || !errors.HasCode(err, agent.ErrProviderInput) || !c.providers[i].Info().OwnSearch {
		return resp, err
	}
	resp, err = c.providers[i].Generate(ctx, withoutSearch(req), sink)
	if err == nil {
		c.noSearch[i].Store(c.cfg.Now().Add(c.cfg.MaxCooldown).UnixNano())
	}
	return resp, err
}

func withoutSearch(req *agent.Request) *agent.Request {
	r := *req
	r.WebSearch = false
	return &r
}

// pick is the error to return of two: one the retry can wait out first,
// then the one with the shorter wait.
func pick(best, err error) error {
	if best == nil {
		return err
	}
	if retryable(err) != retryable(best) {
		if retryable(err) {
			return err
		}
		return best
	}
	wb, _ := agent.RetryAfter(best)
	we, _ := agent.RetryAfter(err)
	if we < wb {
		return err
	}
	return best
}

func retryable(err error) bool {
	var r errors.Retryable
	return stderrors.As(err, &r) && r.IsRetryable()
}

// leave hands a failed call over to the next provider, telling the host
// when another model follows, or says it cannot: the request caused it, or
// text went out and the host cannot take it back.
func (c *chain) leave(i int, err error, streamed, more bool) bool {
	if !handOver(err) {
		return false
	}
	c.failed(i)
	if streamed && c.cfg.OnRestart == nil {
		return false
	}
	if streamed && more {
		c.cfg.OnRestart()
	}
	return true
}

// tell says the call goes from i to the next model, if there is one.
func (c *chain) tell(i int, rest []int, err error) (agent.ModelSwitch, bool) {
	if len(rest) == 0 || rest[0] == i {
		return agent.ModelSwitch{}, false
	}
	s := agent.ModelSwitch{From: c.providers[i].Info().Name, To: c.providers[rest[0]].Info().Name, Reason: c.cfg.Reason(err), Said: agent.ProviderSaid(err)}
	if c.cfg.OnSwitch != nil {
		c.cfg.OnSwitch(s)
	}
	return s, true
}

// order is the providers to try: those not cooling down first, in their
// order, then the others, the soonest back first.
func (c *chain) order() []int { return c.cfg.Health.ready(c.key, c.cfg.Now()) }

// answered records that i answered. A switch was told as it happened;
// here only the return to a model, with none told in this call.
func (c *chain) answered(i int, told bool) {
	c.cfg.Health.heal(c.key[i])
	c.mu.Lock()
	from := c.current
	c.current = i
	c.mu.Unlock()
	if from >= 0 && from != i && !told && c.cfg.OnSwitch != nil {
		c.cfg.OnSwitch(agent.ModelSwitch{From: c.providers[from].Info().Name, To: c.providers[i].Info().Name})
	}
}

// failed passes i over for its cooldown (Health.fail).
func (c *chain) failed(i int) {
	c.cfg.Health.fail(c.key[i], c.cfg.Now(), c.cfg.Cooldown, c.cfg.MaxCooldown)
}

// handOver says whether another model may answer instead: the provider
// did not answer, or refused the key. What the request itself caused is
// not handed over.
func handOver(err error) bool {
	for _, code := range []errors.ErrorCode{
		agent.ErrProviderRate, agent.ErrProviderUnavailable, agent.ErrProviderInterrupted,
		agent.ErrProviderResponse, agent.ErrProviderAuth, circuit.ErrOpen,
		// the model or its address is not there (404): this model's
		// fault, as a refused key is, not the request's (02/12: a voice
		// that the provider does not have stopped the reading). A request
		// that cannot be built (ErrProviderConfig) stays put.
		agent.ErrProviderNotFound,
	} {
		if errors.HasCode(err, code) {
			return true
		}
	}
	return retryable(err) && !errors.HasCode(err, agent.ErrProviderInput) && !errors.HasCode(err, agent.ErrProviderContext)
}

// line is the order one call goes down: the models in turn, then those
// passed over because their circuit was open, asked anyway. An open
// circuit spares a wait when another model answers; when none does,
// refusing would only fail a call the provider may well take (audit 22/12).
type line struct {
	order []int
	at    int // how many were given
	first int // how many are in their first turn
}

func newLine(order []int) *line { return &line{order: slices.Clone(order), first: len(order)} }

func (l *line) next() (int, bool) {
	if l.at == len(l.order) {
		return 0, false
	}
	l.at++
	return l.order[l.at-1], true
}

func (l *line) rest() []int { return l.order[l.at:] }

// owes: a model was passed over on the first pass and is still to be asked.
func (l *line) owes() bool { return l.at <= l.first && len(l.order) > l.first }

// ctx is ctx for the model given last.
func (l *line) ctx(ctx context.Context) context.Context {
	if l.at > l.first {
		return circuit.Anyway(ctx)
	}
	return ctx
}

// skipped puts i, the model given last, at the end when it was not asked.
func (l *line) skipped(i int, err error) bool {
	if l.at > l.first || !errors.HasCode(err, circuit.ErrOpen) {
		return false
	}
	l.order = append(l.order, i)
	return true
}

// track wraps sink to record whether any text went out or sink failed.
func track(sink agent.TextSink) (*bool, *bool, agent.TextSink) {
	streamed, aborted := new(bool), new(bool)
	if sink == nil {
		return streamed, aborted, nil
	}
	return streamed, aborted, func(delta string) error {
		*streamed = true
		err := sink(delta)
		if err != nil {
			*aborted = true
		}
		return err
	}
}
