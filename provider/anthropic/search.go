// search.go: Claude's own web search (agent.Request.WebSearch)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package anthropic

import (
	"encoding/json"

	"github.com/anthropics/anthropic-sdk-go/v2"

	agent "github.com/agilira/ringil-agent-sdk"
)

// maxSearches bounds the searches of one answer: each costs (10 USD a
// thousand, 03/12), and five answer most questions.
const maxSearches = 5

// webSearchTool is Claude's web search, the version every model with it
// takes (the later ones run it through code execution, which not every
// model has).
func webSearchTool() anthropic.BetaToolUnionParam {
	return anthropic.BetaToolUnionParam{OfWebSearchTool20250305: &anthropic.BetaWebSearchTool20250305Param{MaxUses: anthropic.Int(maxSearches)}}
}

// requestTools are req's tools, and Claude's web search when it asks, in
// place of the host's.
func requestTools(req *agent.Request) ([]anthropic.BetaToolUnionParam, error) {
	tools, err := encodeTools(agent.SearchTools(req))
	if err == nil && agent.OwnSearch(req) {
		tools = append(tools, webSearchTool())
	}
	return tools, err
}

// searches are the web searches of an answer, in order, as parts: a
// search's query from its server_tool_use, its pages from its result.
type searches struct {
	parts []agent.Part
	ids   []string
	ran   map[string]bool // the searches with a result
}

func (s *searches) use(b anthropic.BetaServerToolUseBlock) {
	if b.Name != "web_search" {
		return
	}
	var in struct {
		Query string `json:"query"`
	}
	_ = json.Unmarshal([]byte(b.JSON.Input.Raw()), &in)
	s.parts = append(s.parts, agent.SearchPart(in.Query, nil))
	s.ids = append(s.ids, b.ID)
}

// result adds the pages found to their search; a failed search (too many
// requests, a query refused) keeps none.
func (s *searches) result(b anthropic.BetaWebSearchToolResultBlock) {
	if s.ran == nil {
		s.ran = map[string]bool{}
	}
	s.ran[b.ToolUseID] = true
	for i, id := range s.ids {
		if id != b.ToolUseID || b.Content.ErrorCode != "" {
			continue
		}
		for _, r := range b.Content.AsBetaWebSearchResultBlockArray() {
			s.parts[i].AddPage(agent.Page{Title: r.Title, URL: r.URL})
		}
	}
}

// settle leaves out the searches that did not run: one called with the
// host's tools, in the same group, has no result (docs read 03/12).
func (s *searches) settle() {
	var parts []agent.Part
	for i, id := range s.ids {
		if s.ran[id] {
			parts = append(parts, s.parts[i])
		}
	}
	s.parts = parts
}

// orphan: block is a search that did not run. It does not go back with
// its turn: the user's turn after it could then hold only tool results,
// and a message added to it would be refused (audit 03/12).
func (s *searches) orphan(block anthropic.BetaContentBlockUnion) bool {
	b, ok := block.AsAny().(anthropic.BetaServerToolUseBlock)
	return ok && !s.ran[b.ID]
}

// cited are the pages a text block cites from the web.
func cited(cs []anthropic.BetaTextCitationUnion) []agent.Page {
	var out []agent.Page
	for _, c := range cs {
		if c.Type == "web_search_result_location" {
			out = append(out, agent.Page{Title: c.Title, URL: c.URL})
		}
	}
	return out
}

// ownSearch: turn holds blocks of Claude's own search, which the API takes
// back only with the search among the tools.
func ownSearch(turn []anthropic.BetaContentBlockParamUnion) bool {
	for _, b := range turn {
		if b.OfServerToolUse != nil || b.OfWebSearchToolResult != nil {
			return true
		}
	}
	return false
}
