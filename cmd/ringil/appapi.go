// appapi.go: the settings an app changes through serve
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	stderrors "errors"
	"io"
	"maps"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/agilira/argus"
	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus"
	agent "github.com/agilira/ringil-agent-sdk"

	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/mcp"
	"github.com/agilira/ringil-agent-sdk/secrets"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/skills"
)

// The settings API, mounted on serve behind its guard (the token, or the
// app's session):
//
//	GET    /v1/settings                          models, connections, limits, keys set, MCP servers, skills, profiles
//	PUT    /v1/settings/models                   {"models":["provider:model",...]} the first answers, the others stand in
//	PUT    /v1/settings/limits                   {"max_cost","workflow_cost"} US dollars, 0 none
//	PUT    /v1/settings/voice                    {"transcribe":{"provider","model"},"speech":{"provider","model","voice"}}
//	PUT    /v1/settings/providers/{name}         {"kind"?,"base"?,"key_env"?} a connection of one's own, or a built-in's address
//	DELETE /v1/settings/providers/{name}         remove it
//	GET    /v1/settings/providers/{name}/models  the models the provider lists
//	PUT    /v1/settings/secrets/{name}           {"value"} kept in the secrets store; never read back
//	DELETE /v1/settings/secrets/{name}           remove it
//	POST   /v1/settings/mcp_servers              {"name","command"|"url","env"?,"headers"?} add and try one
//	DELETE /v1/settings/mcp_servers/{name}       remove it
//	POST   /v1/settings/skills                   {"url"} install one from GitHub
//	DELETE /v1/settings/skills/{name}            remove it
//
// Every change is checked as the whole file would be before it is written
// to ringil.yaml (a backup first, the rest of the file untouched); serve
// takes it at the next run.
func (c *cli) mountSettings(ctx *orpheus.Context, srv *serve.Server) {
	routes := map[string]http.HandlerFunc{
		"GET /v1/settings":                         c.getSettings(ctx),
		"PUT /v1/settings/models":                  c.putModels,
		"PUT /v1/settings/limits":                  c.putLimits,
		"PUT /v1/settings/voice":                   c.putVoice,
		"PUT /v1/settings/providers/{name}":        c.putProvider,
		"DELETE /v1/settings/providers/{name}":     c.deleteProvider,
		"GET /v1/settings/providers/{name}/models": c.providerModels(ctx),
		"PUT /v1/settings/secrets/{name}":          c.putSecret(ctx),
		"DELETE /v1/settings/secrets/{name}":       c.deleteSecret(ctx),
		"POST /v1/settings/mcp_servers":            c.postMCP(ctx),
		"DELETE /v1/settings/mcp_servers/{name}":   c.deleteMCP,
		"POST /v1/settings/skills":                 c.postSkill,
		"DELETE /v1/settings/skills/{name}":        c.deleteSkill,
	}
	for pattern, h := range routes {
		srv.Mount(pattern, h)
	}
}

// Settings is what GET /v1/settings answers: never a secret's value.
type Settings struct {
	Models       []string       `json:"models"`
	Providers    []ProviderInfo `json:"providers"`
	MaxCost      float64        `json:"max_cost,omitzero"`
	WorkflowCost float64        `json:"workflow_cost,omitzero"`
	SecretsStore string         `json:"secrets_store,omitzero"`
	MCPServers   []MCPInfo      `json:"mcp_servers"`
	Skills       []skills.Info  `json:"skills"`
	Profiles     []string       `json:"profiles"`
	Transcribe   VoiceModel     `json:"transcribe"`
	Speech       VoiceModel     `json:"speech"`
	// Restart names what was changed that only a start of serve takes
	// (POST /v1/restart); empty, nothing.
	Restart string `json:"restart,omitzero"`
}

// VoiceModel is the model of one half of the voice; no model, it is off.
type VoiceModel struct {
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
	Voice    string `json:"voice,omitempty"` // speech only
}

