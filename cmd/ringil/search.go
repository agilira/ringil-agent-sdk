// search.go: the search providers, in order under the router as the models
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/configfile"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/provider/fallback"
	"github.com/agilira/ringil-agent-sdk/provider/gemini"
	"github.com/agilira/ringil-agent-sdk/secrets"
	"github.com/agilira/ringil-agent-sdk/tools/websearch"
)

// searchNative is a search service ringil knows: its key's name in the
// secrets, and how it is reached.
type searchNative struct {
	Name, Title, Key string
	make             func(websearch.Config) (websearch.Service, error)
}

// searchNatives are the search providers, as Settings offers them.
var searchNatives = []searchNative{
	{"tavily", "Tavily", "TAVILY_API_KEY", websearch.NewTavily},
	{"brave", "Brave Search", "BRAVE_API_KEY", websearch.NewBrave},
	{"exa", "Exa", "EXA_API_KEY", websearch.NewExa},
	{"perplexity", "Perplexity", "PERPLEXITY_API_KEY", websearch.NewPerplexity},
	{"serpapi", "SerpApi", "SERPAPI_API_KEY", websearch.NewSerpAPI},
}

func searchNamed(name string) (searchNative, bool) {
	i := slices.IndexFunc(searchNatives, func(n searchNative) bool { return n.Name == name })
	if i < 0 {
		return searchNative{}, false
	}
	return searchNatives[i], true
}

// checkSearch: search and search_always name known services, each once.
func (f *config) checkSearch() error {
	for field, list := range map[string][]string{"search": f.Search, "search_always": f.SearchAlways} {
		for i, name := range list {
			if _, ok := searchNamed(name); !ok {
				return errors.New(clierr.Usage, field+": "+name+" is not a search provider (tavily, brave, exa, perplexity, serpapi)")
			}
			if slices.Contains(list[:i], name) {
				return errors.New(clierr.Usage, field+": "+name+" twice")
			}
		}
	}
	return nil
}

// keyedSearch are the search providers of the list with a key, in order.
func (c *cli) keyedSearch(ctx context.Context, res secrets.Resolver) []searchNative {
	var out []searchNative
	for _, name := range c.conf().Search {
		n, ok := searchNamed(name)
		if !ok {
			continue
		}
		if set, _ := c.keyState(ctx, res, providers.Endpoint{Name: n.Name, KeyName: n.Key}); set {
			out = append(out, n)
		}
	}
	return out
}

// searchers are the search providers web_search goes through, in order:
// those with a key, the ones marked always first (the one ticked is the
// one that searches, audit 04/12), the others standing in.
func (c *cli) searchers(ctx context.Context, res secrets.Resolver) []searchNative {
	list := c.keyedSearch(ctx, res)
	always := func(n searchNative) bool { return slices.Contains(c.conf().SearchAlways, n.Name) }
	slices.SortStableFunc(list, func(a, b searchNative) int {
		switch {
		case always(a) == always(b):
			return 0
		case always(a):
			return -1
		}
		return 1
	})
	return list
}

// searchAlways: a search provider of the list with a key is marked to
// search always: the models' own search is then off, web_search serves
// them all (04/12). Keys not read: not always, the model's own search on.
func (c *cli) searchAlways(ctx context.Context, res secrets.Resolver) bool {
	if res == nil || len(c.conf().SearchAlways) == 0 {
		return false
	}
	return slices.ContainsFunc(c.keyedSearch(ctx, res), func(n searchNative) bool { return slices.Contains(c.conf().SearchAlways, n.Name) })
}

// ownSearchOn: the agent asks the model to search by itself, where its
// provider can: not when a search provider is to search always.
func (c *cli) ownSearchOn(ctx *orpheus.Context) bool {
	res, err := c.resolver(ctx)
	return err != nil || !c.searchAlways(ctx.Context(), res)
}

// searchService is the service of a search provider, its key read from
// the secrets at each search.
func (c *cli) searchService(ctx *orpheus.Context, res secrets.Resolver, n searchNative) (websearch.Service, error) {
	return n.make(websearch.Config{Key: keyFunc(res, n.Key), AllowHTTP: c.flagBool(ctx, "allow-http")})
}

