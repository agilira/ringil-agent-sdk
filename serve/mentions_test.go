package serve

import (
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

// A skill or a command called with / is a mention of its own kind,
// written with a /, and the model is told what to do with it.
func TestMentionsCommands(t *testing.T) {
	text := "/brand-voice /create-skill for @logo.png"
	ok := []Mention{
		{Text: "/brand-voice", Kind: "skill", Name: "brand-voice"},
		{Text: "/create-skill", Kind: "command", Name: "create-skill"},
		{Text: "@logo.png", Kind: "gallery", Name: "logo.png"},
	}
	if err := checkMentions(text, ok); err != nil {
		t.Fatal(err)
	}
	checkBadCalls(t, text)
	checkCallsSaid(t, text, ok)
}

// checkBadCalls: calls of the wrong sign, name or command are refused.
func checkBadCalls(t *testing.T, text string) {
	t.Helper()
	for _, bad := range []Mention{
		{Text: "@brand-voice", Kind: "skill", Name: "brand-voice"}, // a skill is called with /
		{Text: "/logo.png", Kind: "gallery", Name: "logo.png"},     // a thing is named with @
		{Text: "/brand-voice", Kind: "skill", Name: "Brand Voice"}, // not a skill's name
		{Text: "/create-skill", Kind: "command", Name: "rm-rf"},    // no such command
		{Text: "/create-skill", Kind: "command", Name: ""},         // no command
		{Text: "/brand-voice", Kind: "skill", Name: ""},            // no skill
	} {
		if checkMentions(text+" @brand-voice /logo.png", []Mention{bad}) == nil {
			t.Errorf("%+v passed", bad)
		}
	}
}

// checkCallsSaid: the model is told what the calls ask, the history gives
// them back.
func checkCallsSaid(t *testing.T, text string, ok []Mention) {
	t.Helper()
	in := withMentions(agent.Message{Role: agent.RoleUser, Parts: []agent.Part{{Type: agent.PartText, Text: text}}}, ok)
	var said []string
	for _, p := range in.Parts[1:] {
		said = append(said, p.Text)
	}
	all := strings.Join(said, "\n")
	for _, want := range []string{`load_skill`, `"brand-voice"`, `create_skill`} {
		if !strings.Contains(all, want) {
			t.Errorf("the model is not told %s: %s", want, all)
		}
	}
	// the history gives them back as they were
	if got := mentionsOf(in.Parts); len(got) != 3 || got[0] != ok[0] || got[1] != ok[1] {
		t.Fatalf("history: %+v", got)
	}
	// no command, no word about them
	plain := withMentions(agent.Message{Role: agent.RoleUser}, ok[2:])
	if len(plain.Parts) != 1 || strings.Contains(plain.Parts[0].Text, "load_skill") {
		t.Fatalf("%+v", plain.Parts)
	}
}
