// appproviders.go: the providers an app lists, orders, adds and verifies
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/configfile"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/provider/gemini"
	"github.com/agilira/ringil-agent-sdk/secrets"
)

// The providers API, mounted with the settings:
//
//	GET    /v1/catalog                            the capabilities, the native providers and one's own made before
//	DELETE /v1/catalog/custom/{name}              forget one's own provider (the list keeps it)
//	GET    /v1/settings/providers                 the list, in order, with each model's capabilities
//	PUT    /v1/settings/providers                 {"order":["provider:model",...]} the models, in a new order
//	PUT    /v1/settings/providers/{name}          {"kind"?,"base"?,"key"?,"voice"?,"models":[{"id","caps"?,"only_chosen"?}]}
//	DELETE /v1/settings/providers/{name}          remove it
//	POST   /v1/settings/providers/{name}/verify   {"kind"?,"base"?,"key"?} try the key: the models the provider lists
//
// The models' order is the rule: for each capability the first model that
// has it answers, the others stand in, whatever their provider.
func (c *cli) mountProviders(ctx *orpheus.Context, mount func(string, http.HandlerFunc)) {
	mount("GET /v1/catalog", c.getCatalog(ctx))
	mount("DELETE /v1/catalog/custom/{name}", c.forgetCustom)
	mount("GET /v1/settings/providers", c.getProviders(ctx))
	mount("PUT /v1/settings/providers", c.putOrder)
	mount("PUT /v1/settings/providers/{name}", c.putProvider)
	mount("DELETE /v1/settings/providers/{name}", c.deleteProvider)
	mount("DELETE /v1/settings/providers/{name}/models/{id...}", c.deleteModel)
	mount("POST /v1/settings/providers/{name}/verify", c.verifyProvider(ctx))
	c.mountSignIn(ctx, mount)
	c.mountSearch(ctx, mount)
}

// Catalog is what GET /v1/catalog answers.
type Catalog struct {
	Capabilities []string     `json:"capabilities"`
	Natives      []NativeInfo `json:"natives"`
	// Custom are the OpenAI-compatible providers one made, to add again.
	Custom []CustomView `json:"custom"`
}

// NativeInfo is a provider the app knows: no address or key to give, only
// the key itself (or a sign-in).
type NativeInfo struct {
	Name   string `json:"name"`
	Title  string `json:"title"`
	Kind   string `json:"kind"`
	Key    string `json:"key,omitzero"`
	SignIn bool   `json:"signin,omitzero"`
	// Local: it runs on this machine and needs no key (Ollama).
	Local bool `json:"local,omitzero"`
	// KeyHint: its key is in the store already, and which it is (its first
	// and last four characters).
	KeyHint string `json:"key_hint,omitzero"`
	// KeyCheck is that key's last answer: "ok", "refused"; "" not known.
	KeyCheck string `json:"key_check,omitzero"`
	// Reach, for one on this machine: "up", its server answers; "down".
	Reach string `json:"reach,omitzero"`
	// Params are the parts of its address one gives (azure: resource).
	Params []string `json:"params,omitzero"`
}

func (c *cli) getCatalog(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		out := Catalog{Natives: []NativeInfo{}}
		for _, cp := range catalog.All() {
			out.Capabilities = append(out.Capabilities, cp.String())
		}
		res, _ := c.resolver(octx)
		for _, n := range providers.Natives.Providers {
			out.Natives = append(out.Natives, NativeInfo{Name: n.Name, Title: n.Title, Kind: n.Kind, Key: n.Key, SignIn: n.SignIn, Local: !n.SignIn && n.Key == "", Params: n.Params()})
		}
		c.nativeStates(r.Context(), res, out.Natives)
		out.Custom = c.customViews(r.Context(), res)
		writeJSON(w, http.StatusOK, out)
	}
}