// searchTool is web_search on the search providers with a key, in order:
// one that does not answer hands over to the next, said in the log, as
// the models do. Nil without one.
func (c *cli) searchTool(ctx *orpheus.Context) (agent.Tool, error) {
	res, err := c.resolver(ctx)
	if err != nil || res == nil {
		return nil, err
	}
	var list []websearch.Service
	for _, n := range c.searchers(ctx.Context(), res) {
		s, err := c.searchService(ctx, res, n)
		if err != nil {
			return nil, err
		}
		list = append(list, checkedSearch{Service: guardedSearch{s, c.guards.For("search "+n.Name, "")},
			key:  func(ctx context.Context) string { return keyNow(ctx, res, n.Key) },
			note: func(key, state string) { c.noteKey(n.Key, key, state) }})
	}
	if len(list) == 0 {
		return nil, nil
	}
	s, err := websearch.New(list, fallback.Config{OnSwitch: c.switched, Reason: describe})
	if err != nil {
		return nil, err
	}
	return websearch.Tool(s), nil
}

// withRemote is reg with web_search, when a search provider has a key,
// then the remote tools (MCP, A2A): one of these named as a tool already
// there is left out, said in the log, and the run goes on (audit 03/12).
func (c *cli) withRemote(ctx *orpheus.Context, reg agent.Registry, remote []agent.Tool) (agent.Registry, error) {
	t, err := c.searchTool(ctx)
	if err != nil {
		return reg, err
	}
	if t != nil {
		if reg, err = reg.With(t); err != nil {
			return reg, err
		}
	}
	return c.addEach(reg, remote), nil
}

// The search providers' API, mounted with the settings:
//
//	GET    /v1/settings/search                the providers ringil knows, and the list in order
//	PUT    /v1/settings/search                {"order":[name,...]} the list: added, removed, ordered
//	PUT    /v1/settings/search/{name}         {"always":bool} it searches for every model, those with a search of their own too
//	GET    /v1/settings/search/status?model=  who searches for that model ("provider:model"): its own search, and the providers with a key
//	POST   /v1/settings/search/{name}/verify  try its key (Tavily's check is free; the others search once):
//	                                          204; 400 PROVIDER_KEY_REFUSED (none, or refused); 502 SETTINGS_VERIFY (anything else)
//
// Keys go with PUT /v1/settings/secrets/{key}, the provider's key name.
func (c *cli) mountSearch(ctx *orpheus.Context, mount func(string, http.HandlerFunc)) {
	mount("GET /v1/settings/search", c.getSearch(ctx))
	mount("PUT /v1/settings/search", c.putSearch)
	mount("PUT /v1/settings/search/{name}", c.putSearchAlways)
	mount("GET /v1/settings/search/status", c.searchStatus(ctx))
	mount("POST /v1/settings/search/{name}/verify", c.verifySearch(ctx))
}

// SearchView is a search provider as the app shows it.
type SearchView struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// Key is the name of its secret; KeySet, KeyHint as for the models.
	Key     string `json:"key"`
	KeySet  bool   `json:"key_set"`
	KeyHint string `json:"key_hint,omitzero"`
	// KeyCheck is the key's last answer: "ok", "refused"; "" not known.
	KeyCheck string `json:"key_check,omitzero"`
	// Always: it searches for every model, those with a search of their
	// own too.
	Always bool `json:"always,omitzero"`
}

// SearchSettings is what GET /v1/settings/search answers: the providers
// ringil knows, and the list in use, in order.
type SearchSettings struct {
	Natives []SearchView `json:"natives"`
	List    []string     `json:"list"`
}

func (c *cli) getSearch(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		res, _ := c.resolver(octx)
		out := SearchSettings{Natives: make([]SearchView, 0, len(searchNatives)), List: append([]string{}, c.conf().Search...)}
		for _, n := range searchNatives {
			v := SearchView{Name: n.Name, Title: n.Title, Key: n.Key, Always: slices.Contains(c.conf().SearchAlways, n.Name)}
			if key := keyNow(r.Context(), res, n.Key); key != "" { // read once (audit 03/12)
				v.KeySet, v.KeyHint, v.KeyCheck = true, keyHint(key), c.keyCheckOf(n.Key, key)
			}
			out.Natives = append(out.Natives, v)
		}
		writeJSON(w, http.StatusOK, out)
	}
}

// SearchStatus is who searches the web for a model, as the app's globe
// shows it: Own, its own search (Claude, ChatGPT, Gemini: first, unless
// a search provider is to search always); List, the search providers
// with a key, in order, for the others. Neither: the model cannot search.
type SearchStatus struct {
	Own  bool          `json:"own"`
	List []SearchNamed `json:"list"`
}

// SearchNamed is a search provider by its name and its title.
type SearchNamed struct {
	Name  string `json:"name"`
	Title string `json:"title"`
}

// ownSearch are the kinds whose adapter has a search of its own (Vertex's
// takes no other tool with it: ringil always has some).
var ownSearch = []string{providers.Anthropic, providers.ChatGPT, providers.Gemini}

