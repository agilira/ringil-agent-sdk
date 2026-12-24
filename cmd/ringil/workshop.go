// workshop.go: each artifact in a folder of its own
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/agilira/orpheus/pkg/orpheus"
	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/delegate"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/tools/files"
	"golang.org/x/text/unicode/norm"
)

// The working folder of serve's chats is where the agent works when the
// person names no folder and no project (Antonio 05/12: "gli artefatti
// esistono per quando l'utente non specifica né una cartella né un
// progetto"). Each work is an artifact with a folder of its own, so two
// never write over each other's files. A work has no git history of its
// own (13/12, Antonio): history is a project's, and a work moved into one
// is kept by the project's repository.

// startWorkTool is the tool that starts a work.
const startWorkTool = "start_work"

// workshopPrompt tells the model, in a chat of no project, how its work
// is kept: a work at a time, its files named alone (14/12, Antonio: it
// told the person of its folders; the code keeps them, it never hears of
// them).
const workshopPrompt = `## Your works
Each piece of work you make (a page, a site, a document, an app, a comparison) is a work: call start_work before writing its first file, then name its files alone (index.html, style.css, img/logo.svg). Each piece asked is a work of its own, two in one request too (a site and a newsletter: two works). A new request is a new work, even one like an earlier work: never change an earlier work unless the user asks to change that work. The work you are on stays so in the chat's next requests: to change it, name its files alone again; to change another work of this chat, call start_work with its title (each file shown to the user is said with its work's title), then name its files alone. Change files in place: never a copy under another name (the open view shows each change; a copy is one more artifact).`

// projectWorkshopPrompt is how a project's run keeps its works: the
// project's own places first (14/12, Antonio: a report goes in its
// folder of reports, no folder of its own).
const projectWorkshopPrompt = `## Your works in the project
A piece of several files (a site, an app, a set of posts) starts with start_work, which gives it a folder of its own in the project. A file on its own (a report, a post, a document) goes where the project's block says files of its kind go; if it says nothing, where the project already keeps files of its kind; else in the project's folder itself.`

// workshop is where a run's works go: the working folder of a chat of no
// project, a project's folder.
type workshop struct {
	root string // the working folder, resolved
	// project: the root is a project's, its files may sit in it; else a
	// file is always a work's, and relative paths start in the work begun
	// (start).
	project bool
	start   func(dir string) error        // moves where relative paths start
	at      func() string                 // where they start now
	started func(dir, title string) error // records the work (artifact.Store.StartWork)
	// works are the works there are, their titles by their folders
	// (artifact.Store.Works); chatWorks the chat's, its folders by their
	// titles.
	works     func() map[string]string
	chatWorks func() map[string]string
	// mu guards begun and title: the work the run is on in a chat of no
	// project, the one started or written in last; the next starts once
	// it has a file.
	mu           sync.Mutex
	begun, title string
}

// newWorkshop is the workshop of root, the working folder of a chat of
// no project.
func newWorkshop(root string) *workshop {
	return &workshop{root: pathsec.Real(root)}
}

// slugOf makes a folder name from a title: letters and digits without
// accents, lower case, words joined by -, at most 48; "work" if nothing
// is left.
func slugOf(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range norm.NFD.String(strings.ToLower(title)) {
		switch {
		case unicode.Is(unicode.Mn, r): // an accent, apart from its letter
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		default:
			dash = true
		}
	}
	return capSlug(b.String())
}

// capSlug keeps a name to 48 letters, "work" if it has none.
func capSlug(s string) string {
	if len(s) > 48 {
		s = strings.TrimRight(s[:48], "-")
	}
	if s == "" {
		return "work"
	}
	return s
}

type startWorkIn struct {
	Title string `json:"title" desc:"A short name for the work, as the user would call it: Pizzeria site"`
	// Kind is one of agent.WorkKinds: the description lists them, so that
	// one added is offered with no change here (24/12).
	Kind string `json:"kind,omitempty" desc:"What it is, one of the kinds listed; left out when it is none of them"`
}