// ProviderView is a provider of the list as the app shows it.
type ProviderView struct {
	Name   string `json:"name"`
	Title  string `json:"title,omitzero"`
	Kind   string `json:"kind"`
	Native bool   `json:"native,omitzero"`
	SignIn bool   `json:"signin,omitzero"`
	// Base and Key are the entry's own: a native's are its catalog's.
	Base string `json:"base,omitzero"`
	Key  string `json:"key,omitzero"`
	// KeySet: the key is there, or none is needed. KeyHint shows which key
	// it is, never the key: its first and last four characters.
	KeySet  bool   `json:"key_set"`
	KeyHint string `json:"key_hint,omitzero"`
	// NoKey: it takes none (a model on this machine); KeyCheck is the
	// key's last answer: "ok", "refused"; "" not known.
	NoKey    bool   `json:"no_key,omitzero"`
	KeyCheck string `json:"key_check,omitzero"`
	// Reach, for one on this machine taking no key: "up", its server
	// answers; "down".
	Reach  string            `json:"reach,omitzero"`
	Voice  string            `json:"voice,omitzero"`
	Params map[string]string `json:"params,omitzero"`
	// Caps are those of its models together.
	Caps   catalog.Set `json:"caps"`
	Models []ModelView `json:"models"`
	// Defaults are, by capability, the model that answers for it here.
	Defaults map[string]string `json:"defaults"`
}

// ModelView is a model of a provider: Caps are what it is used for, Can
// what the catalog knows it can do (none: it does not know the model). Declared: its capabilities are said in
// ringil.yaml, not the catalog's.
type ModelView struct {
	ID         string      `json:"id"`
	Caps       catalog.Set `json:"caps"`
	Can        catalog.Set `json:"can"`
	Declared   bool        `json:"declared,omitzero"`
	OnlyChosen bool        `json:"only_chosen,omitzero"`
	// Reasons: it takes a thinking level (the catalog says it reasons)
	Reasons bool `json:"reasons,omitzero"`
}

func (c *cli) getProviders(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f, mods := c.conf(), c.caps.get(c)
		res, _ := c.resolver(octx)
		out := make([]ProviderView, 0, len(f.Providers))
		eps := make([]providers.Endpoint, 0, len(f.Providers))
		for _, p := range f.Providers {
			ep, err := f.Providers.At(p.Name)
			if err != nil {
				continue
			}
			n, isNative := providers.Native(p.Name)
			v := ProviderView{Name: p.Name, Title: cmp.Or(p.Title, n.Title), Kind: cmp.Or(p.Kind, ep.Kind), Native: isNative, SignIn: n.SignIn,
				Base: p.Base, Key: p.Key, Voice: p.Voice, Params: p.Params, Models: []ModelView{}, Defaults: map[string]string{}}
			eps = append(eps, ep)
			for _, m := range p.Models {
				caps := f.capsOf(mods, providers.Ref{Provider: p.Name, Model: m.ID})
				v.Models = append(v.Models, ModelView{ID: m.ID, Caps: caps, Can: f.knownCaps(mods, providers.Ref{Provider: p.Name, Model: m.ID}),
					Declared: len(m.Caps) > 0, OnlyChosen: m.OnlyChosen, Reasons: c.takesThinking(ep, m.ID)})
				v.Caps |= caps
				for _, cp := range caps.List() {
					if _, ok := v.Defaults[cp.String()]; !ok && !m.OnlyChosen {
						v.Defaults[cp.String()] = m.ID
					}
				}
			}
			out = append(out, v)
		}
		order := []string{}
		for _, m := range f.listed() {
			order = append(order, m.String())
		}
		c.keyViews(r.Context(), res, eps, out)
		writeJSON(w, http.StatusOK, map[string]any{"providers": out, "order": order})
	}
}

// keyViews fills each provider's key, out[i] at eps[i], one after the
// other (the keyring answers one call at a time); then, all at once,
// whether the servers on this machine taking no key answer (one elsewhere
// is not dialled: a proxy, a slow network would say it down).
func (c *cli) keyViews(ctx context.Context, res secrets.Resolver, eps []providers.Endpoint, out []ProviderView) {
	var reach []func()
	for i := range out {
		v, ep := &out[i], eps[i]
		c.keyView(ctx, res, ep, v)
		if v.NoKey && local(ep.Base) {
			reach = append(reach, func() { v.Reach = reachOf(ctx, ep.Base) })
		}
	}
	atOnce(reach)
}

