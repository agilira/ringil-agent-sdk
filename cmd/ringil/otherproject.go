// otherproject.go: the files of a project the chat is not in
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/project"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// otherWrites holds the write tools back from another project's files until
// it was named in the chat, by the user or in a question put to them: "a
// newsletter for my shop" had one of a project done again, unasked (24/12).
func (c *cli) otherWrites(tools []agent.Tool) []agent.Tool {
	if !c.inApp() {
		return tools
	}
	out := make([]agent.Tool, len(tools))
	for i, t := range tools {
		out[i] = otherGuarded{Tool: t, c: c}
	}
	return out
}

type otherGuarded struct {
	agent.Tool
	c *cli
}

func (g otherGuarded) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	var in struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(input, &in)
	if err := g.c.mayWriteIn(ctx, in.Path); err != nil {
		return agent.ToolOutput{}, err
	}
	return g.Tool.Call(ctx, input)
}

// mayWriteIn is why nothing may be written at path yet: it is another
// project's, and the chat has not come to it.
func (c *cli) mayWriteIn(ctx context.Context, path string) error {
	if !c.inApp() {
		return nil
	}
	p, ok := c.otherProject(c.absPath(path))
	if !ok || c.cameTo(ctx, p) {
		return nil
	}
	return agent.ToolError(project.ErrInput, "Not written: this is a file of the project "+strconv.Quote(p.Name)+", which was not named in this chat. Stop here and ask the user in one line, with the project's name and what is there: go on from that, or make a new one?")
}

// cameTo: the user has come to p in this chat, by its name or by a work of
// it.
func (c *cli) cameTo(ctx context.Context, p project.Project) bool {
	return named(serve.ChatOf(ctx), p.Name) || c.pointedAt(ctx, serve.ChatOf(ctx), p)
}

// otherProject is the project path is in, the innermost, when it is not the
// chat's; a workspace, the user's own folder, is none.
func (c *cli) otherProject(path string) (project.Project, bool) {
	if path == "" {
		return project.Project{}, false
	}
	real, in, deep := pathsec.Real(path), project.Project{}, 0
	for _, p := range c.allProjects() {
		if at := pathsec.Real(p.Folder); dirs.Within(real, at) && len(at) > deep {
			in, deep = p, len(at)
		}
	}
	return in, deep > 0 && in.ID != c.project && !in.Workspace
}

// pointedAt: the user has a work of p before them: open beside the chat,
// made or shown in it, or named with @.
func (c *cli) pointedAt(ctx context.Context, chat []serve.HistoryMessage, p project.Project) bool {
	store, err := c.artifacts()
	if err != nil {
		return false
	}
	all, err := store.List(ctx, "")
	if err != nil {
		return false
	}
	shown := append(slices.Clone(c.open.Tabs), c.open.Artifact)
	called := worksCalled(chat)
	at := pathsec.Real(p.Folder)
	return slices.ContainsFunc(all, func(a artifact.Artifact) bool {
		before := slices.Contains(shown, a.ID) || a.Scope == c.runConversation || calledBy(called, a)
		return before && dirs.Within(pathsec.Real(a.Path), at)
	})
}

// calledBy: a is named with @, by where it is or was (its title may be
// another's too).
func calledBy(called []string, a artifact.Artifact) bool {
	return slices.Contains(called, a.Path) || slices.ContainsFunc(a.Before, func(p string) bool { return slices.Contains(called, p) })
}

// worksCalled are the paths of the works the chat named with @.
func worksCalled(chat []serve.HistoryMessage) []string {
	var out []string
	for _, m := range chat {
		for _, x := range m.Mentions {
			if x.Kind == "artifact" && x.Name != "" {
				out = append(out, x.Name)
			}
		}
	}
	return out
}

// otherProjects are the projects with a folder but the chat's: never the
// workspaces, the user's own folders.
func (c *cli) otherProjects() []project.Project {
	return slices.DeleteFunc(c.allProjects(), func(p project.Project) bool { return p.ID == c.project || p.Workspace })
}

// allProjects are the projects and workspaces with a folder.
func (c *cli) allProjects() []project.Project {
	s, err := c.projectStore()
	if err != nil {
		return nil
	}
	defer closeQuietly(s)
	all, err := s.List()
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(all, func(p project.Project) bool { return p.Folder == "" })
}

// maxOther bounds the folders kept from the commands: the sandbox takes so
// many paths.
const maxOther = 500

