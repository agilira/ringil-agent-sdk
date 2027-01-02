// sentcopy.go: a file the person sent is changed in a copy
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/delegate"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/revision"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// What the person sends stays as they sent it (Antonio, 29/12): the folder
// it is kept in is never written, by the file tools nor by commands
// (sentFolders), and a change the agent makes to a file there goes to a
// copy in its work, the same one each time. The copy is an artifact as any
// other, and takes the file's place beside the chat
// (artifact.Artifact.CopyOf). By code: a small model told to copy first
// forgets.

// sentFolders is the folder of what is sent to serve's chats, none in the
// terminal: there "attachments" is a folder as any other.
func (c *cli) sentFolders() []string {
	if c.server == nil {
		return nil
	}
	dir := c.sharedFolder()
	if dir == "" {
		return nil
	}
	return []string{filepath.Join(dir, "attachments")}
}

// copiesSent wraps the write tools: what they would change of a file sent
// they change in its copy.
func (c *cli) copiesSent(tools []agent.Tool) []agent.Tool {
	in := c.sentFolders()
	if len(in) == 0 {
		return tools
	}
	s := &sentCopies{c: c, folder: pathsec.Real(in[0]), at: map[string]*sentCopy{}}
	c.sent = s
	out := make([]agent.Tool, len(tools))
	for i, t := range tools {
		out[i] = copying{Tool: t, s: s}
	}
	return out
}

// sentCopies are the copies a run knows of what was sent.
type sentCopies struct {
	c      *cli
	folder string // where what is sent is, resolved
	mu     sync.Mutex
	at     map[string]*sentCopy // by the file or folder sent
	// byPerson: who changes them is the person, who sees the file: there is
	// nothing to read first
	byPerson bool
}

// sentCopy is one: made for a change, it is gone again when no change is
// made in it (audit 30/12: a copy equal to the file sent took its place).
type sentCopy struct {
	root string
	busy int    // the changes under way
	undo func() // takes it away; nil once changed, or found there
}

type copying struct {
	agent.Tool
	s *sentCopies
}

func (t copying) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	var in map[string]json.RawMessage
	var path string
	if json.Unmarshal(input, &in) != nil || json.Unmarshal(in["path"], &path) != nil {
		return t.Tool.Call(ctx, input) // the tool says what is wrong
	}
	real := pathsec.Real(t.s.c.absPath(path))
	item := t.s.itemOf(real)
	defer t.s.holdSent(append(t.s.fromPaths(in["from"]), real))()
	if item == "" {
		t.s.ours(ctx, real)
		out, err := t.Tool.Call(ctx, input)
		if err == nil {
			t.s.madeFrom(ctx, in["from"], real)
			t.s.keep(ctx, real)
		}
		return out, err
	}
	if !there(real) {
		return t.Tool.Call(ctx, input) // a new file there: refused by the tool
	}
	return t.inCopy(ctx, in, item, real)
}

// inCopy has the tool change the copy of the file at real.
func (t copying) inCopy(ctx context.Context, in map[string]json.RawMessage, item, real string) (agent.ToolOutput, error) {
	to, c, err := t.s.take(ctx, item, real)
	if err != nil {
		return agent.ToolOutput{}, err
	}
	if said := startsAgain(t.s, in["from"], real, to, c); said != nil {
		t.s.done(item, c, true)
		return agent.ToolOutput{}, said
	}
	changed := false
	defer func() { t.s.done(item, c, changed) }()
	if in["path"], err = json.Marshal(to); err != nil {
		return agent.ToolOutput{}, err
	}
	t.s.ours(ctx, to)
	input, err := json.Marshal(in)
	if err != nil {
		return agent.ToolOutput{}, err
	}
	out, err := t.Tool.Call(ctx, input)
	if err != nil {
		return out, err
	}
	changed = true
	t.s.keep(ctx, to)
	out.Content += "\nThe file the user sent stays as it is. This is its copy, " + said(to) + ": make every other change there."
	return out, nil
}

