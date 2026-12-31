// useapp.go: Ringil uses its own app, by the list of the app's actions
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/project"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// appActionsJSON is the list of the app's actions, the one its buttons
// are tied to (app/src/actions.ts).
//
//go:embed appactions.json
var appActionsJSON []byte

// appAction is one of them.
type appAction struct {
	Screens   []string          `json:"screens"`
	Does      string            `json:"does"`
	Needs     map[string]string `json:"needs"`
	LastClick string            `json:"last_click"`
}

// useAppTool is the tool Ringil uses its app with.
const useAppTool = "use_app"

// The actions Ringil does: of the list, each with its code here.
const (
	placeChoose = "place.choose"
	placeFolder = "place.folder"
)

type useAppIn struct {
	Action string `json:"action" enum:"place.choose,place.folder" desc:"The action"`
	Place  string `json:"place,omitempty" desc:"place.choose: the place as the user called it: a project's or a workspace's name or ID, or a folder's name or path (whole, or from the home: Desktop/shop)"`
	Then   string `json:"then,omitempty" desc:"What the user asked to do there, whole, in your words: you go on with it once there. Empty when they only asked to go"`
	Make   bool   `json:"make,omitempty" desc:"Only when you told the user the folder is not there and they said to make it: makes it, and goes there"`
	Back   bool   `json:"unarchive,omitempty" desc:"Only when you told the user the project is archived and they said to take it out"`
}

// useAppTools is use_app, in the owner's own chat in the app: never in an
// automation, a chat app, another agent's task or a worker.
func (c *cli) useAppTools() []agent.Tool {
	if !c.inApp() {
		return nil
	}
	var list map[string]appAction
	if json.Unmarshal(appActionsJSON, &list) != nil {
		return nil // TestAppActions holds it readable
	}
	d := "Use the Ringil app the user is in, as they would by hand.\n" +
		"- " + placeChoose + ": " + list[placeChoose].Does + " Any folder will do, one never opened before too; a folder in another by its path (argus/docs).\n"
	if c.chooseFolder != nil {
		d += "- " + placeFolder + ": " + list[placeFolder].Does + " For when they want to work in a folder and did not say which.\n"
	}
	d += "Call it when the user asks to go or work somewhere (\"let's go to X\", \"let's work on X\"): that asks for it, never ask again. " +
		"Call it at once, with the place just as they said it, before any search: it finds folders itself, and says when there are several or none. " +
		"Never for something to read, check or change elsewhere while you stay here: do that with its files' paths, the chat stays where it is. " +
		"Never on your own: when the work is clearly another place's, say so in one line and let the user decide. " +
		"Go to the very folder they named, never to one around it, and never offer to move the chat: they ask, you go. " +
		"To the user a place is \"the project\" or \"the folder\", never \"a place\". " +
		"Call it alone and last: you go on there."
	return []agent.Tool{agent.NewTool(useAppTool, d, c.useApp, agent.Internal())}
}

// inApp: this run is the owner's own chat in the app.
func (c *cli) inApp() bool {
	return c.ownersChat() && !c.restricted()
}

// ownersChat: the same, of an agent with few tools too.
func (c *cli) ownersChat() bool {
	return c.server != nil && c.runConversation != "" && !c.inTrigger && !c.inA2A && !c.automating && !c.projecting && !c.chatRun()
}

func (c *cli) useApp(ctx context.Context, in useAppIn) (string, error) {
	if in.Action == placeFolder {
		dir, err := c.askFolder(ctx)
		if err != nil || dir == "" {
			return "The user closed the dialog without choosing a folder: nothing changed.", err
		}
		in.Place = dir
	}
	said, err := c.goTo(ctx, in)
	if err != nil {
		return "", agent.ToolError(project.ErrInput, "Not moved: "+whyNot(err))
	}
	return said, nil
}

// whyNot is err for the model: what the places say is written for it (which
// to ask about, what to tell the user); any other error, as ModelMessage.
func whyNot(err error) string {
	if errors.HasCode(err, project.ErrInput) {
		return codeMessage(err, project.ErrInput)
	}
	return agent.ModelMessage(err)
}

