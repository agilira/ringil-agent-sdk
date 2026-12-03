// search.go: the search providers, in order under the router as the models
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"net/http"
	"slices"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fallback"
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
}

func searchNamed(name string) (searchNative, bool) {
	i := slices.IndexFunc(searchNatives, func(n searchNative) bool { return n.Name == name })
	if i < 0 {
		return searchNative{}, false
	}
	return searchNatives[i], true
}

// checkSearch: search names known services, each once.
func (f *config) checkSearch() error {
	for i, name := range f.Search {
		if _, ok := searchNamed(name); !ok {
			return errors.New(ErrUsage, "search: "+name+" is not a search provider (tavily, brave, exa, perplexity)")
		}
		if slices.Contains(f.Search[:i], name) {
			return errors.New(ErrUsage, "search: "+name+" twice")
		}
	}
	return nil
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
	for _, name := range c.conf().Search {
		n, ok := searchNamed(name)
		if !ok {
			continue
		}
		if ok, _ := c.keyState(ctx.Context(), res, endpoint{name: n.Name, keyName: n.Key}); !ok {
			continue
		}
		s, err := c.searchService(ctx, res, n)
		if err != nil {
			return nil, err
		}
		list = append(list, s)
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
//	POST   /v1/settings/search/{name}/verify  try its key (Tavily's check is free; the others search once):
//	                                          204; 400 PROVIDER_KEY_REFUSED (none, or refused); 502 SETTINGS_VERIFY (anything else)
//
// Keys go with PUT /v1/settings/secrets/{key}, the provider's key name.
func (c *cli) mountSearch(ctx *orpheus.Context, mount func(string, http.HandlerFunc)) {
	mount("GET /v1/settings/search", c.getSearch(ctx))
	mount("PUT /v1/settings/search", c.putSearch)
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
			v := SearchView{Name: n.Name, Title: n.Title, Key: n.Key}
			v.KeySet, v.KeyHint = c.keyState(r.Context(), res, endpoint{name: n.Name, keyName: n.Key})
			out.Natives = append(out.Natives, v)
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
	c.change(w, func(next *config) *refusal {
		next.Search = list
		if err := next.checkSearch(); err != nil {
			return &refusal{http.StatusBadRequest, "SETTINGS_INPUT", describe(err)}
		}
		return nil
	}, func(ed *edit) {
		if len(list) == 0 {
			ed.set("search", nil)
		} else {
			ed.set("search", list)
		}
	})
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
			err = websearch.Verify(r.Context(), s)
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
