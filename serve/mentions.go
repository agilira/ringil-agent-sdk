// mentions.go: what a message names with @ (the chat's mentions)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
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

// mentionKinds are what a message can name with @: a file sent in the
// chat, an artifact, a gallery's item, a file of the project's folder.
var mentionKinds = []string{"upload", "artifact", "gallery", "file"}

// What a message calls with / (15/12, the chat's / menu): a skill, by its
// name, or one of commands, each a task the model is told to do.
const (
	kindSkill   = "skill"
	kindCommand = "command"
)

// commands are the commands a message can call, with what the model is
// told for each.
var commands = map[string]string{
	"create-skill": createSkillSaid,
}

// createSkillSaid is how a skill is made with the person (24/12): understood,
// written, tried on a true case, touched up, then saved.
const createSkillSaid = `/create-skill: the user asks you to write a new skill: how they want a kind of work done, so that next time it comes out right at once. Work through these steps with them, in plain words (never "prompt", "trigger", "front matter" or the like):
1. Understand. Take what this conversation already shows: a work just done here and the corrections they made say more than any question. Ask only what is missing, at most three short questions in one message: what it should produce and for whom, what makes it good or wrong, an example they like.
2. Write it, short: what to do in order, what they always want and never want with the reason, one brief example of a good result. Say how to judge a new case, not only the case they gave; no names, dates or facts of one job. Its description says what it does and when to use it, with the words the user would use to ask for that work.
3. Try it before saving: do one small, true case of theirs following it, show the result, and say in one line what the skill changed. Ask what they would change.
4. Touch up what they say, in the skill and not only in the result; try again only if the change is large.
5. Save it with create_skill when they are happy with it, and tell them how to call it next time.
If the user has already said all of it, or asks to save it at once, go straight to writing and saving.`

// skillName is the Agent Skills rule for a skill's name.
var skillName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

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

// calledSource is the part that says what the message's skills and
// commands ask of the model.
const calledSource = "called"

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
	case !strings.HasPrefix(m.Text, signOf(m.Kind)) || len(m.Text) > maxMentionText || !plainLine(m.Text):
		return "its text is " + signOf(m.Kind) + " and a line of at most 256 bytes"
	case !strings.Contains(text, m.Text):
		return "its text is not in the message"
	case signOf(m.Kind) == "/":
		return badCall(m)
	}
	return badThing(m)
}

// badThing says what is wrong with a thing's mention, "" for nothing.
func badThing(m Mention) string {
	switch {
	case !slices.Contains(mentionKinds, m.Kind):
		return "its kind is " + strings.Join(mentionKinds, ", ") + ", skill or command"
	case len(m.Name) > maxMentionName || !plainLine(m.Name):
		return "its name is a line of at most 1024 bytes"
	}
	return ""
}

// signOf is what a mention of kind is written with: / for a skill or a
// command, @ for a thing.
func signOf(kind string) string {
	if kind == kindSkill || kindCommand == kind {
		return "/"
	}
	return "@"
}

// badCall says what is wrong with a skill's or a command's call, "" for
// nothing.
func badCall(m Mention) string {
	if m.Kind == kindSkill && (len(m.Name) > 64 || !skillName.MatchString(m.Name)) {
		return "a skill's name is lowercase words joined by -, at most 64 bytes"
	}
	if _, ok := commands[m.Name]; m.Kind == kindCommand && !ok {
		return "no such command"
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
	if asked := calls(mentions); asked != "" {
		input.Parts = append(input.Parts, agent.Part{Type: agent.PartContext, Source: calledSource, Text: asked})
	}
	return input
}

// calls is what mentions' skills and commands ask of the model, "" for
// none.
func calls(mentions []Mention) string {
	var lines []string
	for _, m := range mentions {
		switch m.Kind {
		case kindSkill:
			lines = append(lines, m.Text+": the user asks you to use the skill "+strconv.Quote(m.Name)+": load it with load_skill and follow it.")
		case kindCommand:
			lines = append(lines, commands[m.Name])
		}
	}
	return strings.Join(slices.Compact(lines), "\n")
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