// keyView fills v's key: there, its hint, none needed, its last answer.
func (c *cli) keyView(ctx context.Context, res secrets.Resolver, ep providers.Endpoint, v *ProviderView) {
	v.NoKey = ep.KeyName == "" && ep.Kind != providers.ChatGPT
	if ep.Kind == providers.ChatGPT || ep.KeyName == "" {
		v.KeySet, v.KeyHint = c.keyState(ctx, res, ep)
		if v.KeySet && !v.NoKey { // signed in: its sign-in is its key
			v.KeyCheck = keyGood
		}
		return
	}
	if key := keyNow(ctx, res, ep.KeyName); key != "" { // read once (audit 03/12)
		v.KeySet, v.KeyHint, v.KeyCheck = true, keyHint(key), c.keyCheckOf(ep.KeyName, key)
	}
}

// keyState: the key is there (or none is needed), and its hint.
func (c *cli) keyState(ctx context.Context, res secrets.Resolver, ep providers.Endpoint) (bool, string) {
	if res == nil {
		return false, ""
	}
	if ep.Kind == providers.ChatGPT {
		_, in, err := keptLogin{c: c, base: res}.Load(ctx)
		return err == nil && in, ""
	}
	if ep.KeyName == "" {
		return true, ""
	}
	key, err := keyFunc(res, ep.KeyName)(ctx)
	if err != nil || key == "" {
		return false, ""
	}
	return true, keyHint(key)
}

// keyHint is a key as a person tells it from another: its first and last
// four characters; a key too short to spare them, dots alone.
func keyHint(key string) string {
	const dots = "••••••••"
	if len(key) < 20 {
		return dots
	}
	return key[:4] + dots + key[len(key)-4:]
}

type orderIn struct {
	Order []string `json:"order"`
}

// putOrder puts the models in a new order: those Automatic uses, each
// once.
func (c *cli) putOrder(w http.ResponseWriter, r *http.Request) {
	var in orderIn
	if !decodeJSON(w, r, &in) {
		return
	}
	c.changeProviders(w, func(next *config) *refusal {
		listed := next.listed()
		seen := map[providers.Ref]bool{}
		for _, e := range in.Order {
			m, err := providers.ParseRef(e)
			if err != nil || !slices.Contains(listed, m) || seen[m] {
				return &refusal{http.StatusBadRequest, "SETTINGS_INPUT", "the order names every model of the list, once: " + e}
			}
			seen[m] = true
		}
		if len(seen) != len(listed) {
			return &refusal{http.StatusBadRequest, "SETTINGS_INPUT", "the order names every model of the list, once"}
		}
		next.Order = slices.Clone(in.Order)
		return nil
	})
}

type providerIn struct {
	Title  string            `json:"title,omitempty"`
	Kind   string            `json:"kind,omitempty"`
	Base   string            `json:"base,omitempty"`
	Key    string            `json:"key,omitempty"`
	Params map[string]string `json:"params,omitempty"`
	Voice  string            `json:"voice,omitempty"`
	Models []modelIn         `json:"models"`
}

type modelIn struct {
	ID         string   `json:"id"`
	Caps       []string `json:"caps,omitempty"`
	OnlyChosen bool     `json:"only_chosen,omitempty"`
}

// putProvider makes a provider, or replaces it where it is; a new one goes
// last. A model's capabilities are what it is used for, kept as said; none
// said, the catalog's.
func (c *cli) putProvider(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var in providerIn
	if !decodeJSON(w, r, &in) {
		return
	}
	var e providers.Entry
	written := c.changeProviders(w, func(next *config) *refusal {
		e = providers.Entry{Name: name, Title: in.Title, Kind: in.Kind, Base: in.Base, Key: in.Key, Params: in.Params, Voice: in.Voice}
		for _, m := range in.Models {
			e.Models = append(e.Models, providers.Model(m))
		}
		i := slices.IndexFunc(next.Providers, func(p providers.Entry) bool { return p.Name == name })
		if i < 0 {
			next.Providers = append(next.Providers, e)
		} else {
			next.Providers[i] = e
		}
		return nil
	})
	if written {
		c.rememberCustom(e) // one's own: offered again in the add list
	}
}