// tool is start_work: a new work, its folder's name made unique.
func (w *workshop) tool() agent.Tool {
	d := "Start a new piece of work, before writing its first file: each piece asked is one, even one like an earlier work. Given the title of a work of this chat, it goes back to that one, to change it. Name its files alone afterwards: they are this work's until you start another."
	if w.project {
		d = "Start a new piece of several files (a site, an app, a set of posts) in the project, in a folder of its own: write its files in the folder it gives."
	}
	d += " Its kind (" + strings.Join(agent.WorkKinds, ", ") + ") gives you how such a piece is made well: follow it."
	// asked for a work, its folder is asked too (Antonio 05/12: "il
	// permesso è implicito"): it runs without asking, as it only makes
	// an empty folder of a free name; never in plan mode, where nothing
	// is made
	return agent.NewTool(startWorkTool, d, w.make, agent.SelfConfirms())
}

// make starts the work asked, and says how one of its kind is made: the
// same words as when the person chose the kind (works).
func (w *workshop) make(_ context.Context, in startWorkIn) (string, error) {
	if !agent.LabelWork(in.Kind) {
		return "", agent.ToolError(agent.ErrToolInput, "The kinds are "+strings.Join(agent.WorkKinds, ", ")+": give one of them, or none.")
	}
	said, err := w.begin(strings.TrimSpace(in.Title))
	if how := works[in.Kind]; err == nil && how != "" {
		said += "\n\n" + how
	}
	return said, err
}

// begin starts a work of title, or goes back to the chat's.
func (w *workshop) begin(title string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if dir, ok := w.ofChat(title); ok {
		if w.start(dir) != nil {
			return "", agent.ToolError(agent.ErrToolInput, "That work cannot be changed now: start a new one.")
		}
		w.begun, w.title = dir, title
		return "Back on «" + title + "»: name its files alone. " + doneSaid, nil
	}
	if err := w.mayStart(title); err != nil {
		return "", err
	}
	name, err := w.open(title)
	if err != nil {
		return "", err
	}
	if w.project {
		return "Started «" + title + "»: write its files in " + name + "/, there already. " + doneSaid, nil
	}
	dir := filepath.Join(w.root, name)
	if w.start != nil {
		if err := w.start(dir); err != nil {
			return "", err
		}
	}
	w.begun, w.title = dir, title
	return "Started «" + title + "»: name its files alone, such as index.html, never by a whole path. Its folder is there already, make no other; your commands start in it, with no cd. " + doneSaid, nil
}

// doneSaid is when a work is done: without it the agent went on trying the
// page as a programmer does, a browser looked for, a test tool to install
// from the net, and never ended (24/12).
const doneSaid = "Once its files are written the work is done: tell the user in a line or two. Do not look for, install or run a browser or a test tool to try it."

