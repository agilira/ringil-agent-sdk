// elsewhere.go: what the user's other chats made, seen when they ask for it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/gallery"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/project"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/tools/bash"
)

// A chat does not look at what the others made unless the user asks for it
// (Antonio, 25/12: for a logo, one went through the works folder and took
// the colours of another chat's). The folder every chat works in, and the
// gallery's, show a chat its own: its works, its project's, what it was
// sent, what the user has open beside it or named with @. The rest is not
// there for its tools, by name neither, until the user's own words ask for
// something made elsewhere, which the judge of asked.go tells, with no box:
// asked once a run, and only when the agent goes to look. When several of
// the others' works fit what they said, all stay closed and the agent can
// only ask which (25/12: of six pages alike, one took a guess in 90 s).

// elsewhere is what a run knows of the other chats' things.
type elsewhere struct {
	judging sync.Mutex // one judge at a time

	mu       sync.Mutex
	told     bool   // the judge has answered
	asked    bool   // and the user asked for them
	meant    string // the works of theirs the user means, as the agent is told: in made
	which    string // several fit: what the agent is told, to ask which
	many     bool   // commands are not shown all of the chat's own
	toldMany bool   // and the agent knows
	say      string // told the agent once, with what it reads next
	shared   []string
	open     []string
	made     []string // by this run, not among the chat's works yet, or the one the user means
}

// keepsApart: this run sees its own chat's things alone, unless asked.
func (c *cli) keepsApart() bool {
	return c.others != nil && !c.noJudge && c.inApp()
}

// apart: the other chats' things are closed to the run now.
func (c *cli) apart() bool {
	if !c.keepsApart() {
		return false
	}
	c.others.mu.Lock()
	defer c.others.mu.Unlock()
	return !c.others.asked
}

// refreshOthers reads again what is the chat's own, before a tool looks.
func (c *cli) refreshOthers(ctx context.Context) {
	if !c.keepsApart() {
		return
	}
	shared := []string{pathsec.Real(c.sharedFolder())}
	for _, d := range c.galleryFiles() {
		shared = append(shared, pathsec.Real(d))
	}
	open := c.ownPlaces(ctx)
	for i, p := range open {
		open[i] = pathsec.Real(p)
	}
	open = topmost(open)
	c.others.mu.Lock()
	defer c.others.mu.Unlock()
	c.others.shared, c.others.open = shared, open
}

