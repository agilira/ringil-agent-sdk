// search.go: Gemini's own web search (agent.Request.WebSearch)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
)

// The steps of a search, in the Interactions API.
const (
	stepSearchCall   = "google_search_call"
	stepSearchResult = "google_search_result"
)

// OwnSearch: model has Google's search next to the functions (Gemini 3
// and later; a 1.x or 2.x is asked without it, audit 03/12).
func OwnSearch(model string) bool {
	m := strings.TrimPrefix(model, "models/")
	return !strings.HasPrefix(m, "gemini-1") && !strings.HasPrefix(m, "gemini-2")
}

// searchFor is req for model: without its own search where the model has
// none, the host's web_search kept.
func searchFor(model string, req *agent.Request) *agent.Request {
	if !req.WebSearch || OwnSearch(model) {
		return req
	}
	r := *req
	r.WebSearch = false
	return &r
}

// googleSearch is Grounding with Google Search, next to the functions
// (Gemini 3 and later; 14 USD a thousand queries past the free ones,
// 03/12).
type googleSearch struct {
	Type string `json:"type"`
}

type wireAnnotation struct {
	Type  string `json:"type"`
	URL   string `json:"url"`
	Title string `json:"title"`
	End   int    `json:"end_index"` // bytes, after the part it supports
}

// redirectHost is Google's: the pages its search found are links through
// it, their site named by the title Google gives (live 03/12: "blog.google").
const redirectHost = "vertexaisearch.cloud.google.com"

// googlePage is a page Google's search found: one through Google's
// redirect is named by the site Google says.
func googlePage(link, title string) agent.Page {
	p := agent.Page{Title: title, URL: link}
	if u, err := url.Parse(link); err == nil && u.Hostname() == redirectHost {
		p.Site = title
	}
	return p
}

// searchStep is what a search step holds as it streams: a call's queries,
// a result as it came (sent back whole), the pages a text cites.
type searchStep struct {
	queries []string
	callID  string
	result  any
	isError bool
	cites   []agent.Cite
}

func (s *searchStep) apply(d delta) {
	var args struct {
		Query   string   `json:"query"`
		Queries []string `json:"queries"`
	}
	_ = json.Unmarshal(d.Arguments, &args) // live 03/12: the queries in arguments
	// each delta's, each once: deltas that repeat them pile nothing up
	s.queries = agent.DistinctQueries(slices.Concat(s.queries, d.Queries, []string{args.Query}, args.Queries))
	if d.Result != nil {
		s.result = d.Result
	}
	s.isError = s.isError || d.IsError
	for _, a := range d.Annotations {
		if a.Type == "url_citation" && a.URL != "" {
			s.cites = append(s.cites, agent.Cite{End: a.End, Page: googlePage(a.URL, a.Title)})
		}
	}
}

// searchStep adds a search call to msg as a part, and is the step as it
// goes back: its id and signature, as the API wants them.
func (s *stream) searchStep(p *partial, msg *agent.Message) step {
	sig := p.signature.String()
	if p.typ == stepSearchResult {
		s.searchResult(p, msg)
		return step{Type: stepSearchResult, CallID: p.search.callID, Result: p.search.result, IsError: p.search.isError, Signature: sig}
	}
	var args struct {
		Query   string   `json:"query"`
		Queries []string `json:"queries"`
	}
	_ = json.Unmarshal(p.args, &args)
	queries := agent.DistinctQueries(slices.Concat([]string{args.Query}, args.Queries, p.search.queries))
	raw := p.args
	switch {
	case len(p.search.queries) > 0: // said in deltas: the guide's form
		raw, _ = json.Marshal(map[string]any{"queries": queries})
	case len(raw) == 0 || !json.Valid(raw): // nothing said: an empty call, not null (audit 03/12)
		raw = json.RawMessage(`{}`)
	} // else as it came
	n := max(len(queries), 1)
	s.searches += n
	msg.Parts = append(msg.Parts, agent.SearchParts(queries, nil)...)
	s.calls = append(s.calls, searchCall{id: p.id, last: len(msg.Parts) - 1, n: n})
	return step{Type: stepSearchCall, ID: p.id, Arguments: raw, Signature: sig}
}

// searchCall is a search call of the answer: its id, its last part in the
// message, the searches it counted.
type searchCall struct {
	id   string
	last int
	n    int
}

