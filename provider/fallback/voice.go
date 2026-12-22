// voice.go: another model when the one that hears or speaks does not answer
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package fallback

import (
	"context"
	"io"
	"slices"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

// Transcriber returns a transcriber that tries ts in order, as a chain
// does: one that does not answer hands over and cools down; an audio it
// refuses is returned as it is. names say each in switches. One is
// returned as it is.
func Transcriber(ts []agent.Transcriber, names []string, cfg Config) (agent.Transcriber, error) {
	keys, err := voiceKeys(ts, names)
	if err != nil || len(ts) == 1 {
		return first(ts), err
	}
	return &transcribers{voice{cfg: settle(cfg), keys: keys, names: slices.Clone(names)}, slices.Clone(ts)}, nil
}

// Synthesizer is [Transcriber] for the models that speak.
func Synthesizer(ss []agent.Synthesizer, names []string, cfg Config) (agent.Synthesizer, error) {
	keys, err := voiceKeys(ss, names)
	if err != nil || len(ss) == 1 {
		return first(ss), err
	}
	return &synthesizers{voice{cfg: settle(cfg), keys: keys, names: slices.Clone(names)}, slices.Clone(ss)}, nil
}

func first[T any](list []T) T {
	var zero T
	if len(list) == 0 {
		return zero
	}
	return list[0]
}

func voiceKeys[T any](list []T, names []string) ([]any, error) {
	if len(names) != len(list) {
		return nil, errors.New(agent.ErrProviderConfig, "fallback: one name for each model")
	}
	return keysOf(list)
}

// keysOf are list's models as Health knows them; none, or one nil, is an
// error.
func keysOf[T any](list []T) ([]any, error) {
	if len(list) == 0 {
		return nil, errors.New(agent.ErrProviderConfig, "fallback needs at least one model")
	}
	keys := make([]any, len(list))
	for i, m := range list {
		if any(m) == nil {
			return nil, errors.New(agent.ErrProviderConfig, "fallback: a model is nil")
		}
		keys[i] = keyOf(m)
	}
	return keys, nil
}

// settle is cfg with its defaults.
func settle(cfg Config) Config {
	if cfg.Cooldown <= 0 {
		cfg.Cooldown = DefaultCooldown
	}
	if cfg.MaxCooldown < cfg.Cooldown {
		cfg.MaxCooldown = max(DefaultMaxCooldown, cfg.Cooldown)
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Reason == nil {
		cfg.Reason = func(err error) string { return err.Error() }
	}
	if cfg.Health == nil {
		cfg.Health = NewHealth()
	}
	return cfg
}

// voice hands one call down its models.
type voice struct {
	cfg   Config
	keys  []any
	names []string
}

// try calls call on each model in order until one answers.
func (v voice) try(ctx context.Context, call func(i int) error) error {
	var best error
	order := v.cfg.Health.ready(v.keys, v.cfg.Now())
	for k, i := range order {
		err := call(i)
		if err == nil {
			v.cfg.Health.heal(v.keys[i])
			return nil
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if !handOver(err) && best == nil {
			return err
		}
		if handOver(err) { // else a stand-in that cannot take it: passed, the first's error counts
			v.cfg.Health.fail(v.keys[i], v.cfg.Now(), v.cfg.Cooldown, v.cfg.MaxCooldown)
			best = pick(best, err)
		}
		if k+1 < len(order) && v.cfg.OnSwitch != nil {
			v.cfg.OnSwitch(agent.ModelSwitch{From: v.names[i], To: v.names[order[k+1]], Reason: v.cfg.Reason(err), Said: agent.ProviderSaid(err)})
		}
	}
	return best
}

type transcribers struct {
	voice
	ts []agent.Transcriber
}

func (t *transcribers) Transcribe(ctx context.Context, audio []byte, mime string) (string, error) {
	var out string
	err := t.try(ctx, func(i int) error {
		var err error
		out, err = t.ts[i].Transcribe(ctx, audio, mime)
		return err
	})
	if err != nil {
		return "", err // never what a model that failed said
	}
	return out, nil
}

// Warm warms the first model, the one that answers unless it fails.
func (t *transcribers) Warm(ctx context.Context) { agent.Warm(ctx, t.ts[0]) }

type synthesizers struct {
	voice
	ss []agent.Synthesizer
}

func (s *synthesizers) Synthesize(ctx context.Context, text string) ([]byte, string, error) {
	var audio []byte
	var mime string
	err := s.try(ctx, func(i int) error {
		var err error
		audio, mime, err = s.ss[i].Synthesize(ctx, text)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	return audio, mime, nil
}

// SynthesizeStream implements [agent.SpeechStreamer]: a model that fails
// before its first sound hands over; after it, the reading breaks off.
func (s *synthesizers) SynthesizeStream(ctx context.Context, text string) (io.ReadCloser, string, error) {
	var audio io.ReadCloser
	var mime string
	err := s.try(ctx, func(i int) error {
		var err error
		audio, mime, err = agent.SpeechStream(ctx, s.ss[i], text)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	return audio, mime, nil
}

// Warm warms the first model, the one that answers unless it fails.
func (s *synthesizers) Warm(ctx context.Context) { agent.Warm(ctx, s.ss[0]) }

// Each hands one call down a list of models of any kind (a search
// service, a voice) as a chain does: one that does not answer hands over
// and cools down, said with OnSwitch; one that refuses the request (bad
// input) stops the call. names say each in switches.
type Each struct{ v voice }

// NewEach is [Each] over list, in order.
func NewEach[T any](list []T, names []string, cfg Config) (*Each, error) {
	keys, err := voiceKeys(list, names)
	if err != nil {
		return nil, err
	}
	return &Each{voice{cfg: settle(cfg), keys: keys, names: slices.Clone(names)}}, nil
}

// Try calls call with each model's index, the ready ones first, until one
// answers; the error is the most telling of those that did not.
func (e *Each) Try(ctx context.Context, call func(i int) error) error {
	return e.v.try(ctx, call)
}
