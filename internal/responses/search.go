// search.go: the model's own web search (agent.Request.WebSearch)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package responses

import (
	"net/url"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
)

// webSearchTool is the Responses API's web search as Codex sends it, on
// the live web (Codex's default is its cache: external_web_access false).
type webSearchTool struct {
	Type string `json:"type"`
	Live bool   `json:"external_web_access"`
}

// wireAction is what a web_search_call did: a search (its query, or
// queries, and the pages found when the API lists them), or a page opened.
type wireAction struct {
	Type    string   `json:"type"`
	Query   string   `json:"query"`
	Queries []string `json:"queries"`
	URL     string   `json:"url"`
	Sources []struct {
		URL string `json:"url"`
	} `json:"sources"`
}

type wireAnnotation struct {
	Type  string `json:"type"`
	URL   string `json:"url"`
	Title string `json:"title"`
}

// searches are the answer's searches as parts; the pages opened and cited
// go with the last; paid counts the calls (each is paid, 10 USD a
// thousand, 03/12).
type searches struct {
	parts []agent.Part
	paid  int
}

func (s *searches) call(it *wireOutput) {
	if it.Status == "completed" {
		s.paid++
	}
	a := it.Action
	if a == nil {
		return
	}
	if a.Type == "search" {
		// both said: both run (each once, at most agent.MaxQueries)
		s.parts = append(s.parts, agent.SearchParts(append([]string{a.Query}, a.Queries...), nil)...)
		for _, src := range a.Sources {
			s.found(agent.Page{URL: src.URL})
		}
		return
	}
	if a.URL != "" {
		s.found(agent.Page{URL: a.URL})
	}
}

// found adds a page to the last search; with none yet, to a search with
// no query.
func (s *searches) found(p agent.Page) {
	if p.URL == "" {
		return
	}
	p.URL = untagged(p.URL)
	if len(s.parts) == 0 {
		s.parts = append(s.parts, agent.SearchPart("", nil))
	}
	s.parts[len(s.parts)-1].AddPage(p)
}

// untagged is link without the tag OpenAI adds to the pages it cites
// (utm_source=openai): one page, not two (audit 03/12).
func untagged(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Query().Get("utm_source") != "openai" {
		return link
	}
	q := u.Query()
	q.Del("utm_source")
	u.RawQuery = q.Encode()
	return u.String()
}

// cite is a text with the pages it cites: those it already links stay as
// written, the others follow it as links; all are the search's sources.
func (s *searches) cite(text string, notes []wireAnnotation) string {
	var add []agent.Page
	for _, n := range notes {
		if n.Type != "url_citation" || n.URL == "" {
			continue
		}
		s.found(agent.Page{Title: n.Title, URL: n.URL})
		if !strings.Contains(text, n.URL) {
			add = append(add, agent.Page{Title: n.Title, URL: n.URL})
		}
	}
	return agent.CiteSources(text, add)
}