// searchResult gives a result's suggestions to its own call (several
// searches in a turn each keep theirs, audit 03/12); a search that failed
// is not paid.
func (s *stream) searchResult(p *partial, msg *agent.Message) {
	i := slices.IndexFunc(s.calls, func(c searchCall) bool { return c.id == p.search.callID })
	if i < 0 {
		lastSearch(msg, func(part *agent.Part) { part.SetWidget(suggestions(p.search.result)) })
		return
	}
	if p.search.isError {
		s.searches -= s.calls[i].n
		s.calls[i].n = 0
		return
	}
	if at := s.calls[i].last; at < len(msg.Parts) {
		msg.Parts[at].SetWidget(suggestions(p.search.result))
	}
}

// found adds the pages a text cites to the last search of msg, and
// returns the citations.
func found(msg *agent.Message, cites []agent.Cite) []agent.Cite {
	lastSearch(msg, func(part *agent.Part) {
		for _, c := range cites {
			part.AddPage(c.Page)
		}
	})
	return cites
}

// lastSearch does do to the last search of msg, if any.
func lastSearch(msg *agent.Message, do func(*agent.Part)) {
	for i := len(msg.Parts) - 1; i >= 0; i-- {
		if msg.Parts[i].Type == agent.PartSearch {
			do(&msg.Parts[i])
			return
		}
	}
}

// suggestions is the Search Suggestions of a search's result, the HTML
// Google wants shown with the answer as it is (Gemini's terms, 03/12).
func suggestions(result any) string {
	list, _ := result.([]any)
	var b strings.Builder
	for _, r := range list {
		if m, ok := r.(map[string]any); ok {
			s, _ := m["search_suggestions"].(string)
			b.WriteString(s)
		}
	}
	return b.String()
}

// grounding is how Vertex says it searched: the queries, the pages (links
// through Google's redirect, named by their site), and which the text
// cites.
type grounding struct {
	Queries []string `json:"webSearchQueries"`
	Chunks  []struct {
		Web *struct {
			URI    string `json:"uri"`
			Title  string `json:"title"`
			Domain string `json:"domain"`
		} `json:"web"`
	} `json:"groundingChunks"`
	Supports []struct {
		Segment struct {
			End int `json:"endIndex"` // bytes
		} `json:"segment"`
		Chunks []int `json:"groundingChunkIndices"`
	} `json:"groundingSupports"`
	Entry *struct {
		HTML string `json:"renderedContent"`
	} `json:"searchEntryPoint"`
}

// merge is g with what next says: a field next has replaces g's, one it
// does not keeps g's (a stream may split the metadata, audit 03/12).
func (g *grounding) merge(next *grounding) *grounding {
	if g == nil {
		return next
	}
	out := *g
	if len(next.Queries) > 0 {
		out.Queries = next.Queries
	}
	if len(next.Chunks) > 0 {
		out.Chunks = next.Chunks
	}
	if len(next.Supports) > 0 {
		out.Supports = next.Supports
	}
	if next.Entry != nil {
		out.Entry = next.Entry
	}
	return &out
}

func (g *grounding) page(i int) (agent.Page, bool) {
	if i < 0 || i >= len(g.Chunks) || g.Chunks[i].Web == nil || g.Chunks[i].Web.URI == "" {
		return agent.Page{}, false
	}
	w := g.Chunks[i].Web
	site := w.Domain
	if site == "" { // Vertex's title is the site's name (docs read 03/12)
		site = w.Title
	}
	pg := googlePage(w.URI, site)
	pg.Title = w.Title
	return pg, true
}

// search is the search as parts: one a query, every page found and
// Google's suggestions with the last.
func (g *grounding) search() []agent.Part {
	var pages []agent.Page
	for i := range g.Chunks {
		if pg, ok := g.page(i); ok {
			pages = append(pages, pg)
		}
	}
	parts := agent.SearchParts(g.Queries, pages)
	if g.Entry != nil {
		parts[len(parts)-1].SetWidget(g.Entry.HTML)
	}
	return parts
}

// cited are the pages the text cites, each after the part it supports.
func (g *grounding) cited() []agent.Cite {
	var out []agent.Cite
	for _, s := range g.Supports {
		for _, i := range s.Chunks {
			if pg, ok := g.page(i); ok {
				out = append(out, agent.Cite{End: s.Segment.End, Page: pg})
			}
		}
	}
	return out
}