// otherFolders are the folders of the other projects the chat has not come
// to, which a command run on ctx may read and not write; never one the
// chat's own is in.
func (c *cli) otherFolders(ctx context.Context) []string {
	if !c.inApp() {
		return nil
	}
	all := c.allProjects()
	own := ""
	if i := slices.IndexFunc(all, func(p project.Project) bool { return p.ID == c.project }); i >= 0 {
		own = pathsec.Real(all[i].Folder)
	}
	var out []string
	for _, p := range c.otherProjects() {
		if (own == "" || !dirs.Within(own, pathsec.Real(p.Folder))) && !c.cameTo(ctx, p) {
			out = append(out, p.Folder)
		}
	}
	return out[:min(len(out), maxOther)]
}

// named: the name was written in one message of the chat as it was when the
// run began, so that the user has seen it.
func named(chat []serve.HistoryMessage, name string) bool {
	return len(splitWords(name)) == 0 || slices.ContainsFunc(chat, func(m serve.HistoryMessage) bool {
		return m.Role != agent.RoleTool && !m.Notice && nameIn(m.Text, name)
	})
}

// nameIn: text says name: every word of it but the numbers and the short
// ones, or, when they are fewer than two, the whole of it, a single word
// said as a name.
func nameIn(text, name string) bool {
	said := unaccented(text)
	words := " " + strings.Join(splitWords(said), " ") + " "
	telling := slices.DeleteFunc(nameWords(name), func(w string) bool {
		return isNumber(w) || utf8.RuneCountInString(w) < 3 && !strings.ContainsFunc(w, noSpaces)
	})
	if len(telling) > 1 {
		return !slices.ContainsFunc(telling, func(w string) bool { return !saidIn(words, said, w) })
	}
	all := splitWords(unaccented(name))
	whole := strings.Join(all, " ")
	return saidIn(words, said, whole) && (len(all) > 1 || strings.ContainsFunc(whole, noSpaces) || asName(text, strings.TrimSpace(name)))
}

// aProject are the words a project's name goes with, before or after it,
// with what may stand between.
const (
	aProject = `(?:progetto|project|cartella|folder)`
	between  = `(?:\s+(?:di|del|della|dello|dell|il|lo|la|of|the|called|named|chiamato|chiamata))*[\s'’"“«]+`
)

// asName: text says word as a name, and not as the common word it may be
// ("Bar", "Newsletter"): beside "project", between quotes, or with the
// capital it has where no sentence begins, or where it opens one alone
// ("Forno: ...").
func asName(text, word string) bool {
	low, w := unaccented(text), regexp.QuoteMeta(unaccented(word))
	const start, end = `(?:^|[^\p{L}\p{N}])`, `(?:$|[^\p{L}\p{N}])`
	for _, form := range []string{start + aProject + between + w + end, start + w + `\s+` + aProject + end, `["“«'‘]\s*` + w + `\s*["”»'’]`} {
		if re, err := regexp.Compile(form); err == nil && re.MatchString(low) {
			return true
		}
	}
	return word != strings.ToLower(word) && capital(text, word)
}

// capital: text has word with its capital, not only as the first of a
// sentence that goes on.
func capital(text, word string) bool {
	if re, err := regexp.Compile(`(?:^|[.!?\n]\s*)` + regexp.QuoteMeta(word) + `\s*[:,]`); err == nil && re.MatchString(text) {
		return true
	}
	return slices.ContainsFunc(strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(".!?:\n", r) }), func(sentence string) bool {
		said := splitWords(sentence)
		return len(said) > 1 && slices.Contains(said[1:], word)
	})
}

// saidIn: the word w is one of text, or, in a writing with no spaces, in
// said.
func saidIn(text, said, w string) bool {
	return strings.Contains(text, " "+w+" ") || strings.ContainsFunc(w, noSpaces) && strings.Contains(said, w)
}

// noSpaces: r is of a writing that puts no spaces between words.
func noSpaces(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
}

func isNumber(w string) bool {
	return !strings.ContainsFunc(w, func(r rune) bool { return !unicode.IsDigit(r) })
}

// unaccented is s in lower case with no accents.
func unaccented(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, norm.NFD.String(strings.ToLower(s)))
}

func splitWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// nameWords are the words of s that tell a name: of three letters or more
// (of one, in a writing with no spaces), or all when none is.
func nameWords(s string) []string {
	all := splitWords(unaccented(s))
	var out []string
	for _, w := range all {
		if utf8.RuneCountInString(w) >= 3 || strings.ContainsFunc(w, noSpaces) {
			out = append(out, w)
		}
	}
	if len(out) == 0 {
		return all
	}
	return out
}
