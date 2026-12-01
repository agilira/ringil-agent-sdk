// models.go: the run's models, in order: the first answers, the others
// when it does not
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"strings"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/provider/fallback"
	"github.com/agilira/ringil-agent-sdk/secrets"
)

// modelRef is a model of a provider: "provider:model", the provider by
// name (a native one or one of providers:), the model as that provider
// names it ("ollama:qwen3:8b", "openrouter:anthropic/claude-sonnet-5.5").
// Profiles list their models so; the providers section by provider.
type modelRef struct{ provider, model string }

func (m modelRef) String() string { return m.provider + ":" + m.model }

func parseModel(entry string) (modelRef, error) {
	prov, model, ok := strings.Cut(strings.TrimSpace(entry), ":")
	if !ok || prov == "" || strings.TrimSpace(model) == "" {
		return modelRef{}, errors.New(ErrUsage, "models: "+entry+" is not provider:model (anthropic:claude-opus-5-5)")
	}
	return modelRef{prov, strings.TrimSpace(model)}, nil
}

func parseModels(entries []string) ([]modelRef, error) {
	out := make([]modelRef, 0, len(entries))
	for _, e := range entries {
		m, err := parseModel(e)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// checkModels: every entry is provider:model with a provider ringil knows.
func (f *config) checkModels(where string, entries []string) error {
	list, err := parseModels(entries)
	if err != nil {
		return errors.New(ErrUsage, where+err.Error())
	}
	for _, m := range list {
		if _, err := f.endpointNamed(m.provider); err != nil {
			return errors.New(ErrUsage, where+"models "+m.String()+": "+err.Error())
		}
		if err := checkModelID(m.model); err != nil {
			return errors.New(ErrUsage, where+err.Error())
		}
	}
	return nil
}

// checkAllModels: the profiles' models.
func (f *config) checkAllModels() error {
	for _, name := range names(f.Profiles) {
		if err := f.checkModels("profile "+name+": ", f.Profiles[name].Models); err != nil {
			return err
		}
	}
	return nil
}

// listed are the providers section's models for Automatic: by provider
// in order, and in each in its order, but those kept for the profiles
// that choose them.
func (f *config) listed() []modelRef {
	var out []modelRef
	for _, p := range f.Providers {
		for _, m := range p.Models {
			if !m.OnlyChosen {
				out = append(out, modelRef{p.Name, m.ID})
			}
		}
	}
	return out
}

// capsOf is what m can do: its caps in the providers section when said,
// else the catalog's (its built-in rules and the saved model list mod,
// never the network), with images for Anthropic's and ChatGPT's models,
// which all read them; text when nothing is known.
func (f *config) capsOf(mod catalog.Modalities, m modelRef) catalog.Set {
	if p, ok := f.entry(m.provider); ok {
		for _, e := range p.Models {
			if e.ID == m.model && len(e.Caps) > 0 {
				return capsSet(e.Caps)
			}
		}
	}
	caps := catalog.Resolve(m.provider, []catalog.Listed{{ID: m.model}}, mod, natives)[0].Caps
	if ep, err := f.endpointNamed(m.provider); err == nil && (ep.kind == providerAnthropic || ep.kind == providerChatGPT) {
		caps |= catalog.SetOf(catalog.Text, catalog.Images)
	}
	if caps == 0 {
		caps = catalog.SetOf(catalog.Text)
	}
	return caps
}

func capsSet(names []string) catalog.Set {
	var s catalog.Set
	for _, n := range names {
		if c, ok := catalog.ParseCapability(n); ok {
			s |= catalog.SetOf(c)
		}
	}
	return s
}

// withCap are the models of list that have c, in order.
func (f *config) withCap(mod catalog.Modalities, list []modelRef, c catalog.Capability) []modelRef {
	var out []modelRef
	for _, m := range list {
		if f.capsOf(mod, m).Has(c) {
			out = append(out, m)
		}
	}
	return out
}

// textModels are the providers section's models that write text, as
// provider:model, in order: the main agent's, as the app shows them.
func (f *config) textModels(mod catalog.Modalities) []string {
	var out []string
	for _, m := range f.withCap(mod, f.listed(), catalog.Text) {
		out = append(out, m.String())
	}
	return out
}

// roleModels are the role's own models, when it lists them: it uses
// those and no other, for every capability (audit 25/11: a profile kept
// on Ollama reached the flag's provider).
func (c *cli) roleModels() ([]modelRef, bool) {
	if c.role == nil || len(c.role.Models) == 0 {
		return nil, false
	}
	list, err := parseModels(c.role.Models)
	return list, err == nil
}

// capModels are the run's models that have capability cap, in order: the
// role's own when it lists them, else the providers section's.
func (c *cli) capModels(cap catalog.Capability) []modelRef {
	list, own := c.roleModels()
	if !own {
		list = c.conf().listed()
	}
	return c.conf().withCap(c.caps.get(c), list, cap)
}

// capsOf is what m can do, with the saved model list.
func (c *cli) capsOf(m modelRef) catalog.Set { return c.conf().capsOf(c.caps.get(c), m) }

// mainProviderName is the main model's provider, whatever the role.
func (c *cli) mainProviderName(ctx *orpheus.Context, res secrets.Resolver) (string, error) {
	list, err := c.mainModels(ctx, res)
	if err != nil {
		return "", err
	}
	return list[0].provider, nil
}

// runModels is the run's list of models that write text. A role with its
// own models uses them alone. Else the providers section's, with
// --provider and --model (or RINGIL_PROVIDER, RINGIL_MODEL) choosing the
// main one: it goes first, the list after it.
func (c *cli) runModels(ctx *orpheus.Context, res secrets.Resolver) ([]modelRef, error) {
	if _, own := c.roleModels(); own {
		list := c.capModels(catalog.Text)
		if len(list) == 0 {
			return nil, errors.New(ErrUsage, "none of the profile's models writes text: give it one, or caps: [text] to one of them")
		}
		return list, nil
	}
	return c.mainModels(ctx, res)
}

// mainModels is the main role's list of models that write text.
func (c *cli) mainModels(ctx *orpheus.Context, res secrets.Resolver) ([]modelRef, error) {
	f := c.conf()
	list := f.withCap(c.caps.get(c), f.listed(), catalog.Text)
	main, err := c.mainModel(ctx, res, list)
	if err != nil {
		return nil, err
	}
	out := []modelRef{main}
	for _, m := range list {
		if m != main {
			out = append(out, m)
		}
	}
	return out, nil
}

// mainModel is the first of list, or the one --provider and --model name:
// a model alone keeps the list's provider, a provider alone the list's
// model only if it is that model's provider.
func (c *cli) mainModel(ctx *orpheus.Context, res secrets.Resolver, list []modelRef) (modelRef, error) {
	prov, err := c.providerSetting(ctx, res, "provider", "RINGIL_PROVIDER", "")
	if err != nil {
		return modelRef{}, err
	}
	model, err := c.setting(ctx, res, "model", "RINGIL_MODEL")
	if err != nil {
		return modelRef{}, err
	}
	var top modelRef
	if len(list) > 0 {
		top = list[0]
	}
	return choose(prov, model, top)
}

// choose is the main model of prov and model given (either may be
// empty) over the list's first, top.
func choose(prov, model string, top modelRef) (modelRef, error) {
	if prov == "" {
		prov = top.provider
	}
	if model == "" && prov == top.provider {
		model = top.model
	}
	switch {
	case prov == "" && model == "":
		return modelRef{}, errors.New(ErrUsage, "no model: add a provider and its models to ringil.yaml (ringil setup), or --provider and --model")
	case prov == "":
		return modelRef{}, errors.New(ErrUsage, "no provider for "+model+": add one to ringil.yaml (ringil setup), or --provider")
	case model == "":
		return modelRef{}, errors.New(ErrUsage, "set --model, or the provider's models in ringil.yaml (ringil setup offers the list)")
	}
	return modelRef{prov, model}, nil
}

// chain makes the providers of list: the first is the main one, the others
// answer when it does not. Only models ringil can reach count: one whose
// provider has no key, or that cannot be made (ChatGPT not signed in), is
// left out and said; with one left, it is used alone and nothing changes.
func (c *cli) chain(ctx *orpheus.Context, res secrets.Resolver, list []modelRef) (agent.Provider, error) {
	ep, err := c.conf().endpointNamed(list[0].provider)
	if err != nil {
		return nil, err
	}
	main, err := c.newModel(ctx, res, ep, list[0].model)
	if err != nil {
		return nil, err
	}
	providers := []agent.Provider{main}
	for _, m := range list[1:] {
		ep, err := c.conf().endpointNamed(m.provider)
		if err != nil {
			return nil, err
		}
		if !c.reachable(ctx, res, ep) {
			_ = c.line("  * " + m.String() + ": no key for " + m.provider + ", left out")
			continue
		}
		p, err := c.newModel(ctx, res, ep, m.model)
		if err != nil {
			_ = c.line("  * " + m.String() + ": " + describe(err) + ", left out")
			continue
		}
		providers = append(providers, p)
	}
	return fallback.New(providers, fallback.Config{OnSwitch: c.switched})
}

// reachable: ep needs no key, or its key is there.
func (c *cli) reachable(ctx *orpheus.Context, res secrets.Resolver, ep endpoint) bool {
	return c.reachableIn(ctx.Context(), res, ep)
}

// switched tells the terminal which model answers now.
func (c *cli) switched(s fallback.Switch) {
	if s.Err != nil {
		_ = c.line("  * " + s.From + " did not answer (" + describe(s.Err) + "): trying " + s.To)
		return
	}
	_ = c.line("  * " + s.To + " answers again")
}
