// mentions.go: what a message names with @ (the chat's mentions)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	agent "github.com/agilira/ringil-agent-sdk"
)

// Mention is what a message names with @ (15/12): its words in the
// text, what kind of thing it is, and the name it goes by (the file
// attached for it, or its path in the project's folder). Kept with the
// message, so the app shows it as it was written, and said to the model,
// so it knows what each @ is.
type Mention struct {
	Text string `json:"text"`
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
}

// mentionKinds are what a message can name: a file sent in the chat, an
// artifact, a gallery's item, a file of the project's folder.
var mentionKinds = []string{"upload", "artifact", "gallery", "file"}

// Bounds of a message's mentions.
const (
	maxMentions    = 20
	maxMentionText = 256
	maxMentionName = 1024
)

// mentionedSource is the part that says a message's mentions.
const mentionedSource = "mentioned"

// mentionsSaid opens what a mentioned part says; the mentions follow, in
// JSON.
const mentionsSaid = "The user's message names these with @ (each @ in it, what kind of thing it is, the attached file or the project's file it is), as JSON: "

// checkMentions says what is wrong with mentions of a message of text,
// nil for nothing: each is in the text, starts with @, is of a kind
// there is and short, without controls.
func checkMentions(text string, mentions []Mention) error {
	if len(mentions) > maxMentions {
		return fail(ErrInput, "at most 20 mentions")
	}
	for _, m := range mentions {
		if bad := badMention(text, m); bad != "" {
			return fail(ErrInput, "bad mention: "+bad)
		}
	}
	return nil
}

// badMention says what is wrong with m, "" for nothing.
func badMention(text string, m Mention) string {
	switch {
	case !strings.HasPrefix(m.Text, "@") || len(m.Text) > maxMentionText || !plainLine(m.Text):
		return "its text is @ and a line of at most 256 bytes"
	case !strings.Contains(text, m.Text):
		return "its text is not in the message"
	case !slices.Contains(mentionKinds, m.Kind):
		return "its kind is " + strings.Join(mentionKinds, ", ")
	case len(m.Name) > maxMentionName || !plainLine(m.Name):
		return "its name is a line of at most 1024 bytes"
	}
	return ""
}

// plainLine: s is UTF-8 without controls.
func plainLine(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl)
}

// withMentions is input with its mentions said in it, a part of its own;
// input as it is for none.
func withMentions(input agent.Message, mentions []Mention) agent.Message {
	if len(mentions) == 0 {
		return input
	}
	b, err := json.Marshal(mentions)
	if err != nil {
		return input
	}
	input.Parts = append(slices.Clone(input.Parts), agent.Part{Type: agent.PartContext, Source: mentionedSource, Text: mentionsSaid + string(b)})
	return input
}

// mentionsOf are a message's mentions, nil for none (or a part that does
// not say them: written by another host, by hand).
func mentionsOf(parts []agent.Part) []Mention {
	for _, p := range parts {
		if p.Type != agent.PartContext || p.Source != mentionedSource {
			continue
		}
		said, ok := strings.CutPrefix(p.Text, mentionsSaid)
		var out []Mention
		if !ok || json.Unmarshal([]byte(said), &out) != nil {
			return nil
		}
		return out
	}
	return nil
}