// holdSent keeps the person's first note off the PDFs sent among paths until the
// func it returns (pdfnotes.go): each would make a copy of its own, and the work
// be in two (audit 1/1/2027).
func (s *sentCopies) holdSent(paths []string) func() {
	shelf, err := s.c.revisions()
	paths = slices.DeleteFunc(paths, func(p string) bool {
		return s.itemOf(p) == "" || !strings.EqualFold(filepath.Ext(p), ".pdf")
	})
	if err != nil || len(paths) == 0 {
		return func() {}
	}
	slices.Sort(paths) // in the same order for all
	var free []func()
	for _, p := range slices.Compact(paths) {
		free = append(free, shelf.Hold(revision.KeyOf(p)))
	}
	return func() {
		for _, f := range free {
			f()
		}
	}
}

// ours tells the file tools that the PDF at path is the chat's copy of one
// sent: with the person's notes alone, nothing in it says that we made it.
func (s *sentCopies) ours(ctx context.Context, path string) {
	store, err := s.c.artifacts()
	scope, _ := artifact.ScopeOf(ctx)
	if err != nil || scope == "" || !strings.EqualFold(filepath.Ext(path), ".pdf") {
		return
	}
	all, _ := store.List(ctx, scope)
	if slices.ContainsFunc(all, func(a artifact.Artifact) bool { return a.Path == path && a.CopyOf != "" }) {
		s.c.ws.Ours(path)
	}
}

// startsAgain refuses edit_pdf from the file sent, onto its copy, once that is
// changed: what was changed in it would go without a word.
func startsAgain(s *sentCopies, from json.RawMessage, real, to string, c *sentCopy) error {
	s.mu.Lock()
	fresh := c.undo != nil
	s.mu.Unlock()
	if fresh || !slices.Contains(s.fromPaths(from), real) {
		return nil
	}
	return agent.ToolError(agent.ErrToolInput, "The file the user sent has a copy, changed already: "+said(to)+". To change it further, give that path in from and in path. To start again from the one sent, give this in from, and in path that of the copy.")
}

// fromPaths are the files edit_pdf's from names, where they are.
func (s *sentCopies) fromPaths(from json.RawMessage) []string {
	var all []struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(from, &all)
	out := make([]string, len(all))
	for i, f := range all {
		out[i] = pathsec.Real(s.c.absPath(f.Path))
	}
	return out
}

// itemOf is the file or folder sent that real is, or is in: the first
// thing of its batch; "" for what was not sent.
func (s *sentCopies) itemOf(real string) string {
	if !dirs.Within(real, s.folder) {
		return ""
	}
	rel, err := filepath.Rel(s.folder, real)
	if err != nil {
		return ""
	}
	parts := strings.SplitN(rel, string(filepath.Separator), 3)
	if len(parts) < 2 {
		return ""
	}
	return filepath.Join(s.folder, parts[0], parts[1])
}

// take is where real, of the item sent, is in the item's copy, made now if
// there is none; done says the change is over.
func (s *sentCopies) take(ctx context.Context, item, real string) (string, *sentCopy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rel, err := filepath.Rel(item, real)
	if err != nil {
		return "", nil, err
	}
	if s.at[item] == nil || !there(s.at[item].root) {
		if err := s.find(ctx, item, real); err != nil {
			return "", nil, err
		}
	}
	c := s.at[item]
	c.busy++
	return filepath.Join(c.root, rel), c, nil
}

// find has the item's copy in s.at: the chat's, or a new one. mu is held.
func (s *sentCopies) find(ctx context.Context, item, real string) error {
	if root := s.known(ctx, item); root != "" {
		s.at[item] = &sentCopy{root: root}
		return nil
	}
	if !s.byPerson && !s.c.ws.Seen(real) {
		return agent.ToolError(files.ErrNotRead, "Read "+said(real)+" before changing it. The change is then made in a copy: the file the user sent stays as it is.")
	}
	made, err := s.make(ctx, item)
	if err == nil {
		s.at[item] = made
	}
	return err
}

// done ends a change to the item's copy: one made for it is taken away
// when nothing was changed, and no other change is under way.
func (s *sentCopies) done(item string, c *sentCopy, changed bool) {
	if c == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c.busy--
	if changed {
		c.undo = nil
	}
	if c.busy == 0 && c.undo != nil {
		c.undo()
		if s.at[item] == c {
			delete(s.at, item)
		}
	}
}

// sentAs is the file sent that the one at path is the copy of, "" for none.
func (s *sentCopies) sentAs(path string) string {
	if s == nil {
		return ""
	}
	real := pathsec.Real(path)
	s.mu.Lock()
	defer s.mu.Unlock()
	for item, c := range s.at {
		if rel, err := filepath.Rel(c.root, real); err == nil && filepath.IsLocal(rel) && there(filepath.Join(item, rel)) {
			return filepath.Join(item, rel)
		}
	}
	return ""
}