// ProviderInfo is a connection: where, and whether its key is set.
type ProviderInfo struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Base    string `json:"base,omitzero"`
	KeyEnv  string `json:"key_env,omitzero"`
	Builtin bool   `json:"builtin,omitzero"`
	// KeySet: the key is there (in the store, or the environment without
	// one); ChatGPT and servers with no key are always ready.
	KeySet bool `json:"key_set"`
}

// MCPInfo is an MCP server of ringil.yaml.
type MCPInfo struct {
	Name    string   `json:"name"`
	Command []string `json:"command,omitzero"`
	URL     string   `json:"url,omitzero"`
}

func (c *cli) getSettings(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f := c.conf()
		mods := c.caps.get(c)
		out := Settings{Models: nonNil(f.textModels(mods)), MaxCost: f.MaxCost, WorkflowCost: f.WorkflowCost,
			SecretsStore: f.Secrets.Store, Profiles: names(f.Profiles), MCPServers: []MCPInfo{}, Skills: []skills.Info{},
			Transcribe: f.voiceModel(mods, catalog.Transcribe), Speech: f.voiceModel(mods, catalog.Speech)}
		res, _ := c.resolver(octx)
		for _, name := range providerNames(f) {
			ep, err := f.endpointNamed(name)
			if err != nil {
				continue
			}
			_, builtin := native(name)
			out.Providers = append(out.Providers, ProviderInfo{Name: name, Kind: ep.kind, Base: ep.base, KeyEnv: ep.keyName,
				Builtin: builtin, KeySet: res != nil && c.reachableIn(r.Context(), res, ep)})
		}
		for _, name := range sortedKeys(f.MCPServers) {
			e := f.MCPServers[name]
			out.MCPServers = append(out.MCPServers, MCPInfo{Name: name, Command: append([]string{e.Command}, e.Args...), URL: e.URL})
			if e.Command == "" {
				out.MCPServers[len(out.MCPServers)-1].Command = nil
			}
		}
		if cat, err := c.skillCatalog(octx); err == nil && cat != nil {
			out.Skills = cat.List()
		}
		out.Restart = c.restartNeeded()
		writeJSON(w, http.StatusOK, out)
	}
}

// restartNeeded names what changed since serve started that only a start
// takes; "" for nothing.
func (c *cli) restartNeeded() string {
	if c.settings == nil || c.settings.started == nil {
		return ""
	}
	return restartFor(c.settings.started, c.conf())
}

// providerNames are the natives and the file's own, sorted.
func providerNames(f *config) []string {
	all := nativeNames()
	for _, p := range f.Providers {
		if !slices.Contains(all, p.Name) {
			all = append(all, p.Name)
		}
	}
	slices.Sort(all)
	return all
}

// voiceModel is the first model with cap, as the voice settings show it.
func (f *config) voiceModel(mod catalog.Modalities, cap catalog.Capability) VoiceModel {
	list := f.withCap(mod, f.listed(), cap)
	if len(list) == 0 {
		return VoiceModel{}
	}
	out := VoiceModel{Provider: list[0].provider, Model: list[0].model}
	if p, ok := f.entry(list[0].provider); ok && cap == catalog.Speech {
		out.Voice = p.Voice
	}
	return out
}

// reachableIn: ep needs no key, or its key is there.
func (c *cli) reachableIn(ctx context.Context, res secrets.Resolver, ep endpoint) bool {
	if ep.kind == providerChatGPT || ep.keyName == "" {
		return true
	}
	key, err := keyFunc(res, ep.keyName)(ctx)
	return err == nil && key != ""
}

type modelsIn struct {
	Models []string `json:"models"`
}

// putModels sets the models that write text, in order: the providers
// they are at go first, in that order, and in each its listed ones before
// its others. A model that only wrote text and is not listed goes.
func (c *cli) putModels(w http.ResponseWriter, r *http.Request) {
	var in modelsIn
	if !decodeJSON(w, r, &in) {
		return
	}
	list, err := parseModels(in.Models)
	if err != nil {
		fail(w, http.StatusBadRequest, "SETTINGS_INPUT", describe(err))
		return
	}
	mods := c.caps.get(c)
	c.changeProviders(w, func(next *config) *refusal {
		next.Providers = withTextModels(next, mods, list)
		return nil
	})
}

