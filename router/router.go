// router.go: the model that answers each call, by what the call needs
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package router chooses, for each call, which models may answer it and
// in which order, by what the call needs; the fallback (provider/fallback)
// then hands the call down that list when a model does not answer.
//
// A call needs text, and images when its latest turn holds one (the
// user's message or a tool's result: older images are notes by then); a
// PDF there is preferred, not needed (a model that does not read PDFs is
// sent their text). Only a candidate with every need is in the list: an
// image never goes, unseen, to a model that cannot see it, not even as a
// stand-in. When none has them the call fails, saying what is missing.
// Which candidates, in which order, is one function ([Config.Choose]):
// rules by default, another strategy (a model that routes) in the same
// place.
//
// The lists of all calls share one health (fallback.Health): a model
// down is passed over whatever the call needs, and tried again after its
// cooldown.
//
// Each response names the model that answered and where it runs
// (Response.Model and Provider, the candidate's) and the switches on the
// way (Response.Switched): the agent keeps them on the message, so a
// conversation says who answered.
//
// Wrap each candidate in its own price (and circuit, rate limit) and the
// router in the retry decorator:
//
//	r, _ := router.New([]router.Candidate{{Name: "anthropic", Model: "claude-opus-5-5", Provider: a, Caps: caps}}, router.Config{})
//	model := retry.Wrap(r, retry.Config{})
package router

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/provider/fallback"
)

// ErrNoModel: no candidate has what the call needs.
const ErrNoModel errors.ErrorCode = "ROUTER_NO_MODEL"

// Bounds: the candidates a router walks at every call, and the lists it
// keeps (with the default Chooser, at most four).
const (
	maxCandidates = 256
	maxLists      = 64
)

// Candidate is a model a call may go to.
type Candidate struct {
	// Name is where it runs ("anthropic") and Model its name there
	// ("claude-opus-5-5"): responses carry them, switches say
	// "name:model".
	Name, Model string
	Provider    agent.Provider
	// Caps are what it can do; a call goes only where its needs are.
	Caps catalog.Set
}

// Chooser orders the candidates for a call: the indexes of those that may
// take it, best first. need are what the call must have, prefer what it
// would rather have.
type Chooser func(need, prefer catalog.Set, cands []Candidate) []int

// Config controls the router.
type Config struct {
	// Choose orders the candidates; default [ByOrder].
	Choose Chooser
	// Fallback is how a call is handed down its list (cooldowns,
	// OnRestart, OnSwitch, Reason, Now); its Health is the router's own,
	// shared by every list.
	Fallback fallback.Config
}

// ByOrder is the default Chooser: the candidates with every need, in
// their order, those that also have the preferred first.
func ByOrder(need, prefer catalog.Set, cands []Candidate) []int {
	var best, rest []int
	for i, c := range cands {
		switch {
		case c.Caps&need != need:
		case c.Caps&prefer == prefer:
			best = append(best, i)
		default:
			rest = append(rest, i)
		}
	}
	return append(best, rest...)
}

// New returns a provider that routes each call among cands, in order.
func New(cands []Candidate, cfg Config) (agent.Provider, error) {
	if len(cands) == 0 || len(cands) > maxCandidates {
		return nil, errors.New(agent.ErrProviderConfig, "router: 1 to 256 candidates")
	}
	r := &router{cfg: cfg, cands: make([]Candidate, len(cands)), lists: map[string]agent.Provider{}}
	for i, c := range cands {
		if c.Provider == nil || c.Name == "" || c.Model == "" {
			return nil, errors.New(agent.ErrProviderConfig, "router: a candidate has no provider, name or model")
		}
		c.Provider = &answering{c.Provider, c.Name, c.Model}
		r.cands[i] = c
	}
	if r.cfg.Choose == nil {
		r.cfg.Choose = ByOrder
	}
	if r.cfg.Fallback.Health == nil {
		r.cfg.Fallback.Health = fallback.NewHealth()
	}
	return r, nil
}

type router struct {
	cfg   Config
	cands []Candidate

	mu    sync.Mutex
	lists map[string]agent.Provider // the fallback of each list, by its indexes
}

// Info describes the model a call of text would go to first, with the
// smallest context window of the candidates that write text: the agent
// reads it once, and any of them may answer (an image call goes to
// another), so the conversation fits each.
func (r *router) Info() agent.ModelInfo {
	info := r.cands[0].Provider.Info()
	if list, err := r.list(catalog.SetOf(catalog.Text), 0); err == nil {
		info = list.Info()
	}
	for _, c := range r.cands {
		if w := c.Provider.Info().ContextWindow; c.Caps.Has(catalog.Text) && w > 0 && (info.ContextWindow == 0 || w < info.ContextWindow) {
			info.ContextWindow = w
		}
	}
	return info
}