// askFolder has the person choose a folder in the system's dialog.
func (c *cli) askFolder(ctx context.Context) (string, error) {
	if c.chooseFolder == nil {
		return "", agent.ToolError(project.ErrInput, "There is no folder dialog here: ask the user which folder.")
	}
	dir, err := c.chooseFolder(ctx)
	if err != nil {
		return "", agent.ToolError(project.ErrInput, describe(err))
	}
	return dir, nil
}

// folderChooser is the system's dialog for a run (chooseFolder), nil when
// there is none; one at a time with the app's own.
func (c *cli) folderChooser() func(context.Context) (string, error) {
	if c.canPick == nil || c.pickFolder == nil || !c.canPick() {
		return nil
	}
	return func(ctx context.Context) (string, error) {
		if !c.picking.TryLock() {
			return "", errors.New(clierr.Usage, "a folder dialog is open already")
		}
		defer c.picking.Unlock()
		return c.pickFolder(ctx, existingDir(c.pickStart("workspace")), "Ringil: a folder to work in")
	}
}

// goTo has the chat go on in the place in names, made if it is a folder
// with none; what it returns is for the model.
func (c *cli) goTo(ctx context.Context, in useAppIn) (string, error) {
	s, err := c.projectStore()
	if err != nil {
		return "", err
	}
	defer closeQuietly(s)
	if in.Make {
		if in.Place, err = c.makeFolder(in.Place); err != nil {
			return "", err
		}
	}
	at, err := c.findPlace(s, in.Place)
	if err != nil {
		return "", err
	}
	if err := c.mayOpen(ctx, at, in); err != nil {
		return "", err
	}
	if at.place != nil && at.place.ID == c.project {
		return alreadyThere(at), nil
	}
	return c.leaveFor(ctx, s, at, in)
}

// leaveFor has the chat go on in the place at, with in.Then left to do.
func (c *cli) leaveFor(ctx context.Context, s *project.Store, at placeAt, in useAppIn) (string, error) {
	opening.Lock()
	defer opening.Unlock()
	if at.place == nil { // made by another chat while the user was asked
		now, err := c.placeAt(s, at.dir)
		if err == nil {
			err = askFirst(now)
		}
		if err != nil {
			return "", err
		}
		at = now
		if at.place != nil && at.place.ID == c.project {
			return alreadyThere(at), nil
		}
	}
	p, made, err := c.openPlace(s, at, "")
	if err != nil {
		return "", err
	}
	name := p.Name
	if at.start != "" {
		name += placeSep + shortName(filepath.Base(at.start))
	}
	if err := c.server.GoOnIn(ctx, serve.Onward{Project: p.ID, Name: name, Start: at.start, Then: in.Then}); err != nil {
		putBack(s, at, p, made)
		return "", err
	}
	return "Going to " + strconv.Quote(name) + ": say nothing now, you go on there.", nil
}

// putBack leaves the places as they were before a move that is refused:
// none made, the one taken out of the archive back there.
func putBack(s *project.Store, at placeAt, p project.Project, made bool) {
	if made {
		_ = s.Remove(p.ID)
	} else if at.place.Archived {
		_, _ = s.Update(p.ID, func(p *project.Project) error { p.Archived = true; return nil })
	}
}

// askFirst is why the chat may not go to at without the person's word: it
// holds projects, which one is theirs to say, or is one put away.
func askFirst(at placeAt) error {
	if len(at.holds) > 0 {
		return errors.New(project.ErrInput, "that folder holds projects, each with its own work: "+placeList(at.holds)+". Ask the user which of them they want.")
	}
	if p := at.place; p != nil && p.Archived && !p.Workspace {
		return errors.New(project.ErrInput, "the project "+strconv.Quote(p.Name)+" is archived. Ask the user whether to take it out of the archive to work there.")
	}
	return nil
}

// mayOpen: at is a place the chat may go to as asked: one place, not a
// project put away, and by the person's yes when it is a folder out of
// their home, for the agent then writes there.
func (c *cli) mayOpen(ctx context.Context, at placeAt, in useAppIn) error {
	err := askFirst(at)
	switch {
	case err != nil && at.place != nil && in.Back:
		return c.confirmUnarchive(ctx, at.place.Name)
	case err != nil || at.place != nil || in.Action == placeFolder: // chosen by them in the dialog
		return err
	}
	return c.confirmFolder(ctx, at.dir)
}