// searchesItself: m's adapter searches by itself, as the globe says it:
// a native provider at its own address (a gateway of the same kind may
// not, audit 03/12), Gemini from 3 on.
func searchesItself(ep providers.Endpoint, m providers.Ref) bool {
	n, isNative := providers.Native(m.Provider)
	atNative := isNative && (ep.Base == "" || strings.TrimRight(ep.Base, "/") == strings.TrimRight(n.Base, "/"))
	return atNative && slices.Contains(ownSearch, ep.Kind) && (ep.Kind != providers.Gemini || gemini.OwnSearch(m.Model))
}

func (c *cli) searchStatus(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m, err := providers.ParseRef(r.URL.Query().Get("model"))
		var ep providers.Endpoint
		if err == nil {
			ep, err = c.conf().Providers.At(m.Provider)
		}
		if err != nil {
			fail(w, http.StatusBadRequest, "SETTINGS_INPUT", describe(err))
			return
		}
		res, err := c.resolver(octx)
		if err != nil { // the keys not read: said, not taken for none (audit 03/12)
			fail(w, http.StatusInternalServerError, "SETTINGS_SECRETS", describe(err))
			return
		}
		out := SearchStatus{Own: searchesItself(ep, m) && !c.searchAlways(r.Context(), res), List: []SearchNamed{}}
		for _, n := range c.searchers(r.Context(), res) {
			out.List = append(out.List, SearchNamed{n.Name, n.Title})
		}
		writeJSON(w, http.StatusOK, out)
	}
}

func (c *cli) putSearch(w http.ResponseWriter, r *http.Request) {
	var in orderIn
	if !decodeJSON(w, r, &in) {
		return
	}
	list := slices.Clone(in.Order)
	var always []string
	c.change(w, func(next *config) *refusal {
		next.Search = list
		// one taken off the list loses its mark: added again, it does not
		// turn the models' own search off by surprise (audit 04/12)
		always = slices.DeleteFunc(slices.Clone(next.SearchAlways), func(s string) bool { return !slices.Contains(list, s) })
		next.SearchAlways = always
		if err := next.checkSearch(); err != nil {
			return &refusal{http.StatusBadRequest, "SETTINGS_INPUT", describe(err)}
		}
		return nil
	}, func(ed *configfile.Edit) {
		setList(ed, "search", list)
		setList(ed, "search_always", always)
	})
}

// alwaysIn is PUT /v1/settings/search/{name}'s body.
type alwaysIn struct {
	Always bool `json:"always"`
}

func (c *cli) putSearchAlways(w http.ResponseWriter, r *http.Request) {
	n, ok := searchNamed(r.PathValue("name"))
	if !ok {
		fail(w, http.StatusNotFound, "SETTINGS_NOT_FOUND", "no search provider "+r.PathValue("name"))
		return
	}
	var in alwaysIn
	if !decodeJSON(w, r, &in) {
		return
	}
	var list []string
	c.change(w, func(next *config) *refusal {
		if in.Always && !slices.Contains(next.Search, n.Name) {
			return &refusal{http.StatusBadRequest, "SETTINGS_INPUT", n.Name + " is not in the search list: add it first"}
		}
		list = slices.DeleteFunc(slices.Clone(next.SearchAlways), func(s string) bool { return s == n.Name })
		if in.Always {
			list = append(list, n.Name)
		}
		next.SearchAlways = list
		return nil
	}, func(ed *configfile.Edit) { setList(ed, "search_always", list) })
}

// setList writes list under key, none taking the key off.
func setList(ed *configfile.Edit, key string, list []string) {
	if len(list) == 0 {
		ed.Set(key, nil)
	} else {
		ed.Set(key, list)
	}
}

func (c *cli) verifySearch(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		n, ok := searchNamed(r.PathValue("name"))
		if !ok {
			fail(w, http.StatusNotFound, "SETTINGS_NOT_FOUND", "no search provider "+r.PathValue("name"))
			return
		}
		res, err := c.resolver(octx)
		if err != nil {
			fail(w, http.StatusInternalServerError, "SETTINGS_SECRETS", describe(err))
			return
		}
		s, err := c.searchService(octx, res, n)
		if err == nil {
			key := keyNow(r.Context(), res, n.Key)
			err = websearch.Verify(r.Context(), s)
			c.noteKey(n.Key, key, keyAnswered(err))
		}
		switch {
		case err == nil:
		case errors.HasCode(err, agent.ErrProviderAuth): // as the models' keys
			fail(w, http.StatusBadRequest, "PROVIDER_KEY_REFUSED", "the key was refused")
			return
		default: // no credit, down, not reached: said, the key not blamed
			fail(w, http.StatusBadGateway, "SETTINGS_VERIFY", agent.ModelMessage(err))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