func (c *cli) deleteProvider(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	c.changeProviders(w, func(next *config) *refusal {
		i := slices.IndexFunc(next.Providers, func(p providers.Entry) bool { return p.Name == name })
		if i < 0 {
			return notFound("no provider " + name + " in ringil.yaml")
		}
		next.Providers = slices.Delete(next.Providers, i, i+1)
		return nil
	})
}

// deleteModel takes a model out of its provider's list, and so out of the
// order; the provider goes with its last model (02/12: it stayed, empty, at
// the end of the list, and its x seemed not to work). Its key stays.
func (c *cli) deleteModel(w http.ResponseWriter, r *http.Request) {
	name, id := r.PathValue("name"), r.PathValue("id")
	c.changeProviders(w, func(next *config) *refusal {
		i := slices.IndexFunc(next.Providers, func(p providers.Entry) bool { return p.Name == name })
		if i < 0 {
			return notFound("no provider " + name + " in ringil.yaml")
		}
		p := &next.Providers[i]
		j := slices.IndexFunc(p.Models, func(m providers.Model) bool { return m.ID == id })
		if j < 0 {
			return notFound("no model " + id + " for " + name)
		}
		p.Models = slices.Delete(slices.Clone(p.Models), j, j+1)
		if len(p.Models) == 0 {
			next.Providers = slices.Delete(next.Providers, i, i+1)
		}
		return nil
	})
}

// changeProviders changes the providers section and the order, and writes
// them whole; the order loses the models no longer there. It says whether
// the file was written.
func (c *cli) changeProviders(w http.ResponseWriter, apply func(*config) *refusal) bool {
	var next []providers.Entry
	var order []string
	written := c.writeChangeLocked(w, func(f *config) *refusal {
		if r := apply(f); r != nil {
			return r
		}
		f.Order = slices.DeleteFunc(f.Order, func(e string) bool {
			m, err := providers.ParseRef(e)
			if err != nil {
				return true
			}
			p, ok := f.Providers.Named(m.Provider)
			return !ok || !slices.ContainsFunc(p.Models, func(x providers.Model) bool { return x.ID == m.Model })
		})
		next, order = f.Providers, f.Order
		return nil
	}, func(ed *configfile.Edit) {
		ed.Set("providers", providers.YAML(next))
		if len(order) == 0 {
			ed.Set("order", nil)
		} else {
			ed.Set("order", order)
		}
	})
	if written {
		c.answerInForce(w)
	}
	return written
}

// Verified is what verify answers: the provider's models with what each
// can do, newest first, and the model to propose for each capability.
// Saved: the provider did not answer, and the list is the one last seen.
type Verified struct {
	Models   []catalog.Model   `json:"models"`
	Defaults map[string]string `json:"defaults"`
	Saved    bool              `json:"saved,omitzero"`
	// KeyHint is the key tried, as its first and last four characters.
	KeyHint string `json:"key_hint,omitzero"`
	// ByHand: the models are the user's to add (Azure's deployments); the
	// list only checked the key and the address.
	ByHand bool `json:"by_hand,omitzero"`
}

type verifyIn struct {
	Kind   string            `json:"kind,omitempty"`
	Base   string            `json:"base,omitempty"`
	Key    string            `json:"key,omitempty"`
	Params map[string]string `json:"params,omitempty"`
}