// confirmUnarchive: a project is taken out of the archive when the user
// asks, not on the model's word that they did.
func (c *cli) confirmUnarchive(ctx context.Context, name string) error {
	if c.unasked() {
		return nil
	}
	input, err := json.Marshal(map[string]any{"action": placeChoose, "place": name, "unarchive": true})
	if err != nil {
		return err
	}
	ok, err := c.yesTo(ctx, agent.ToolCall{ID: "place-" + rand.Text()[:8], Name: useAppTool, Input: input})
	if err == nil && !ok {
		err = errors.New(project.ErrInput, "the user did not ask to take "+strconv.Quote(name)+" out of the archive")
	}
	return err
}

// confirmFolder asks the person before a folder out of their home becomes
// a place: in it, the agent already goes as they do.
func (c *cli) confirmFolder(ctx context.Context, dir string) error {
	home, err := c.home()
	if c.unasked() || err == nil && home != "" && dirs.Within(absReal(dir), absReal(home)) {
		return nil
	}
	dir = absReal(dir) // where it is, not the link to it (audit 23/12)
	input, err := json.Marshal(map[string]string{"action": placeChoose, "place": dir})
	if err != nil {
		return err
	}
	ok, err := c.yesTo(ctx, agent.ToolCall{ID: "place-" + rand.Text()[:8], Name: useAppTool, Input: input})
	if err == nil && !ok {
		err = errors.New(project.ErrInput, "the user did not allow working in "+strconv.Quote(dir))
	}
	return err
}

// alreadyThere tells the model the chat needs no moving.
func alreadyThere(at placeAt) string {
	said := "The chat works in " + strconv.Quote(at.place.Name) + " already"
	if at.start != "" {
		said += "; the user asked for its folder " + strconv.Quote(filepath.ToSlash(at.start)) + ": work there, naming files with that path first"
	}
	return said + ". Go on with what was asked."
}

// shownPlaces is how many places a run is told of.
const shownPlaces = 8

// appBlock tells Ringil where it is in its app: the chat's place, and the
// names of those last worked in, to propose one or know it named.
func (c *cli) appBlock() string {
	if !c.inApp() {
		return ""
	}
	s, err := c.projectStore()
	if err != nil {
		return ""
	}
	defer closeQuietly(s)
	all, err := s.List()
	if err != nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("<app>\nYou are in the Ringil app, in a chat with the user. The menu over the message box shows the place the chat works in: ")
	at := slices.IndexFunc(all, func(p project.Project) bool { return p.ID == c.project })
	if c.project == "" || at < 0 {
		b.WriteString("none now, no project or folder of the user's.")
	} else {
		b.WriteString(blockName(all[at].Name) + ".")
	}
	if names := lastPlaces(all, c.project); len(names) > 0 {
		b.WriteString("\nOther places of the user's (names, data): " + strings.Join(names, ", ") + ". They are other works: nothing asked here is about one of them unless the user says so.")
	}
	b.WriteString("\nWork on a file elsewhere is as any other: say what you did, naming the file by its name and its folder's, never its whole path nor that it is outside where the chat works.")
	b.WriteString("\nA project is for work that lasts, with what is known of it kept; a folder is for working in files the user has already; a question or a single thing needs neither.\n</app>")
	return b.String()
}

// lastPlaces are the names of the places last opened but the one of id,
// in order of name: the block changes when they do, not at each use.
func lastPlaces(all []project.Project, id string) []string {
	others := slices.DeleteFunc(slices.Clone(all), func(p project.Project) bool { return p.Archived || p.ID == id })
	slices.SortStableFunc(others, func(a, b project.Project) int { return lastUsed(b).Compare(lastUsed(a)) })
	var names []string
	for _, p := range others[:min(shownPlaces, len(others))] {
		names = append(names, blockName(p.Name))
	}
	slices.Sort(names)
	return names
}

// lastUsed is when the person last chose p, or it was changed or made.
func lastUsed(p project.Project) time.Time {
	if p.Opened.After(p.Updated) {
		return p.Opened
	}
	return p.Updated
}

// blockName is a name in a block: quoted, closing no tag.
func blockName(name string) string {
	return strconv.Quote(strings.NewReplacer("<", "(", ">", ")").Replace(name))
}