// onto has the run on the work in dir, of title, when it is a work of
// the root's other than the one it is on: a work changed (its files
// written) or the chat's last, at a run's start (14/12: the next request
// in the chat names its files alone too).
func (w *workshop) onto(dir string) {
	if w.project || w.start == nil || w.works == nil {
		return
	}
	title, ok := w.works()[dir]
	if !ok || filepath.Dir(dir) != w.root {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.begun == dir || w.start(dir) != nil {
		return
	}
	w.begun, w.title = dir, title
}

// ofChat is the folder of the chat's work of title, in a chat of no
// project: started again, it is resumed (14/12: a later request names a
// work by its title, never by a folder).
func (w *workshop) ofChat(title string) (string, bool) {
	if w.project || w.start == nil || w.chatWorks == nil {
		return "", false
	}
	for t, dir := range w.chatWorks() {
		// one of the root's still there; a work moved into a project, or
		// gone, is not resumed (audit 14/12: its title held for good)
		if strings.EqualFold(t, title) && filepath.Dir(dir) == w.root && !empty(dir) {
			return dir, true
		}
	}
	return "", false
}

// mayStart: a work of title may start now: titled, and in a chat of no
// project the one begun has a file (14/12: two started at once, both
// works' files went in the second).
func (w *workshop) mayStart(title string) error {
	if title == "" {
		return agent.ToolError(agent.ErrToolInput, "Give the work a title.")
	}
	if !w.project && w.begun != "" && empty(w.begun) {
		return agent.ToolError(agent.ErrToolInput, "Write the files of «"+w.title+"» first: start the next work after.")
	}
	return nil
}

// open makes the work's folder, its name free, and records it: its name.
func (w *workshop) open(title string) (string, error) {
	name, err := w.mkdir(slugOf(title))
	if err != nil {
		return "", err
	}
	if w.started != nil {
		if err := w.started(filepath.Join(w.root, name), title); err != nil {
			_ = os.Remove(filepath.Join(w.root, name)) // empty, ours
			return "", err
		}
	}
	return name, nil
}

// empty: dir has nothing in it, or is not there.
func empty(dir string) bool {
	f, err := os.OpenInRoot(filepath.Dir(dir), filepath.Base(dir))
	if err != nil {
		return true
	}
	defer func() { _ = f.Close() }()
	_, err = f.Readdirnames(1)
	return err != nil
}

// maxSame bounds the folders of one name: name, name-2, … name-99.
const maxSame = 99

// mkdir makes the first free folder of the name.
func (w *workshop) mkdir(base string) (string, error) {
	for i := 1; i <= maxSame; i++ {
		name := base
		if i > 1 {
			name += "-" + strconv.Itoa(i)
		}
		err := os.Mkdir(filepath.Join(w.root, name), 0o750)
		if err == nil {
			return name, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return "", agent.ToolError(agent.ErrToolInput, "The folder could not be made: try another title.")
		}
	}
	return "", agent.ToolError(agent.ErrToolInput, "There are already "+strconv.Itoa(maxSame)+" works of that name: choose another title.")
}

// folderOf is the artifact folder a path is in ("" if none), and whether
// the path is loose in the working folder itself.
func (w *workshop) folderOf(path string) (name string, loose bool) {
	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(w.from(), abs)
	}
	dir := pathsec.Real(filepath.Dir(filepath.Clean(abs)))
	rel, err := filepath.Rel(w.root, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false // elsewhere: a folder the person named
	}
	if rel == "." {
		return "", true
	}
	return strings.Split(rel, string(filepath.Separator))[0], false
}

// from is where relative paths start: the work begun, else the root.
func (w *workshop) from() string {
	if w.at != nil {
		return w.at()
	}
	return w.root
}

// guard wraps write_file and edit_file: a new file loose in the working
// folder is refused (it goes in a work). edit_file may still change a
// loose file that is already there: the person points at it.
func (w *workshop) guard(t agent.Tool) agent.Tool {
	return guarded{Tool: t, w: w}
}

type guarded struct {
	agent.Tool
	w *workshop
}

func (g guarded) Call(ctx context.Context, input json.RawMessage) (agent.ToolOutput, error) {
	var in struct {
		Path string `json:"path"`
	}
	if json.Unmarshal(input, &in) != nil || in.Path == "" {
		return g.Tool.Call(ctx, input) // the tool says what is wrong
	}
	name, loose := g.w.folderOf(in.Path)
	if loose && !g.w.project && g.Spec().Name == "write_file" {
		return agent.ToolOutput{}, g.w.refuseLoose()
	}
	out, err := g.Tool.Call(ctx, input)
	if _, worker := delegate.Current(ctx); err == nil && name != "" && !worker {
		g.w.onto(filepath.Join(g.w.root, name)) // a work changed: the run is on it (a worker's moves it not: audit 14/12)
	}
	return out, err
}

// refuseLoose says a file goes in a work: the one begun, when there is one
// (24/12: told to start it again, the agent that had named its files by
// their whole path did, was refused, and went looking around).
func (w *workshop) refuseLoose() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.begun != "" {
		return agent.ToolError(agent.ErrToolInput, "«"+w.title+"» is started: name its files alone, such as index.html, not by a whole path. Another piece of work, if that is what is asked, starts with "+startWorkTool+".")
	}
	return agent.ToolError(agent.ErrToolInput, looseRefused)
}

// looseRefused is said with no work begun.
const looseRefused = "Start the work first with " + startWorkTool + ", then name its files alone (or, to change a work you made, write its files where they are)."