// byCommand takes the file a command made of one sent as its copy: the
// only one of its kind among those made, by a command that names the file
// sent (audit 30/12: cp, then edit_file).
func (s *sentCopies) byCommand(ctx context.Context, command string, made []string) {
	if s == nil {
		return
	}
	for _, sent := range sentIn(serve.ChatOf(ctx)) {
		sent = pathsec.Real(sent)
		alike := slices.DeleteFunc(slices.Clone(made), func(p string) bool { return !strings.EqualFold(filepath.Ext(p), filepath.Ext(sent)) })
		if len(alike) != 1 || s.itemOf(sent) != sent || !strings.Contains(command, filepath.Base(sent)) {
			continue
		}
		s.madeOf(ctx, sent, alike[0])
	}
}

// madeOf takes the file at path as the copy of the one sent, that has none.
func (s *sentCopies) madeOf(ctx context.Context, sent, path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.at[sent] == nil && s.known(ctx, sent) == "" {
		s.at[sent] = &sentCopy{root: pathsec.Real(path)}
	}
}

// madeFrom takes the PDF made at path as the copy of the one sent it was made
// from (edit_pdf's from), when it is that alone, and whole.
func (s *sentCopies) madeFrom(ctx context.Context, from json.RawMessage, path string) {
	var all []struct {
		Path  string `json:"path"`
		Pages string `json:"pages"`
	}
	if json.Unmarshal(from, &all) != nil || len(all) != 1 || all[0].Pages != "" || !strings.EqualFold(filepath.Ext(all[0].Path), ".pdf") { // a page printed is not its copy
		return
	}
	if sent := pathsec.Real(s.c.absPath(all[0].Path)); s.itemOf(sent) == sent {
		s.madeOf(ctx, sent, path)
	}
}

// keep keeps the file at path among the artifacts, once, when it is the
// copy of one sent.
func (s *sentCopies) keep(ctx context.Context, path string) {
	sent := s.sentAs(path)
	scope, _ := artifact.ScopeOf(ctx)
	store, err := s.c.artifacts()
	if sent == "" || err != nil || scope == "" {
		return
	}
	all, _ := store.List(ctx, scope)
	if !slices.ContainsFunc(all, func(a artifact.Artifact) bool { return a.Path == path && a.CopyOf == sent }) {
		s.c.keepOne(ctx, path, "")
	}
}

// known is the item's copy that the chat has already, "" for none.
func (s *sentCopies) known(ctx context.Context, item string) string {
	scope, _ := artifact.ScopeOf(ctx)
	store, err := s.c.artifacts()
	if err != nil || scope == "" {
		return ""
	}
	all, _ := store.List(ctx, scope)
	for _, a := range all { // the latest first
		if a.CopyOf != "" && dirs.Within(a.CopyOf, item) && artifact.IsThere(a) {
			if root := rootOf(a, item); root != "" {
				return root
			}
		}
	}
	return ""
}

// rootOf is the copy of the item that a, the copy of a file of it, is in,
// "" when a is no longer where it was in it.
func rootOf(a artifact.Artifact, item string) string {
	if a.CopyOf == item {
		return a.Path
	}
	root, _ := strings.CutSuffix(a.Path, strings.TrimPrefix(a.CopyOf, item))
	if root == a.Path {
		return ""
	}
	return root
}

// make copies the item in the run's work, a new one of its name in a chat
// of no project.
func (s *sentCopies) make(ctx context.Context, item string) (*sentCopy, error) {
	leave := func() {}
	if s.c.movable() {
		_, worker := delegate.Current(ctx)
		undo, err := s.c.shop.hold(stemOf(item), worker)
		if err != nil {
			return nil, err
		}
		leave = undo
	}
	to, err := s.c.ws.CopyNew(ctx, item, filepath.Base(item))
	if err != nil {
		leave()
		return nil, err
	}
	s.c.madeHere(to)
	return &sentCopy{root: to, undo: func() {
		_ = os.RemoveAll(to) // ours, just made and never changed
		leave()
	}}, nil
}

// stemOf is the name of the file at path without its ending.
func stemOf(path string) string {
	name := filepath.Base(path)
	return strings.TrimSuffix(name, filepath.Ext(name))
}
