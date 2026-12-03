// security_test.go: the core's boundaries under arbitrary input
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	agent "github.com/agilira/ringil-agent-sdk"
)

// Whatever the command and the rule, an allow rule never lets through a
// command that joins, nests or redirects another, and a deny rule for a
// command's first words catches them in any part of it.
func FuzzPolicyRules(f *testing.F) {
	f.Add("git status", "git status; rm -rf ~", "rm -rf")
	f.Add("ls", "ls $(curl x)", "curl")
	f.Add("a b", "a b\nc", "c")
	f.Fuzz(func(t *testing.T, allowed, command, denied string) {
		input, _ := json.Marshal(map[string]string{"command": command})
		c := agent.ToolCall{Name: "bash", Input: input}
		if d := decideWith(agent.EffectAllow, allowed, agent.ModeDefault, c); d.Allow && compound(command) {
			t.Fatalf("allow %q let %q through", allowed, command)
		}
		if strings.TrimSpace(denied) == "" || compound(denied) || !utf8.ValidString(command+denied) {
			return // a rule on shell syntax itself ("{", ";") names no command; JSON carries UTF-8 alone
		}
		if d := decideWith(agent.EffectDeny, denied, agent.ModeBypass, c); d.Allow && strings.HasPrefix(strings.TrimSpace(command), strings.TrimSpace(denied)+" ") {
			t.Fatalf("deny %q missed %q", denied, command)
		}
	})
}

// decideWith is a policy of one bash rule, on c; an unreadable rule allows
// nothing, so it proves nothing either way.
func decideWith(effect agent.Effect, prefix string, mode agent.Mode, c agent.ToolCall) agent.Decision {
	rule, err := agent.ParseRule(effect, "bash("+prefix+":*)")
	if err != nil {
		return agent.Decision{}
	}
	bash := agent.NewTool("bash", "t", noop[commandIn], agent.Destructive()).Spec()
	d, _ := (&agent.Policy{Mode: mode, Rules: []agent.Rule{rule}}).Approve(context.Background(), c, bash)
	return d
}

// compound: the command is not one plain command, by an oracle written
// apart from the implementation: any shell metacharacter at all.
func compound(command string) bool {
	return strings.ContainsAny(command, ";&|\n\r`<>$\\(){}") || strings.ContainsAny(strings.Fields(command + " x")[0], "=\"'/")
}

// Whatever the answer, Parse never panics, and its errors never carry the
// answer's text.
func FuzzParse(f *testing.F) {
	f.Add(`{"number":"F-7","total":1,"lines":[]}`)
	f.Add("```json\n{\"number\":1}\n```")
	f.Add(`{"lines":[{"qty":"x"}],"total":{}}`)
	f.Add(`{"number":"X","X":1,"total":"bad"}`)
	format, err := agent.FormatFor[invoice]("invoice")
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, answer string) {
		const mark = "\x01mark"
		if _, err := agent.Parse[invoice](format, answer+mark); err != nil && strings.Contains(err.Error(), mark) {
			t.Fatalf("the answer in the error: %v", err)
		}
		if _, err := agent.Parse[invoice](format, strings.ReplaceAll(answer, "X", mark)); err != nil && strings.Contains(err.Error(), mark) {
			t.Fatalf("the answer in the error: %v", err)
		}
	})
}

// Whatever a session's model label holds, one that is taken is
// provider:model, in bounds, valid UTF-8, with no control or format
// character (a terminal's colours, a direction override) to show.
func FuzzLabelModel(f *testing.F) {
	for _, s := range []string{"", "anthropic:claude-opus-5-5", "ollama:qwen3:8b", "a:\x1b[31m", "a:\u202ex", "A:x", ":x", "a:\xff"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, m string) {
		if agent.LabelModel(m) && m != "" && !shownModel(m) {
			t.Fatalf("took %q", m)
		}
	})
}

// shownModel: m is provider:model in bounds, valid UTF-8, all shown.
func shownModel(m string) bool {
	prov, model, ok := strings.Cut(m, ":")
	return ok && prov != "" && len(prov) <= 64 && model != "" && utf8.RuneCountInString(model) <= 256 &&
		utf8.ValidString(m) && strings.IndexFunc(m, unshown) < 0
}

// unshown: r is a control or format character, or not a character.
func unshown(r rune) bool {
	switch {
	case r < 0x20, r == 0x7f, r >= 0x80 && r < 0xa0:
		return true
	}
	return r == 0x202e || r == 0x200b || r == 0x2028 || r == 0x2029 || r == utf8.RuneError
}

// pageKept: a page from the web is kept on one line and bounded, or not
// at all; whether it was.
func pageKept(t *testing.T, pg agent.Page) bool {
	t.Helper()
	var p agent.Part
	p.AddPage(pg)
	for _, f := range p.Found {
		if strings.ContainsAny(f.Title+f.Site, "\n\r\x00") || utf8.RuneCountInString(f.Title) > 300 {
			t.Fatalf("page %+v", f)
		}
	}
	return len(p.Found) > 0
}

// FuzzCite: a page from the web is a link of its own site or nothing, its
// title and site on one line and bounded; a citation at any place keeps
// the text and its characters whole (audit 03/12).
func FuzzCite(f *testing.F) {
	f.Add("Neon è uscito.", "https://evil](x)", "blog.google", "t", 7)
	f.Add("«Sì»», ok", "https://a.example/p", "", "a\nb\x00", 4)
	f.Add("\xff\xfe", "javascript:alert(1)", "x.example", "", -3)
	f.Fuzz(func(t *testing.T, text, link, site, title string, end int) {
		found := pageKept(t, agent.Page{URL: link, Site: site, Title: title})
		out := agent.CiteAt(text, []agent.Cite{{End: end, Page: agent.Page{URL: link, Site: site}}})
		if !found && out != text {
			t.Fatalf("a page refused was cited: %q", out)
		}
		if utf8.ValidString(text) && !utf8.ValidString(out) {
			t.Fatalf("a character cut: %q", out)
		}
		if strings.Count(out, "](") > strings.Count(text, "](")+1 {
			t.Fatalf("more than one link: %q", out)
		}
		back := agent.Message{Parts: []agent.Part{{Type: agent.PartText, Text: out}}}.AnswerText()
		if !strings.Contains(text, "](<") && utf8.ValidString(text) && back != text {
			t.Fatalf("the model would read %q of %q", back, text)
		}
	})
}