// verifyProvider tries the provider's key by asking for its models: the
// entry of ringil.yaml, or the one the body describes before it is saved,
// checked as the file would check it (a vendor's key goes to its address
// alone).
func (c *cli) verifyProvider(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		var in verifyIn
		if r.ContentLength != 0 && !decodeJSON(w, r, &in) {
			return
		}
		ep, err := c.verifyEndpoint(name, in)
		if err != nil {
			fail(w, http.StatusBadRequest, "SETTINGS_INPUT", describe(err))
			return
		}
		res, err := c.resolver(octx)
		if err != nil {
			fail(w, http.StatusInternalServerError, "SETTINGS_SECRETS", describe(err))
			return
		}
		s := &setup{c: c, ctx: r.Context(), endpoint: ep, allowHTTP: c.flagBool(octx, "allow-http")}
		if err := c.resolveModelsAuth(r.Context(), s, res, ep); err != nil {
			fail(w, http.StatusBadRequest, "SETTINGS_SECRETS", describe(err))
			return
		}
		listed, saved, err := c.listOrSaved(s)
		c.noteVerified(ep, s.key, saved, err)
		if err != nil {
			listFailed(w, err)
			return
		}
		v := c.verified(name, ep, listed, saved, c.caps.refresh(r.Context(), c))
		if s.key != "" {
			v.KeyHint = keyHint(s.key)
		}
		writeJSON(w, http.StatusOK, v)
	}
}

// listFailed says why the list did not come.
func listFailed(w http.ResponseWriter, err error) {
	switch {
	case errors.HasCode(err, errKeyRefused):
		fail(w, http.StatusBadRequest, "PROVIDER_KEY_REFUSED", "the key was refused")
	case errors.HasCode(err, errKeyPermission):
		fail(w, http.StatusBadRequest, "PROVIDER_KEY_PERMISSION", strings.TrimPrefix(err.Error(), "["+string(errKeyPermission)+"]: "))
	default:
		fail(w, http.StatusBadGateway, "SETTINGS_PROVIDER", describe(err))
	}
}

// listOrSaved are the provider's models as it lists them now; when it
// does not answer (but for a refused key), as it listed them last.
func (c *cli) listOrSaved(s *setup) ([]catalog.Listed, bool, error) {
	listed, err := c.listModels(s)
	if err == nil || errors.HasCode(err, errKeyRefused) || errors.HasCode(err, errKeyPermission) {
		return listed, false, err
	}
	if old, ok := c.savedListing(s.endpoint.Name, s.endpoint.Base); ok {
		return old, true, nil
	}
	return nil, false, err
}

// verified are the models listed, with their capabilities from the list,
// OpenRouter's list and the rules (none: no source knows the model), and
// the defaults to propose.
func (c *cli) verified(name string, ep providers.Endpoint, listed []catalog.Listed, saved bool, mods catalog.Known) Verified {
	models := catalog.Resolve(name, listed, mods, providers.Natives)
	for i := range models {
		if ep.Kind == providers.Anthropic || ep.Kind == providers.ChatGPT {
			models[i].Caps |= catalog.SetOf(catalog.Text, catalog.Images)
		}
	}
	n, _ := providers.Native(name)
	if n.ByHand {
		return Verified{Models: []catalog.Model{}, Defaults: map[string]string{}, Saved: saved, ByHand: true}
	}
	out := Verified{Models: models, Defaults: map[string]string{}, Saved: saved}
	for cp, id := range catalog.Defaults(models, n.Prefer) {
		out.Defaults[cp.String()] = id
	}
	if out.Models == nil {
		out.Models = []catalog.Model{}
	}
	return out
}

// verifyEndpoint is the endpoint of name: the body's, checked as an entry
// of the file, else the file's.
func (c *cli) verifyEndpoint(name string, in verifyIn) (providers.Endpoint, error) {
	f := c.conf().clone()
	if e, ok := verifyEntry(f, name, in); ok {
		if err := providers.CheckEntry(e); err != nil {
			return providers.Endpoint{}, err
		}
		f.Providers = slices.DeleteFunc(f.Providers, func(p providers.Entry) bool { return p.Name == name })
		f.Providers = append(f.Providers, e)
	}
	return f.Providers.At(name)
}