// withTextModels is f's providers with list as the models that write
// text (putModels): the providers list names first, in its order, then
// the others; in each, its listed models, then its others but those that
// only wrote text.
func withTextModels(f *config, mod catalog.Modalities, list []modelRef) []providerEntry {
	var out []providerEntry
	for _, m := range list {
		out = withProvider(out, f, m.provider)
	}
	for _, p := range f.Providers {
		out = withProvider(out, f, p.Name)
	}
	for i := range out {
		out[i].Models = textModelsOf(f, mod, out[i].Name, list)
	}
	return out
}

// withProvider is out with name's entry of f (without its models) last,
// unless it is there.
func withProvider(out []providerEntry, f *config, name string) []providerEntry {
	if slices.ContainsFunc(out, func(p providerEntry) bool { return p.Name == name }) {
		return out
	}
	p, _ := f.entry(name)
	p.Name, p.Models = name, nil
	return append(out, p)
}

// chatCaps are what a model that only chats can do: putModels's list
// decides those models.
var chatCaps = catalog.SetOf(catalog.Text, catalog.Images, catalog.Video, catalog.PDF, catalog.WebSearch)

// textModelsOf are name's models: those of list, then f's others that do
// more than chat (voice, embeddings, making images), or that profiles
// keep to themselves.
func textModelsOf(f *config, mod catalog.Modalities, name string, list []modelRef) []modelEntry {
	var models []modelEntry
	has := func(id string) bool {
		return slices.ContainsFunc(models, func(e modelEntry) bool { return e.ID == id })
	}
	for _, m := range list {
		if m.provider == name && !has(m.model) {
			models = append(models, keepCaps(f, m))
		}
	}
	old, _ := f.entry(name)
	for _, e := range old.Models {
		if (e.OnlyChosen || f.capsOf(mod, modelRef{name, e.ID})&^chatCaps != 0) && !has(e.ID) {
			models = append(models, e)
		}
	}
	return models
}

// keepCaps is m's entry as f has it, or a new one; listed, it answers in
// Automatic (no longer kept for the profiles that choose it).
func keepCaps(f *config, m modelRef) modelEntry {
	if p, ok := f.entry(m.provider); ok {
		for _, e := range p.Models {
			if e.ID == m.model {
				e.OnlyChosen = false
				return e
			}
		}
	}
	return modelEntry{ID: m.model}
}

type limitsIn struct {
	MaxCost      float64 `json:"max_cost"`
	WorkflowCost float64 `json:"workflow_cost"`
}

func (c *cli) putLimits(w http.ResponseWriter, r *http.Request) {
	var in limitsIn
	if !decodeJSON(w, r, &in) {
		return
	}
	c.change(w, func(next *config) *refusal {
		next.MaxCost, next.WorkflowCost = in.MaxCost, in.WorkflowCost
		return nil
	}, func(ed *edit) {
		ed.set("max_cost", zeroAsNone(in.MaxCost))
		ed.set("workflow_cost", zeroAsNone(in.WorkflowCost))
	})
}

// zeroAsNone: a limit of 0 is no limit, so its key goes.
func zeroAsNone(v float64) interface{} {
	if v == 0 {
		return nil
	}
	return v
}

type voiceIn struct {
	Transcribe VoiceModel `json:"transcribe"`
	Speech     VoiceModel `json:"speech"`
}

// putVoice sets the model that transcribes and the one that speaks, with
// its voice: each goes to its provider (the main one when none is given),
// and the voice models set before go.
func (c *cli) putVoice(w http.ResponseWriter, r *http.Request) {
	var in voiceIn
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Transcribe.Voice != "" {
		fail(w, http.StatusBadRequest, "SETTINGS_INPUT", "a voice is for speech, not transcription")
		return
	}
	mods := c.caps.get(c)
	c.changeProviders(w, func(next *config) *refusal {
		next.Providers = withVoice(next, mods, catalog.Transcribe, in.Transcribe)
		next.Providers = withVoice(next, mods, catalog.Speech, in.Speech)
		return nil
	})
}