// topmost are paths without those in another of them, sorted.
func topmost(paths []string) []string {
	in := make(map[string]bool, len(paths))
	for _, p := range paths {
		in[p] = p != ""
	}
	covered := func(p string) bool {
		for up := filepath.Dir(p); up != p; p, up = up, filepath.Dir(up) {
			if in[up] {
				return true
			}
		}
		return false
	}
	var out []string
	for p, there := range in {
		if there && !covered(p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// sharedFolder is the folder every chat works in.
func (c *cli) sharedFolder() string {
	at := c.chatsDir
	if at == nil {
		at = c.cwd
	}
	dir, err := at()
	if err != nil {
		return ""
	}
	return dir
}

// ownPlaces are the folders and the files that are this chat's to see.
func (c *cli) ownPlaces(ctx context.Context) []string {
	chat := serve.ChatOf(ctx)
	out := c.ownFolders(ctx)
	own, linked := c.contextFiles()
	out = append(append(out, own...), linked...)
	return slices.Concat(out, sentIn(chat), c.ownWorks(ctx, chat), c.ownMedia(ctx))
}

// sentIn are the files, the folders and the images the user sent in the
// chat.
func sentIn(chat []serve.HistoryMessage) []string {
	var out []string
	for _, m := range chat {
		out = append(out, m.Sent...)
	}
	return out
}

// ownFolders are the chat's project's, those of the projects it has come
// to, and the work it is on.
func (c *cli) ownFolders(ctx context.Context) []string {
	var out []string
	for _, p := range c.allProjects() {
		if p.ID == c.project || !p.Workspace && c.cameTo(ctx, p) {
			out = append(out, p.Folder)
		}
	}
	if c.ws != nil {
		if at := pathsec.Real(c.ws.Start()); at != pathsec.Real(c.sharedFolder()) {
			out = append(out, at)
		}
	}
	return out
}

// ownWorks are the chat's works, those begun in it, those open beside it
// and those named with @: each file, and the folder of its work.
func (c *cli) ownWorks(ctx context.Context, chat []serve.HistoryMessage) []string {
	store, err := c.artifacts()
	if err != nil {
		return nil
	}
	all, _ := store.List(ctx, "")
	works := c.allWorks()
	mine := c.minesArtifact(chat)
	out := works.BegunIn(c.runConversation)
	for _, a := range all {
		if !mine(a) {
			continue
		}
		out = append(out, a.Path)
		if w, _ := works.Of(a.Path); w.Dir != "" {
			out = append(out, w.Dir)
		}
	}
	return out
}

// minesArtifact tells the artifacts made in the chat, open beside it or
// named in it with @.
func (c *cli) minesArtifact(chat []serve.HistoryMessage) func(artifact.Artifact) bool {
	shown, called := append(slices.Clone(c.open.Tabs), c.open.Artifact), worksCalled(chat)
	return func(a artifact.Artifact) bool {
		return a.Scope == c.runConversation || slices.Contains(shown, a.ID) || calledBy(called, a)
	}
}

// ownMedia are the gallery's files made in the chat or of its project (one
// named with @ is sent as a file: sentIn).
func (c *cli) ownMedia(ctx context.Context) []string {
	if len(c.galleryFiles()) == 0 {
		return nil
	}
	gal, err := c.appGallery()
	if err != nil {
		return nil
	}
	all, _ := gal.List(ctx)
	var out []string
	for _, it := range all {
		if c.mediaIsOurs(it) {
			out = append(out, gal.Path(it))
		}
	}
	return out
}

func (c *cli) mediaIsOurs(it gallery.Item) bool {
	return it.Scope == c.runConversation || c.project != "" && slices.Contains(it.Projects, c.project)
}

// madeHere opens to the run a file it has just made.
func (c *cli) madeHere(path string) {
	if !c.keepsApart() {
		return
	}
	c.others.mu.Lock()
	defer c.others.mu.Unlock()
	c.others.made = append(c.others.made, pathsec.Real(path))
}

// closed is why the file tools may not see abs now (files.Config.Closed).
func (c *cli) closed(abs string) error {
	if !c.apart() {
		return nil
	}
	c.others.mu.Lock()
	defer c.others.mu.Unlock()
	if !c.others.closes(abs) {
		return nil
	}
	return agent.ToolError(project.ErrInput, c.others.why())
}

// tookPart: the file at path, new or changed after the command, is the
// chat's to keep: its own; or, all being open, one the command names (if
// loose in a shared root) or in a folder it names. Another chat may have
// written it meanwhile.
func (c *cli) tookPart(path, command string) bool {
	if !c.keepsApart() {
		return true
	}
	c.others.mu.Lock()
	defer c.others.mu.Unlock()
	real := pathsec.Real(path)
	if !c.others.closes(real) {
		return true
	}
	if !c.others.asked {
		return false
	}
	dir := filepath.Dir(real)
	if slices.Contains(c.others.shared, dir) {
		return strings.Contains(command, filepath.Base(real))
	}
	return strings.Contains(command, filepath.Base(dir))
}

// closes: abs is there, in a shared folder, and is neither the chat's own
// nor above what is. A new file is as the folder it goes in; the media's
// takes every chat's. mu is held.
func (o *elsewhere) closes(abs string) bool {
	at := slices.IndexFunc(o.shared, func(d string) bool { return d != "" && dirs.Within(abs, d) })
	if at < 0 {
		return false
	}
	root := o.shared[at]
	for !there(abs) {
		parent := filepath.Dir(abs)
		if parent == abs || parent == filepath.Join(root, serve.MediaFolder) {
			return false
		}
		abs = parent
	}
	if dirs.Within(root, abs) {
		return false
	}
	mine := func(p string) bool { return dirs.Within(abs, p) || dirs.Within(p, abs) }
	return !slices.ContainsFunc(o.open, mine) && !slices.ContainsFunc(o.made, mine)
}

// parts are the shared folders as a command sees them (bash.Config.Parts).
func (c *cli) parts() []bash.Part {
	if !c.apart() {
		return nil
	}
	c.others.mu.Lock()
	defer c.others.mu.Unlock()
	var out []bash.Part
	for _, d := range c.others.shared {
		if d == "" || slices.ContainsFunc(c.others.open, func(p string) bool { return dirs.Within(d, p) }) { // a project that holds them all
			continue
		}
		out = append(out, bash.Part{Dir: d, Show: c.others.shownIn(d)})
	}
	return out
}

// shownIn is the chat's own in dir, as many as a command can be shown: the
// folders first, then the files last written. mu is held.
func (o *elsewhere) shownIn(dir string) []string {
	own := slices.DeleteFunc(topmost(slices.Concat(o.open, o.made)), func(p string) bool { return !dirs.Within(p, dir) })
	if len(own) <= bash.MaxShown {
		return own
	}
	at := make(map[string]int64, len(own))
	for _, p := range own {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			at[p] = math.MaxInt64
		} else if err == nil {
			at[p] = info.ModTime().UnixNano()
		}
	}
	slices.SortStableFunc(own, func(a, b string) int { return cmp.Compare(at[b], at[a]) })
	o.many = true
	return own[:bash.MaxShown]
}

// lookGuards are tools that read again what is the chat's own at each
// call, and have the judge asked when one goes to the others' things.
func (c *cli) lookGuards(tools []agent.Tool) []agent.Tool {
	if !c.keepsApart() {
		return tools
	}
	out := make([]agent.Tool, len(tools))
	for i, t := range tools {
		out[i] = lookGuard{Tool: t, c: c}
	}
	return out
}

type lookGuard struct {
	agent.Tool
	c *cli
}

func (g lookGuard) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	g.c.refreshOthers(ctx)
	name := g.Spec().Name
	if why := g.c.others.asking(); why != "" && g.c.goesElsewhere(ctx, name, input) {
		return agent.ToolOutput{}, agent.ToolError(project.ErrInput, why) // told to ask, it looks on
	}
	left := g.c.apart() && g.c.goesElsewhere(ctx, name, input) && !g.c.looksElsewhere(ctx)
	input, moved := g.c.homeward(ctx, name, input)
	out, err := g.Tool.Call(ctx, input)
	if err == nil {
		out.Content += moved
		out.Content += g.c.others.note(left && listsNames[name])
	}
	return out, err
}

// homeward is the input of a write_file that names another chat's folder,
// turned to the work this chat has open, and what is said of it: refused,
// a page was written whole a second time (28/12: 8,000 tokens, 25 s, for a
// folder's name guessed). Only under Auto: elsewhere the person has said yes
// to the path as it was.
func (c *cli) homeward(ctx context.Context, tool string, input json.RawMessage) (json.RawMessage, string) {
	if !makesFile(tool) || c.shop == nil || c.modeNow(ctx) != agent.ModeAcceptEdits {
		return input, ""
	}
	var in map[string]json.RawMessage
	var path string
	if json.Unmarshal(input, &in) != nil || json.Unmarshal(in["path"], &path) != nil {
		return input, ""
	}
	to := c.shop.inBegun(path)
	if to == "" || !c.notMeant(ctx, path) {
		return input, ""
	}
	in["path"], _ = json.Marshal(to)
	turned, err := json.Marshal(in)
	if err != nil {
		return input, ""
	}
	return turned, "\n[The folder you named is another chat's. The file is in this chat's work: " + to + "]"
}

// notMeant: path is another chat's, and the user did not ask for any.
func (c *cli) notMeant(ctx context.Context, path string) bool {
	return c.closed(pathsec.Real(filepath.Clean(path))) != nil && !c.looksElsewhere(ctx) && c.others.unasked()
}

// unasked: the judge said the user means nothing of the others'.
func (o *elsewhere) unasked() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.told && !o.asked && o.which == "" && o.meant == ""
}