// Generate hands the call down the list of what it needs.
func (r *router) Generate(ctx context.Context, req *agent.Request, sink agent.TextSink) (*agent.Response, error) {
	need, prefer := Needs(req)
	list, err := r.list(need, prefer)
	if err != nil {
		return nil, err
	}
	return list.Generate(ctx, req, sink)
}

// list is the fallback over the candidates for need and prefer, made once
// for each list of candidates.
func (r *router) list(need, prefer catalog.Set) (agent.Provider, error) {
	idx := r.choose(need, prefer)
	if len(idx) == 0 {
		return nil, r.noModel(need)
	}
	key := fmt.Sprint(idx)
	r.mu.Lock()
	defer r.mu.Unlock()
	if p, ok := r.lists[key]; ok {
		return p, nil
	}
	ps := make([]agent.Provider, len(idx))
	for k, i := range idx {
		ps[k] = r.cands[i].Provider
	}
	p, err := fallback.New(ps, r.cfg.Fallback)
	if err == nil && len(r.lists) < maxLists { // a Chooser of ever new orders: those beyond are made each call
		r.lists[key] = p
	}
	return p, err
}

// choose is the Chooser's order, kept to valid indexes of candidates
// with every need, each once: whatever the Chooser says, a call never goes
// to a model that cannot take it.
func (r *router) choose(need, prefer catalog.Set) []int {
	seen := make([]bool, len(r.cands))
	var out []int
	for _, i := range r.cfg.Choose(need, prefer, slices.Clone(r.cands)) {
		if i >= 0 && i < len(r.cands) && !seen[i] && r.cands[i].Caps&need == need {
			seen[i] = true
			out = append(out, i)
		}
	}
	return out
}

// answering is a candidate's provider: its answers say who answered, and
// its name in switches is "name:model".
type answering struct {
	agent.Provider
	name, model string
}

func (n answering) Info() agent.ModelInfo {
	info := n.Provider.Info()
	info.Name = n.name + ":" + n.model
	return info
}

func (n answering) Generate(ctx context.Context, req *agent.Request, sink agent.TextSink) (*agent.Response, error) {
	resp, err := n.Provider.Generate(ctx, req, sink)
	if err == nil && resp != nil {
		resp.Model, resp.Provider = n.model, n.name
	}
	return resp, err
}

// noModel says what no candidate has.
func (r *router) noModel(need catalog.Set) error {
	var have catalog.Set
	for _, c := range r.cands {
		have |= c.Caps
	}
	var missing []string
	for _, c := range (need &^ have).List() {
		missing = append(missing, c.String())
	}
	if len(missing) == 0 { // each is somewhere, never together
		for _, c := range need.List() {
			missing = append(missing, c.String())
		}
		return errors.New(ErrNoModel, "no model has all of "+strings.Join(missing, ", ")+" together: give one model those capabilities")
	}
	return errors.New(ErrNoModel, "no model has "+strings.Join(missing, ", ")+": give a provider a model with caps ["+strings.Join(missing, ", ")+"]")
}

// Needs are what req needs (text, and images when its latest turn holds
// one) and what it would rather have (pdf, when its latest turn holds a
// document: a model without it is sent its text; video and audio, when
// it holds a video or a sound: a model without it is told it is there).
func Needs(req *agent.Request) (need, prefer catalog.Set) {
	need = catalog.SetOf(catalog.Text)
	msgs := req.Messages
	start := 0
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == agent.RoleUser {
			start = i
			break
		}
	}
	for _, m := range msgs[start:] {
		for _, p := range parts(m) {
			switch p.Type {
			case agent.PartImage:
				need |= catalog.SetOf(catalog.Images)
			case agent.PartDocument:
				prefer |= catalog.SetOf(catalog.PDF)
			case agent.PartVideo:
				prefer |= catalog.SetOf(catalog.Video)
			case agent.PartAudio:
				prefer |= catalog.SetOf(catalog.Audio)
			}
		}
	}
	return need, prefer
}

// parts are m's, a tool result's included.
func parts(m agent.Message) []agent.Part {
	if m.Result == nil {
		return m.Parts
	}
	return append(slices.Clip(m.Parts), m.Result.Images...)
}
