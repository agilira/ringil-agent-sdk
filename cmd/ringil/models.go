// models.go: the run's models, in order: the first answers, the others
// when it does not
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"slices"
	"strings"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/provider/fallback"
	"github.com/agilira/ringil-agent-sdk/router"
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
		return modelRef{}, errors.New(clierr.Usage, "models: "+entry+" is not provider:model (anthropic:claude-opus-5-5)")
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
		return errors.New(clierr.Usage, where+clierr.Said(err))
	}
	for _, m := range list {
		if _, err := f.endpointNamed(m.provider); err != nil {
			return errors.New(clierr.Usage, where+"models "+m.String()+": "+clierr.Said(err))
		}
		if err := checkModelID(m.model); err != nil {
			return errors.New(clierr.Usage, where+clierr.Said(err))
		}
	}
	return nil
}

// checkAllModels: the profiles' models, the service and the opening ones.
func (f *config) checkAllModels() error {
	for _, m := range [][2]string{{"service_model: ", f.ServiceModel}, {"opening_model: ", f.OpeningModel}} {
		if m[1] == "" {
			continue
		}
		if err := f.checkModels(m[0], []string{m[1]}); err != nil {
			return err
		}
	}
	for _, name := range names(f.Profiles) {
		if err := f.checkModels("profile "+name+": ", f.Profiles[name].Models); err != nil {
			return err
		}
	}
	return nil
}