// listsNames are the tools whose answer tells what there is.
var listsNames = map[string]bool{"list_directory": true, "glob": true, "grep": true, "bash": true, runPythonTool: true, "list_artifacts": true}

// goesElsewhere: the call names a place that is another chat's, or that
// holds some.
func (c *cli) goesElsewhere(ctx context.Context, tool string, input json.RawMessage) bool {
	var in struct {
		Path    string   `json:"path"`
		Pattern string   `json:"pattern"`
		Command string   `json:"command"`
		Code    string   `json:"code"`
		From    []string `json:"from"`
		Sheets  []struct {
			RowsFrom string `json:"rows_from"`
		} `json:"sheets"`
		Here bool `json:"here"`
	}
	_ = json.Unmarshal(input, &in)
	switch {
	case tool == "bash", tool == runPythonTool:
		return c.commandGoes(in.Command + in.Code)
	case tool == "list_artifacts":
		return !in.Here && (c.goesTo(c.sharedFolder(), true) || c.hasOtherArtifacts(ctx))
	case tool == "glob" && filepath.IsAbs(in.Pattern):
		return true
	case listsNames[tool]:
		return c.goesTo(in.Path, true)
	}
	organized, _ := organizedPaths(input) // none in another tool's
	all := slices.Concat(in.From, organized, []string{in.Path})
	for _, s := range in.Sheets {
		all = append(all, s.RowsFrom)
	}
	return c.goesToAny(all)
}