// verifyEntry is the entry a verify body describes: one's own provider
// whole; a native's parts alone, on the file's entry (its key stays the
// file's). None said: the file's.
func verifyEntry(f *config, name string, in verifyIn) (providers.Entry, bool) {
	if _, isNative := providers.Native(name); isNative && in.Kind+in.Base+in.Key == "" && len(in.Params) > 0 {
		e, _ := f.Providers.Named(name)
		e.Name, e.Params = name, in.Params
		return e, true
	}
	return providers.Entry{Name: name, Kind: in.Kind, Base: in.Base, Key: in.Key, Params: in.Params}, in.Kind+in.Base+in.Key != "" || len(in.Params) > 0
}

// listModels asks the provider for its models, in its list's format, and
// keeps the answer for when it does not answer.
func (c *cli) listModels(s *setup) ([]catalog.Listed, error) {
	if s.endpoint.Kind == providers.ChatGPT {
		ids, err := s.chatgptModels()
		if err != nil {
			return nil, err
		}
		out := make([]catalog.Listed, 0, len(ids))
		for _, id := range ids {
			out = append(out, catalog.Listed{ID: id})
		}
		return out, nil
	}
	if s.endpoint.Kind == providers.Vertex {
		return nil, s.checkVertex()
	}
	format, body, err := s.listing()
	if err != nil {
		return nil, err
	}
	listed, err := catalog.ParseListing(format, body)
	if err != nil {
		return nil, errors.New(clierr.Usage, "the server's list of models is not one")
	}
	if format != catalog.FormatReplicate { // an account: who the user is, no models
		c.saveListing(s.endpoint.Name, s.endpoint.Base, format, body)
	}
	return listed, nil
}

// vertexProbe is the model the key is tried on when the form has none: a
// model the project lacks still says the key is good (404, not 401).
const vertexProbe = "gemini-2.5-flash"

// checkVertex tries the key on Vertex AI, which lists no models to an API
// key (its models are named by hand): counting a word's tokens, free.
func (s *setup) checkVertex() error {
	ctx, cancel := context.WithTimeout(s.ctx, 20*time.Second)
	defer cancel()
	err := gemini.CheckVertex(ctx, gemini.Config{BaseURL: s.endpoint.Base, Model: vertexProbe, APIKey: s.key, AllowHTTP: s.allowHTTP})
	switch {
	case err == nil || errors.HasCode(err, agent.ErrProviderNotFound):
		return nil
	case errors.HasCode(err, agent.ErrProviderAuth) || errors.HasCode(err, agent.ErrProviderConfig) && s.key == "":
		return errors.New(errKeyRefused, "the key was refused")
	}
	return errors.New(clierr.Usage, "Vertex AI did not answer")
}

// listing is the raw list of models and how it reads: a native's own list
// at its own address; at another address, or one's own provider, the
// list of the API it speaks.
func (s *setup) listing() (catalog.Format, []byte, error) {
	format, url := s.listingURL()
	ctx, cancel := context.WithTimeout(s.ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", nil, errors.New(clierr.Usage, "the provider's address is not one")
	}
	if err := s.checkModelsHTTP(req.URL); err != nil {
		return "", nil, err
	}
	setListingKey(req, format, s.endpoint.Kind, s.key)
	resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		return "", nil, errors.New(clierr.Usage, "the server did not answer")
	}
	defer func() { _ = resp.Body.Close() }() // #nosec G104 -- read below
	if err := listingStatus(resp); err != nil {
		return "", nil, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxListing+1))
	if err != nil || len(body) > maxListing {
		return "", nil, errors.New(clierr.Usage, "the server's list of models is not one")
	}
	return format, body, nil
}

// listingStatus is what a list's answer other than 200 says.
func listingStatus(resp *http.Response) error {
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		if perm := missingPermission(resp.Body); perm != "" {
			return errors.New(errKeyPermission, "the key lacks the permission "+perm)
		}
		return errors.New(errKeyRefused, "the key was refused")
	case resp.StatusCode == http.StatusBadRequest && keyNotValid(resp.Body):
		// Google and xAI refuse a key with 400 (measured 03/12)
		return errors.New(errKeyRefused, "the key was refused")
	case resp.StatusCode != http.StatusOK:
		return errors.New(clierr.Usage, "the server answered "+http.StatusText(resp.StatusCode))
	}
	return nil
}