// withVoice is f's providers with v as the model of cap: before it, no
// model has cap (one that had it alone goes, one that does more keeps the
// rest; those profiles keep to themselves stay as they are); v's goes
// last in its provider (the first OpenAI-compatible one when none is
// given), with its voice.
func withVoice(f *config, mod catalog.Modalities, cap catalog.Capability, v VoiceModel) []providerEntry {
	out := make([]providerEntry, 0, len(f.Providers)+1)
	for _, p := range f.Providers {
		p.Models = withoutCap(f, mod, p.Name, p.Models, cap)
		if cap == catalog.Speech {
			p.Voice = ""
		}
		out = append(out, p)
	}
	if v.Model == "" {
		return out
	}
	name := cmp.Or(v.Provider, firstCompatible(f, out))
	i := slices.IndexFunc(out, func(p providerEntry) bool { return p.Name == name })
	if i < 0 {
		out, i = append(out, providerEntry{Name: name}), len(out)
	}
	out[i].Models = withCapModel(f, mod, name, out[i].Models, v.Model, cap)
	if cap == catalog.Speech {
		out[i].Voice = v.Voice
	}
	return out
}

// withCapModel is models with id having cap: the entry there gets it (said
// whole, and first among those that have it, as no other has it now), a
// new one goes last.
func withCapModel(f *config, mod catalog.Modalities, name string, models []modelEntry, id string, cap catalog.Capability) []modelEntry {
	models = slices.Clone(models)
	for j, e := range models {
		if e.ID == id {
			caps := f.capsOf(mod, modelRef{name, id}) | catalog.SetOf(cap)
			if len(e.Caps) > 0 {
				caps = capsSet(e.Caps) | catalog.SetOf(cap)
			}
			e.Caps = nil
			for _, c := range caps.List() {
				e.Caps = append(e.Caps, c.String())
			}
			models[j] = e
			return models
		}
	}
	return append(models, modelEntry{ID: id, Caps: []string{cap.String()}})
}

// withoutCap is models without capability cap (withVoice).
func withoutCap(f *config, mod catalog.Modalities, name string, models []modelEntry, cap catalog.Capability) []modelEntry {
	var out []modelEntry
	for _, e := range models {
		caps := f.capsOf(mod, modelRef{name, e.ID})
		switch {
		case e.OnlyChosen || !caps.Has(cap):
			out = append(out, e)
		case caps != catalog.SetOf(cap):
			rest := caps &^ catalog.SetOf(cap)
			e.Caps = nil
			for _, c := range rest.List() {
				e.Caps = append(e.Caps, c.String())
			}
			out = append(out, e)
		}
	}
	return out
}

// firstCompatible is the first OpenAI-compatible provider of list (the
// voice and embeddings speak that API), "" for none.
func firstCompatible(f *config, list []providerEntry) string {
	for _, p := range list {
		if ep, err := f.endpointNamed(p.Name); err == nil && ep.kind == providerOpenAI {
			return p.Name
		}
	}
	return ""
}

type providerIn struct {
	Kind   string `json:"kind,omitempty"`
	Base   string `json:"base,omitempty"`
	KeyEnv string `json:"key_env,omitempty"`
}

// putProvider makes a provider, or changes where one is and its key; a
// new one goes last.
func (c *cli) putProvider(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var in providerIn
	if !decodeJSON(w, r, &in) {
		return
	}
	c.changeProviders(w, func(next *config) *refusal {
		i := slices.IndexFunc(next.Providers, func(p providerEntry) bool { return p.Name == name })
		if i < 0 {
			next.Providers, i = append(next.Providers, providerEntry{Name: name}), len(next.Providers)
		}
		next.Providers[i].Kind, next.Providers[i].Base, next.Providers[i].Key = in.Kind, in.Base, in.KeyEnv
		return nil
	})
}