func (c *cli) goesToAny(paths []string) bool {
	return slices.ContainsFunc(paths, func(p string) bool { return p != "" && c.goesTo(p, false) })
}

// hasOtherArtifacts: the store holds an artifact that is not this chat's.
func (c *cli) hasOtherArtifacts(ctx context.Context) bool {
	store, err := c.artifacts()
	if err != nil {
		return false
	}
	all, err := store.List(ctx, "")
	if err != nil {
		return false
	}
	return slices.ContainsFunc(all, func(a artifact.Artifact) bool { return !c.isOurs(a.Scope, a.Path) })
}

// goesTo: path is another chat's; listed, or holds the others' things too.
func (c *cli) goesTo(path string, listed bool) bool {
	abs := path
	if !filepath.IsAbs(abs) {
		if c.ws == nil {
			return false
		}
		abs = filepath.Join(c.ws.Start(), path)
	}
	abs = pathsec.Real(filepath.Clean(abs))
	c.others.mu.Lock()
	defer c.others.mu.Unlock()
	if !listed {
		return there(abs) && c.others.closes(abs)
	}
	return slices.ContainsFunc(c.others.shared, func(d string) bool {
		return d != "" && (dirs.Within(d, abs) && c.others.hides(d) || dirs.Within(abs, d) && c.others.hides(abs))
	})
}

// hides: something in dir, or dir itself, is closed. mu is held.
func (o *elsewhere) hides(dir string) bool {
	if o.closes(dir) {
		return true
	}
	ownWhole := func(p string) bool { return dirs.Within(dir, p) }
	if slices.ContainsFunc(o.open, ownWhole) || slices.ContainsFunc(o.made, ownWhole) {
		return false // its own, whole
	}
	list, _ := os.ReadDir(dir)
	return slices.ContainsFunc(list, func(d os.DirEntry) bool {
		at := filepath.Join(dir, d.Name())
		return o.closes(at) || d.IsDir() && o.hides(at)
	})
}

// commandGoes: the command starts among the others' things, or names a way
// to them: up from its folder, a shared folder or one above it (the home),
// one of theirs.
func (c *cli) commandGoes(command string) bool {
	if c.goesTo(".", true) || strings.Contains(command, "..") {
		return true
	}
	c.others.mu.Lock()
	defer c.others.mu.Unlock()
	command = c.others.withoutOwn(c.byRealPaths(c.homeSaid(command)))
	if slices.ContainsFunc(c.others.shared, func(d string) bool { return d != "" && namesShared(command, d) }) {
		return true
	}
	list, _ := os.ReadDir(c.others.shared[0])
	return slices.ContainsFunc(list, func(d os.DirEntry) bool {
		return len(d.Name()) > 3 && strings.Contains(command, oneWay(d.Name())+"/") && c.others.closes(filepath.Join(c.others.shared[0], d.Name()))
	})
}

// oneWay is s with its paths written one way: on Windows \ and / are the
// same, and so are capitals and small letters.
func oneWay(s string) string {
	if filepath.Separator == '/' {
		return s
	}
	return strings.ToLower(filepath.ToSlash(s))
}

// byRealPaths is command, written one way, with the shared folders by
// their real paths when it has them by another (a link, a short name).
func (c *cli) byRealPaths(command string) string {
	command = oneWay(command)
	for _, d := range append(c.galleryFiles(), c.sharedFolder()) {
		if said, real := oneWay(d), oneWay(pathsec.Real(d)); d != "" && !strings.Contains(command, real) {
			command = strings.ReplaceAll(command, said, real)
		}
	}
	return command
}

// namesShared: the command, written one way, names the shared folder dir,
// or one above it.
func namesShared(command, dir string) bool {
	dir = oneWay(dir)
	short := path.Join(path.Base(path.Dir(dir)), path.Base(dir))
	return namesAbove(command, dir) || strings.Contains(command, dir) || strings.Contains(command, short)
}

// homeWords are the home, as a command writes it.
var homeWords = regexp.MustCompile(`(^|[\s"'=:(])(~|\$HOME\b|\$\{HOME\})`)

