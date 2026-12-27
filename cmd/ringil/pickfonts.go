// pickfonts.go: a page's typefaces, chosen among real ones and checked
//
// Which typefaces a page takes was left to what the model remembers, and a
// name it had wrong showed another typeface with nobody told (27/12,
// Antonio: never left to hope). It is offered pairs that exist, and what
// it writes is looked at as it is written.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/fonts"
	"github.com/agilira/ringil-agent-sdk/serve"
)

const pickFontsTool = "pick_fonts"

// maxPicks is how many times a run may look for typefaces: one looked six
// times before it wrote a line (27/12).
const maxPicks = 3

type pickIn struct {
	Moods  []string `json:"moods" desc:"What the page is to look like, the main one first, 1 to 3 of: artistic, bold, calm, classic, elegant, friendly, futuristic, handmade, modern, playful, professional, rugged, vintage"`
	Script string   `json:"script,omitempty" desc:"The alphabet of its text when it is not the Latin one: vietnamese, cyrillic, greek, japanese, devanagari, hebrew, arabic, korean, thai, khmer, telugu, tamil, chinese-traditional, gujarati, bengali, kannada, chinese-simplified, gurmukhi, malayalam, armenian, sinhala"`
	Skip   int      `json:"skip,omitempty" desc:"To see others: how many pairs you have seen already" min:"0" max:"60"`
}

const pickFontsDesc = "Choose the typefaces of a page you are about to make: pairs of Google Fonts, one for its titles and one for its text, that go together, with the <link> and the CSS to paste. They all exist and show here. " +
	"Call it before you write a page whose look matters, unless the user named the typefaces or the project has its own; take the pair that suits what the page is about, not always the first. One call is enough, a second when none of them suits."

// fontTools is pick_fonts, where pages have Google Fonts.
func (c *cli) fontTools() []agent.Tool {
	if c.fonts == nil || c.ws == nil {
		return nil
	}
	var asked atomic.Int32 // in this run
	return []agent.Tool{agent.NewTool(pickFontsTool, pickFontsDesc, func(_ context.Context, in pickIn) (string, error) {
		if asked.Add(1) > maxPicks {
			return "You have seen enough pairs: take one of them now, and go on with the page.", nil
		}
		return pickedFonts(in)
	}, agent.ReadOnly())}
}

func pickedFonts(in pickIn) (string, error) {
	if len(in.Moods) == 0 || len(in.Moods) > 3 {
		return "", agent.ToolError(agent.ErrToolInput, "Give 1 to 3 moods, of: "+strings.Join(fonts.Moods(), ", ")+".")
	}
	for i, m := range in.Moods {
		in.Moods[i] = strings.ToLower(strings.TrimSpace(m))
		if !slices.Contains(fonts.Moods(), in.Moods[i]) {
			return "", agent.ToolError(agent.ErrToolInput, fmt.Sprintf("%q is not a mood: use %s.", m, strings.Join(fonts.Moods(), ", ")))
		}
	}
	in.Script, in.Skip = strings.ToLower(strings.TrimSpace(in.Script)), max(in.Skip, 0)
	if in.Script != "" && !slices.Contains(fonts.Scripts(), in.Script) {
		return "", agent.ToolError(agent.ErrToolInput, fmt.Sprintf("%q is not an alphabet here: use %s.", in.Script, strings.Join(fonts.Scripts(), ", ")))
	}
	pairs := fonts.Pairs(fonts.Need{Moods: in.Moods, Script: in.Script, Skip: in.Skip})
	if len(pairs) == 0 {
		return "No other pair suits this: ask for another mood.", nil
	}
	var b strings.Builder
	for i, p := range pairs {
		weights := strings.Trim(strings.ReplaceAll(fmt.Sprint(p.TitleWeights), " ", ", "), "[]")
		_, _ = fmt.Fprintf(&b, "%d. Titles %s (%s, weight %s), text %s (%s, 400, 700, and what italic it has)\n%s\nh1,h2,h3{font-family:%s;font-weight:%d} body{font-family:%s}\n",
			in.Skip+i+1, p.Title.Name, p.Title.Kind, weights, p.Text.Name, p.Text.Kind, p.Link, p.TitleStack, p.TitleWeight, p.TextStack)
	}
	return b.String(), nil
}

// checksFonts are the write tools, each page they write looked at for its
// typefaces: what is wrong is said with the answer.
func (c *cli) checksFonts(tools []agent.Tool) []agent.Tool {
	if c.fonts == nil || c.ws == nil {
		return tools
	}
	out := make([]agent.Tool, len(tools))
	for i, t := range tools {
		out[i] = fontChecking{t, c}
	}
	return out
}

type fontChecking struct {
	agent.Tool
	c *cli
}

func (t fontChecking) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	out, err := t.Tool.Call(ctx, input)
	var in struct {
		Path string `json:"path"`
	}
	if err != nil || json.Unmarshal(input, &in) != nil {
		return out, err
	}
	if kind, _ := artifact.KindOf(in.Path, ""); kind != artifact.HTML {
		return out, nil
	}
	f, err := t.c.ws.ReadFile(ctx, in.Path, maxViewed)
	if err != nil {
		return out, nil // written: what cannot be read again is not looked at
	}
	out.Content += wrongFonts(t.c.toDraw(ctx, f.Path, artifact.HTML, f.Data))
	return out, nil
}

// wrongFonts says what is to be corrected of a page's typefaces.
func wrongFonts(page serve.ToDraw) string {
	wrong := page.WrongFonts()
	if len(wrong) == 0 {
		return ""
	}
	return "\nIts typefaces, to correct:\n- " + strings.Join(wrong, "\n- ")
}

// toDraw is the file at path as the app shows it: the files of its work
// that the chat may see, and its typefaces, in it.
func (c *cli) toDraw(ctx context.Context, path, kind string, data []byte) serve.ToDraw {
	root := filepath.Dir(path)
	if w, _ := c.allWorks().Of(path); w.Dir != "" {
		root = w.Dir
	}
	return serve.ToDraw{Kind: kind, Path: path, Root: root, Data: data, Fonts: c.fonts, May: func(file string) bool {
		_, err := c.ws.Stat(ctx, file) // what the chat may see alone
		return err == nil
	}}
}