// listed are the providers section's models for Automatic, but those kept
// for the profiles that choose them: in order's order, then the others by
// provider in order, and in each in its order.
func (f *config) listed() []modelRef {
	all := f.byProvider()
	if len(f.Order) == 0 {
		return all
	}
	out := make([]modelRef, 0, len(all))
	for _, e := range f.Order {
		if m, err := parseModel(e); err == nil && slices.Contains(all, m) && !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	for _, m := range all {
		if !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}

// byProvider are the models for Automatic by provider in order, and in
// each in its order.
func (f *config) byProvider() []modelRef {
	var all []modelRef
	for _, p := range f.Providers {
		for _, m := range p.Models {
			if !m.OnlyChosen {
				all = append(all, modelRef{p.Name, m.ID})
			}
		}
	}
	return all
}

// maxOrder bounds order: every model of every provider.
const maxOrder = maxProviderEntries * maxModelEntries

// checkOrder: order names models of the providers section, each once.
func (f *config) checkOrder() error {
	if len(f.Order) > maxOrder {
		return errors.New(clierr.Usage, "order: too many entries")
	}
	seen := map[modelRef]bool{}
	for _, e := range f.Order {
		m, err := parseModel(e)
		if err != nil {
			return errors.New(clierr.Usage, "order: "+clierr.Said(err))
		}
		p, ok := f.entry(m.provider)
		if !ok || !slices.ContainsFunc(p.Models, func(x modelEntry) bool { return x.ID == m.model }) {
			return errors.New(clierr.Usage, "order: "+e+" is not a model of the providers list")
		}
		if seen[m] {
			return errors.New(clierr.Usage, "order: "+e+" twice")
		}
		seen[m] = true
	}
	return nil
}

// capsOf is what m can do: its caps in the providers section when said
// (what it sees, hears or reads still the catalog's: withSenses), else
// the catalog's (its built-in rules and the saved model list mod,
// never the network), with images for Anthropic's and ChatGPT's models,
// which all read them; text when nothing is known.
func (f *config) capsOf(mod catalog.Known, m modelRef) catalog.Set {
	if p, ok := f.entry(m.provider); ok {
		for _, e := range p.Models {
			if e.ID == m.model && len(e.Caps) > 0 {
				return f.withSenses(mod, m, capsSet(e.Caps))
			}
		}
	}
	return f.catalogCaps(mod, m)
}

// senses are what a model takes in or does by itself, not what it is
// used for: they are the catalog's to say.
var senses = catalog.SetOf(catalog.Images, catalog.Video, catalog.Audio, catalog.PDF, catalog.WebSearch)

// withSenses is a declared model's capabilities: as declared, and what
// the catalog now says it sees, hears or reads. The catalog adds a sense,
// never takes one away: a list saved when it knew less (21/12: a model
// saved as [text] before the catalog had audio) does not hold the model
// back, and a sense declared for a model it knows only by a family's rule (Ollama's
// llava, a Claude it does not list yet) stays (an audit, 21/12).
func (f *config) withSenses(mod catalog.Known, m modelRef, declared catalog.Set) catalog.Set {
	return declared | f.knownCaps(mod, m)&senses
}

// catalogCaps is what the catalog says m can do (capsOf without what the
// providers section says); text when it knows nothing of it, nothing when
// it knows the model does nothing ringil uses.
func (f *config) catalogCaps(mod catalog.Known, m modelRef) catalog.Set {
	if caps := f.knownCaps(mod, m); caps != 0 {
		return caps
	}
	if _, useless := catalog.Lookup(m.provider, m.model, mod, natives); useless {
		return 0 // a voice model (21/12: gpt-audio): no chat
	}
	return catalog.SetOf(catalog.Text)
}

// knownCaps is what the catalog knows m can do: its rules and the saved
// model list, with images for Anthropic's and ChatGPT's models, which all
// read them; none when it does not know the model.
func (f *config) knownCaps(mod catalog.Known, m modelRef) catalog.Set {
	caps, _ := catalog.Lookup(m.provider, m.model, mod, natives)
	if ep, err := f.endpointNamed(m.provider); err == nil && (ep.kind == providerAnthropic || ep.kind == providerChatGPT) {
		caps |= catalog.SetOf(catalog.Text, catalog.Images)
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
func (f *config) withCap(mod catalog.Known, list []modelRef, c catalog.Capability) []modelRef {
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
func (f *config) textModels(mod catalog.Known) []string {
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

// runModels is the run's list of models that write text. A role with its
// own models uses them alone. Else the providers section's, with
// --provider and --model (or RINGIL_PROVIDER, RINGIL_MODEL) choosing the
// main one: it goes first, the list after it.
func (c *cli) runModels(ctx *orpheus.Context, res secrets.Resolver) ([]modelRef, error) {
	if _, own := c.roleModels(); own {
		list := c.capModels(catalog.Text)
		if len(list) == 0 {
			return nil, errors.New(clierr.Usage, "none of the profile's models writes text: give it one, or caps: [text] to one of them")
		}
		return chosenFirst(list, c.startModel()), nil
	}
	list, err := c.mainModels(ctx, res)
	if err != nil {
		return nil, err
	}
	return chosenFirst(list, c.startModel()), nil
}

// startModel is the model the run answers with first: the chat's choice,
// else its agent's own (profile model:, agent.model for the main one).
func (c *cli) startModel() string {
	if c.chosenModel != "" {
		return c.chosenModel
	}
	if c.role != nil {
		return c.role.Model
	}
	return c.conf().Agent.Model
}

// chosenFirst puts the model chosen for the chat (provider:model) first,
// the others after it as reserve. Only one of list is taken: a chat never
// reaches a model its agent does not have (a profile kept on its own
// models stays on them). One that is not there (the chat moved to
// another agent, the model taken off the list) leaves list as it is,
// its first answers: the chat goes on, and the line under the answer says who
// answered. "" keeps list as it is.
func chosenFirst(list []modelRef, chosen string) []modelRef {
	want, err := parseModel(chosen)
	if chosen == "" || err != nil {
		return list
	}
	at := slices.IndexFunc(list, func(m modelRef) bool { return m == want })
	if at < 0 {
		return list
	}
	out := make([]modelRef, 0, len(list))
	out = append(out, list[at])
	out = append(out, list[:at]...)
	return append(out, list[at+1:]...)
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
		return modelRef{}, errors.New(clierr.Usage, "no model: add a provider and its models to ringil.yaml (ringil setup), or --provider and --model")
	case prov == "":
		return modelRef{}, errors.New(clierr.Usage, "no provider for "+model+": add one to ringil.yaml (ringil setup), or --provider")
	case model == "":
		return modelRef{}, errors.New(clierr.Usage, "set --model, or the provider's models in ringil.yaml (ringil setup offers the list)")
	}
	return modelRef{prov, model}, nil
}

// chain makes the router of list: each call goes to the first model that
// can take it (an image to one that sees), the others answer when it does
// not. Only models ringil can reach count: one whose provider has no key,
// or that cannot be made (ChatGPT not signed in), is left out and said;
// the first is needed.
func (c *cli) chain(ctx *orpheus.Context, res secrets.Resolver, list []modelRef, thinking string) (agent.Provider, error) {
	var cands []router.Candidate
	for i, m := range list {
		ep, err := c.conf().endpointNamed(m.provider)
		if err != nil {
			return nil, err
		}
		if i > 0 && !c.reachable(ctx, res, ep) {
			_ = c.line("  * " + m.String() + ": no key for " + m.provider + ", left out")
			continue
		}
		p, err := c.newModel(ctx, res, ep, m.model, thinking)
		if err != nil && i == 0 {
			return nil, err
		}
		if err != nil {
			_ = c.line("  * " + m.String() + ": " + describe(err) + ", left out")
			continue
		}
		cands = append(cands, router.Candidate{Name: m.provider, Model: m.model, Provider: c.checked(p, res, ep), Caps: c.servedCaps(m, ep)})
	}
	return router.New(cands, router.Config{Fallback: fallback.Config{OnSwitch: c.switched, Reason: describe}})
}

// reachable: ep needs no key, or its key is there.
func (c *cli) reachable(ctx *orpheus.Context, res secrets.Resolver, ep endpoint) bool {
	return c.reachableIn(ctx.Context(), res, ep)
}

// switched tells the terminal which model answers now.
func (c *cli) switched(s agent.ModelSwitch) {
	if s.Reason != "" {
		_ = c.line("  * " + s.From + " did not answer (" + s.Reason + "): trying " + s.To)
		return
	}
	_ = c.line("  * " + s.To + " answers again")
}