func (c *cli) deleteProvider(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	c.changeProviders(w, func(next *config) *refusal {
		i := slices.IndexFunc(next.Providers, func(p providerEntry) bool { return p.Name == name })
		if i < 0 {
			return notFound("no provider " + name + " in ringil.yaml")
		}
		next.Providers = slices.Delete(next.Providers, i, i+1)
		return nil
	})
}

// changeProviders changes the providers section and writes it whole.
func (c *cli) changeProviders(w http.ResponseWriter, apply func(*config) *refusal) {
	var next []providerEntry
	c.change(w, func(f *config) *refusal {
		if r := apply(f); r != nil {
			return r
		}
		next = f.Providers
		return nil
	}, func(ed *edit) { ed.set("providers", providersYAML(next)) })
}

func (c *cli) providerModels(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ep, err := c.conf().endpointNamed(r.PathValue("name"))
		if err != nil {
			fail(w, http.StatusNotFound, "SETTINGS_NOT_FOUND", describe(err))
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
		ids, err := s.models()
		if err != nil {
			fail(w, http.StatusBadGateway, "SETTINGS_PROVIDER", describe(err))
			return
		}
		writeJSON(w, http.StatusOK, map[string][]string{"models": nonNil(chatModels(ids))})
	}
}

func (c *cli) resolveModelsAuth(ctx context.Context, s *setup, res secrets.Resolver, ep endpoint) error {
	if ep.kind == providerChatGPT {
		sess, err := c.chatgptSession(res)
		if err != nil {
			return err
		}
		s.session = sess
	}
	if ep.keyName != "" {
		k, err := keyFunc(res, ep.keyName)(ctx)
		if err != nil {
			return err
		}
		s.key = k
	}
	return nil
}

type secretIn struct {
	Value string `json:"value"`
}