// errKeyPermission: the key is good but may not list the models: a
// scoped key without the permission its message names.
const errKeyPermission errors.ErrorCode = "SETUP_KEY_PERMISSION"

// missingPermission is the permission a scoped key lacks, as ElevenLabs
// says it ("missing the permission models_read", 02/12); "" for another
// refusal. Only a name of letters, digits and _ comes back.
func missingPermission(body io.Reader) string {
	b, _ := io.ReadAll(io.LimitReader(body, 4096))
	_, after, ok := strings.Cut(string(b), "missing the permission ")
	if !ok {
		return ""
	}
	end := strings.IndexFunc(after, func(r rune) bool {
		return !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	})
	if end < 0 {
		end = len(after)
	}
	return after[:min(end, 64)]
}

// maxListing bounds a provider's list of models.
const maxListing = 8 << 20

func (s *setup) listingURL() (catalog.Format, string) {
	base := strings.TrimRight(s.endpoint.Base, "/")
	if n, ok := providers.Native(s.endpoint.Name); ok && s.endpoint.ListURL != "" {
		return n.Listing, s.endpoint.ListURL
	}
	switch {
	case s.endpoint.Kind == providers.Anthropic:
		return catalog.FormatAnthropic, cmp.Or(base, anthropicAPI) + "/v1/models?limit=1000"
	case s.endpoint.Kind == providers.Gemini:
		return catalog.FormatGoogle, cmp.Or(base, gemini.DefaultBaseURL) + "/models?pageSize=1000"
	case s.endpoint.Kind == providers.Replicate:
		return catalog.FormatReplicate, base + "/account"
	case s.endpoint.Ollama:
		return catalog.FormatOllama, strings.TrimSuffix(base, "/v1") + "/api/tags"
	}
	return catalog.FormatOpenAI, base + "/models"
}

// setListingKey puts the key where the list's API takes it.
func setListingKey(req *http.Request, format catalog.Format, kind, key string) {
	switch {
	case key == "":
	case kind == providers.Anthropic:
		req.Header.Set("x-api-key", key)
		req.Header.Set("anthropic-version", "2023-06-01")
	case format == catalog.FormatGoogle:
		req.Header.Set("x-goog-api-key", key)
	case format == catalog.FormatElevenLabs:
		req.Header.Set("xi-api-key", key)
	default:
		req.Header.Set("Authorization", "Bearer "+key)
	}
}

// savedList is a provider's list of models as last seen, in the data
// directory (it outlives updates; never a cache).
type savedList struct {
	Format catalog.Format  `json:"format"`
	Base   string          `json:"base,omitempty"`
	Body   json.RawMessage `json:"body"`
}

func (c *cli) listingPath(name string) (string, bool) {
	dir, err := c.dataDir()
	if err != nil || !providers.ValidName(name) {
		return "", false
	}
	return filepath.Join(dir, "models", name+".json"), true
}

func (c *cli) saveListing(name, base string, format catalog.Format, body []byte) {
	path, ok := c.listingPath(name)
	if !ok || !json.Valid(body) {
		return
	}
	b, err := json.Marshal(savedList{Format: format, Base: base, Body: body})
	if err != nil {
		return
	}
	_ = writePrivateFile(path, b) // a list not kept is asked again
}

// savedListing is name's list as last seen at base: another address
// (Azure's other resource) has its own models. One kept before lists
// said their address is taken as at base.
func (c *cli) savedListing(name, base string) ([]catalog.Listed, bool) {
	path, ok := c.listingPath(name)
	if !ok {
		return nil, false
	}
	b, err := os.ReadFile(path) // #nosec G304 -- the data directory, a checked name
	if err != nil || len(b) > 2*maxListing {
		return nil, false
	}
	var s savedList
	if json.Unmarshal(b, &s) != nil || s.Base != "" && s.Base != base {
		return nil, false
	}
	listed, err := catalog.ParseListing(s.Format, s.Body)
	return listed, err == nil
}