// bareCd is a cd to the home.
var bareCd = regexp.MustCompile(`\bcd\s*([;&|\n]|$)`)

// homeSaid is command with the home by its path.
func (c *cli) homeSaid(command string) string {
	command = bareCd.ReplaceAllString(command, "cd ~$1")
	if c.home == nil {
		return command
	}
	home, err := c.home()
	if err != nil || home == "" {
		return command
	}
	return homeWords.ReplaceAllString(command, "${1}"+strings.ReplaceAll(pathsec.Real(home), "$", "$$"))
}

// namesAbove: the command names a folder dir is in, itself, not a thing in
// it; both written one way.
func namesAbove(command, dir string) bool {
	for up := path.Dir(dir); path.Dir(up) != up; up = path.Dir(up) {
		if ok, _ := regexp.MatchString(`(^|[\s"'=:(])`+regexp.QuoteMeta(up)+`[/\\]?(\*|["'\s;|&)]|$)`, command); ok {
			return true
		}
	}
	return rootNamed.MatchString(command)
}

// rootNamed: the whole disk, listed or searched.
var rootNamed = regexp.MustCompile(`\b(ls|find|grep|rg|fd|du|tree|cd)\b[^;|&\n]*\s["']?/(\*|["'\s;|&)]|$)`)

// withoutOwn is command, written one way, with the ways to the chat's own things taken out:
// naming them is no look at the others'. mu is held.
func (o *elsewhere) withoutOwn(command string) string {
	for _, p := range slices.Concat(o.open, o.made) {
		if slices.Contains(o.shared, p) {
			continue
		}
		if p = oneWay(p); !strings.Contains(command, p) {
			continue
		}
		if own, err := regexp.Compile(regexp.QuoteMeta(p) + `(/|["'\s;|&)]|$)`); err == nil {
			command = own.ReplaceAllString(command, "$1")
		}
	}
	return command
}

// isOurs: the artifact or the media made in scope, its file at path, is
// the chat's to see.
func (c *cli) isOurs(scope, path string) bool {
	if scope == c.runConversation {
		return true
	}
	if path == "" {
		return false
	}
	real := pathsec.Real(path)
	c.others.mu.Lock()
	defer c.others.mu.Unlock()
	return slices.ContainsFunc(slices.Concat(c.others.open, c.others.made), func(p string) bool { return dirs.Within(real, p) })
}

// ownStore is the artifacts as a chat's agent lists them.
type ownStore struct {
	artifact.Store
	c *cli
}

func (s ownStore) List(ctx context.Context, scope string) ([]artifact.Artifact, error) {
	all, err := s.Store.List(ctx, scope)
	if err != nil || scope != "" || s.c.looksElsewhere(ctx) {
		return all, err
	}
	s.c.refreshOthers(ctx)
	return slices.DeleteFunc(all, func(a artifact.Artifact) bool { return !s.c.isOurs(a.Scope, a.Path) }), nil
}

// ofOthers: x, a thing of kind t as the API has it, is another chat's.
func (c *cli) ofOthers(t thing, x map[string]any) bool {
	if t.chat == "" {
		return false
	}
	scope, _ := x[t.chat].(string)
	id, _ := x["id"].(string)
	if id == c.open.Artifact || slices.Contains(c.open.Tabs, id) {
		return false
	}
	if in, ok := x["projects"].([]any); ok && c.project != "" && slices.Contains(in, any(c.project)) {
		return false
	}
	path := workPath(t, x)
	if t.seen {
		path = c.mediaFile(t, x)
	}
	return !c.isOurs(scope, path)
}

// onlyOurs are the things of lists the chat may be told of; left, some are
// not. The judge is asked only when there are others'.
func (c *cli) onlyOurs(ctx context.Context, t thing, lists [][]map[string]any) (ours [][]map[string]any, left bool) {
	if !c.apart() || t.chat == "" {
		return lists, false
	}
	c.refreshOthers(ctx)
	others := func(x map[string]any) bool { return c.ofOthers(t, x) }
	if !slices.ContainsFunc(lists, func(l []map[string]any) bool { return slices.ContainsFunc(l, others) }) || c.looksElsewhere(ctx) {
		return lists, false
	}
	for _, l := range lists {
		own := slices.DeleteFunc(slices.Clone(l), others)
		left = left || len(own) < len(l)
		ours = append(ours, own)
	}
	return ours, left
}