func (c *cli) putSecret(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in secretIn
		if !decodeJSON(w, r, &in) {
			return
		}
		st, name, ok := c.secretStore(w, r, octx)
		if !ok {
			return
		}
		if in.Value == "" || len(in.Value) > 64<<10 || strings.ContainsRune(in.Value, 0) {
			fail(w, http.StatusBadRequest, "SETTINGS_INPUT", "a secret is 1 byte to 64 KiB of text")
			return
		}
		if err := st.Set(r.Context(), name, in.Value); err != nil {
			fail(w, http.StatusInternalServerError, "SETTINGS_SECRETS", describe(err))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (c *cli) deleteSecret(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		st, name, ok := c.secretStore(w, r, octx)
		if !ok {
			return
		}
		if err := st.Delete(r.Context(), name); err != nil {
			fail(w, http.StatusInternalServerError, "SETTINGS_SECRETS", describe(err))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// secretStore is the store a secret goes to, and its name, checked.
func (c *cli) secretStore(w http.ResponseWriter, r *http.Request, octx *orpheus.Context) (secrets.Store, string, bool) {
	return c.secretStoreNamed(w, r, octx, r.PathValue("name"))
}

// secretStoreNamed is secretStore for the secret name.
func (c *cli) secretStoreNamed(w http.ResponseWriter, r *http.Request, octx *orpheus.Context, name string) (secrets.Store, string, bool) {
	if err := secrets.ValidateName(name); err != nil {
		fail(w, http.StatusBadRequest, "SETTINGS_INPUT", describe(err))
		return nil, "", false
	}
	base, err := c.baseResolver(octx)
	if err != nil {
		fail(w, http.StatusInternalServerError, "SETTINGS_SECRETS", describe(err))
		return nil, "", false
	}
	unlock := c.lockKeep() // one store, even for two first keys at once
	st, created, err := c.appStore(r.Context(), base)
	unlock()
	switch {
	case err != nil:
		fail(w, http.StatusInternalServerError, "SETTINGS_SECRETS", "no secrets store could be opened or set up: "+describe(err))
		return nil, "", false
	case st == nil:
		fail(w, http.StatusConflict, "SETTINGS_NO_STORE", "serve runs without a configuration directory: no secrets store can be set up")
		return nil, "", false
	}
	if created {
		if err := c.settings.settle(settleWait); err != nil {
			fail(w, http.StatusConflict, "SETTINGS_NOT_APPLIED", "saved in ringil.yaml, but not in force: "+describe(err))
			return nil, "", false
		}
	}
	return st, name, true
}

func (c *cli) postMCP(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var e mcp.Entry
		if !decodeJSON(w, r, &e) {
			return
		}
		if err := e.Check(); err != nil {
			fail(w, http.StatusBadRequest, "SETTINGS_INPUT", describe(err))
			return
		}
		if c.settings == nil || c.settings.path == "" {
			fail(w, http.StatusConflict, "SETTINGS_NO_FILE", "serve runs without a configuration directory: there is no ringil.yaml to change")
			return
		}
		added, err := c.addMCP(r.Context(), e, func() (secrets.Resolver, error) { return c.resolver(octx) })
		c.answerMCPAdded(w, added, err)
	}
}

func (c *cli) answerMCPAdded(w http.ResponseWriter, added mcp.Added, err error) {
	switch {
	case errors.HasCode(err, mcp.ErrConnect), errors.HasCode(err, errMCPNextSession): // saved, but not started now
		if serr := c.settings.settle(settleWait); serr != nil {
			fail(w, http.StatusConflict, "SETTINGS_NOT_APPLIED", "saved in ringil.yaml, but not in force: "+describe(serr))
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"tools": []string{}, "missing": []string{}, "warning": agent.ModelMessage(err)})
	case errors.HasCode(err, errMCPExists):
		fail(w, http.StatusConflict, "SETTINGS_EXISTS", agent.ModelMessage(err))
	case err != nil:
		fail(w, http.StatusBadRequest, "SETTINGS_MCP", describe(err))
	default:
		if serr := c.settings.settle(settleWait); serr != nil {
			fail(w, http.StatusConflict, "SETTINGS_NOT_APPLIED", "saved in ringil.yaml, but not in force: "+describe(serr))
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"tools": nonNil(added.Tools), "missing": nonNil(added.Missing)})
	}
}

func (c *cli) deleteMCP(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	c.change(w, func(next *config) *refusal {
		if _, ok := next.MCPServers[name]; !ok {
			return notFound("no MCP server " + name)
		}
		delete(next.MCPServers, name)
		return nil
	}, func(ed *edit) { ed.set("mcp_servers."+name, nil) })
}

type skillIn struct {
	URL string `json:"url"`
}

func (c *cli) postSkill(w http.ResponseWriter, r *http.Request) {
	var in skillIn
	if !decodeJSON(w, r, &in) {
		return
	}
	dir, err := c.skillsDir()
	if err != nil {
		fail(w, http.StatusInternalServerError, "SETTINGS_SKILLS", describe(err))
		return
	}
	inst, err := skills.InstallGitHub(r.Context(), in.URL, dir, skills.GitHub{})
	if err != nil {
		fail(w, http.StatusBadRequest, "SETTINGS_SKILLS", describe(err))
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"name": inst.Name, "description": inst.Description, "source": inst.Source})
}