// openShop opens the run's workshop under serve, in its working folder
// (the first granted directory): serve's own, the artifacts' folder, or
// the project's; a --workspace is a folder the person named, written as
// they say, as a workspace chosen in the app (14/12), and the terminal
// works where it was started.
func (c *cli) openShop(ctx *orpheus.Context, dirs []string) {
	if c.server == nil || len(dirs) == 0 || c.shop != nil || c.inWorkspace || len(ctx.GetFlagStringSlice("workspace")) > 0 {
		return
	}
	c.shop = newWorkshop(dirs[0])
	c.shop.project = c.projectWork != nil
	c.shop.started = func(dir, title string) error {
		store, err := c.artifacts()
		if err != nil {
			return err
		}
		return store.StartWork(context.Background(), dir, title)
	}
	c.shop.chatWorks = c.chatWorks
	// the workshop's works are folders: a set's never (18/12)
	c.shop.works = func() map[string]string { return c.allWorks().Folders() }
}

// movable: relative paths start in the run's current work (a chat of no
// project's).
func (c *cli) movable() bool { return c.shop != nil && !c.shop.project }

// bindShop has the workshop move where the file tools start, in a chat
// of no project.
func (c *cli) bindShop(ws files.Workspace) {
	if !c.movable() {
		return
	}
	c.shop.start, c.shop.at = ws.SetStart, ws.Start
	if last := c.lastWork(); last != "" {
		c.shop.onto(last)
	}
}

// lastWork is the folder of the work of the root the run's chat changed
// last, "" for none.
func (c *cli) lastWork() string {
	var last artifact.Artifact
	dir := ""
	for _, f := range c.chatFiles() {
		if filepath.Dir(f.work) == c.shop.root && f.Updated.After(last.Updated) {
			last, dir = f.Artifact, f.work
		}
	}
	return dir
}

// chatWorks are the folders of the run's chat's works, by their titles:
// of two of a title, the one changed last.
func (c *cli) chatWorks() map[string]string {
	out := map[string]string{}
	at := map[string]artifact.Artifact{}
	works := c.allWorks()
	for _, f := range c.chatFiles() {
		title := works.Folders()[f.work]
		if was, ok := at[title]; !ok || f.Updated.After(was.Updated) {
			out[title], at[title] = f.work, f.Artifact
		}
	}
	return out
}

// workFile is an artifact of a work, the work's folder with it.
type workFile struct {
	artifact.Artifact
	work string
}

// chatFiles are the run's chat's artifacts in works of a folder, a file
// in a folder of one too (img/logo.svg): the workshop's are folders, a
// set's files are none of them (18/12).
func (c *cli) chatFiles() []workFile {
	if c.runConversation == "" {
		return nil
	}
	store, err := c.artifacts()
	if err != nil {
		return nil
	}
	list, err := store.List(context.Background(), c.runConversation)
	if err != nil {
		return nil
	}
	works := c.allWorks()
	var out []workFile
	for _, a := range list {
		if w, ok := works.Of(a.Path); ok && w.Dir != "" {
			out = append(out, workFile{a, w.Dir})
		}
	}
	return out
}

// allWorks are the works there are.
func (c *cli) allWorks() artifact.Works {
	store, err := c.artifacts()
	if err != nil {
		return artifact.Works{}
	}
	works, _ := store.Works(context.Background())
	return works
}

// shopTools is start_work, when the run has a workshop.
func (c *cli) shopTools() []agent.Tool {
	if c.shop == nil {
		return nil
	}
	return []agent.Tool{c.shop.tool()}
}

// shopWrites are the write tools, guarded by the workshop when there is one.
func (c *cli) shopWrites(tools []agent.Tool) []agent.Tool {
	if c.shop == nil {
		return tools
	}
	out := make([]agent.Tool, len(tools))
	for i, t := range tools {
		out[i] = c.shop.guard(t)
	}
	return out
}

// workshopSystem tells the model how its works are kept, when it can
// start them.
func (c *cli) workshopSystem(system string) string {
	if c.shop == nil || c.finalTools == nil || !c.finalTools.Has(startWorkTool) {
		return system
	}
	if c.shop.project {
		return system + "\n\n" + projectWorkshopPrompt
	}
	return system + "\n\n" + workshopPrompt
}