func (c *cli) deleteSkill(w http.ResponseWriter, r *http.Request) {
	dir, err := c.skillsDir()
	if err == nil {
		err = skills.Remove(dir, r.PathValue("name"))
	}
	switch {
	case errors.HasCode(err, skills.ErrNotFound):
		fail(w, http.StatusNotFound, "SETTINGS_NOT_FOUND", describe(err))
		return
	case err != nil:
		fail(w, http.StatusBadRequest, "SETTINGS_SKILLS", describe(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// change writes a change to ringil.yaml when next, the whole file with
// it, passes every check; the rest of the file stays as it is.
// refusal is a change refused before anything is written.
type refusal struct {
	status     int
	code, what string
}

func notFound(what string) *refusal {
	return &refusal{http.StatusNotFound, "SETTINGS_NOT_FOUND", what}
}

// change makes one change to ringil.yaml, one at a time, on the file as
// it is on disk (a change by hand, or by the request before, is counted;
// a file that is not valid is said, not changed on top): mutate checks and
// makes the change on a copy, which must pass every check a revision
// passes; then apply writes it, and the watcher is woken.
func (c *cli) change(w http.ResponseWriter, mutate func(next *config) *refusal, apply func(*edit)) {
	if c.writeChangeLocked(w, mutate, apply) {
		c.answerInForce(w)
	}
}

func (c *cli) writeChangeLocked(w http.ResponseWriter, mutate func(next *config) *refusal, apply func(*edit)) bool {
	defer c.lockKeep()()
	path := ""
	if c.settings != nil {
		path = c.settings.path
	}
	if path == "" {
		fail(w, http.StatusConflict, "SETTINGS_NO_FILE", "serve runs without a configuration directory: there is no ringil.yaml to change")
		return false
	}
	cur, err := c.settings.onDisk(c)
	if err != nil {
		fail(w, http.StatusConflict, "SETTINGS_FILE", "ringil.yaml on disk is not valid, fix it first: "+describe(err))
		return false
	}
	next := cur.clone()
	if r := mutate(next); r != nil {
		fail(w, r.status, r.code, r.what)
		return false
	}
	err = next.Validate()
	if err == nil {
		err = c.settings.acceptable()
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "SETTINGS_INPUT", describe(err))
		return false
	}
	if err := writeSettings(path, apply); err != nil {
		fail(w, http.StatusInternalServerError, "SETTINGS_WRITE", describe(err))
		return false
	}
	return true
}

// answerInForce answers an edit written to ringil.yaml once it is in
// force (settle), or with why it is not: saved, but the last good
// revision stays.
func (c *cli) answerInForce(w http.ResponseWriter) {
	if err := c.settings.settle(settleWait); err != nil {
		fail(w, http.StatusConflict, "SETTINGS_NOT_APPLIED", "saved in ringil.yaml, but not in force: "+describe(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeSettings changes the file through argus's writer, after a backup.
// The caller holds keepMu.
func writeSettings(path string, apply func(*edit)) error {
	wr, err := argus.NewConfigWriter(path, argus.FormatYAML, nil)
	if err != nil {
		return errors.Wrap(err, ErrUsage, path+" cannot be edited")
	}
	ed := &edit{w: wr}
	apply(ed)
	if ed.err != nil {
		return ed.err
	}
	if err := keepBackup(path); err != nil {
		return err
	}
	return wr.WriteConfig()
}

// clone is f with its own maps, for a change checked before it is written.
func (f *config) clone() *config {
	next := *f
	next.Providers = slices.Clone(f.Providers)
	next.MCPServers = maps.Clone(f.MCPServers)
	next.Profiles = maps.Clone(f.Profiles)
	return &next
}

// decodeJSON reads one JSON object of known fields, at most 64 KiB.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return decodeJSONLimit(w, r, v, 64<<10)
}

// decodeJSONLimit is decodeJSON for a body of at most limit bytes, sent
// as application/json, as the API's own routes take it.
func decodeJSONLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	data, ok := jsonBody(w, r, limit)
	if !ok {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil || dec.More() {
		fail(w, http.StatusBadRequest, "SETTINGS_INPUT", "the body is not one JSON object of the expected fields")
		return false
	}
	return true
}

// jsonBody is the body, of at most limit bytes, sent as application/json.
func jsonBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/json" {
		fail(w, http.StatusUnsupportedMediaType, "SETTINGS_INPUT", "send application/json")
		return nil, false
	}
	return readBody(w, r, limit)
}

func readBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err == nil {
		return data, true
	}
	var tooBig *http.MaxBytesError
	if stderrors.As(err, &tooBig) {
		fail(w, http.StatusRequestEntityTooLarge, "SETTINGS_INPUT", "the body is larger than "+strconv.FormatInt(limit>>10, 10)+" KiB")
		return nil, false
	}
	fail(w, http.StatusBadRequest, "SETTINGS_INPUT", "cannot read the request body")
	return nil, false
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, errCode, message string) {
	writeJSON(w, code, map[string]map[string]string{"error": {"code": errCode, "message": message}})
}

// nonNil is list, [] for none: an app reads a list, not null.
func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}
