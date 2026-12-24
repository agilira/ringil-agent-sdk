// newproject.go: a project made from its sheet (createproject.go)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/project"
	"github.com/agilira/ringil-agent-sdk/redact"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// projectToMake is a project as the app's own dialog makes it. Its fields
// are the tool's own, one under none: an object in it was filled in beside
// itself, and the context lost (tried 24/12).
type projectToMake struct {
	Name    string   `json:"name" desc:"Short, as the user would call it"`
	Brief   string   `json:"brief" desc:"The instructions every chat of it works by, in the user's language: what it is for, for whom, the tone, what done means, the work it holds. Only what the user said or agreed to: no name or fact taken from other projects"`
	Chat    string   `json:"chat" desc:"This chat's new title: what you will work on in it, two to six words, in the user's language; not that a project is made"`
	Icon    string   `json:"icon,omitempty" desc:"An icon's name that suits it, one lowercase word"`
	Color   string   `json:"color,omitempty" desc:"red, orange, amber, green, teal, blue, violet, pink"`
	Folder  string   `json:"folder,omitempty" desc:"Only a folder the user has already and named for it, as they said it; else it gets one of its own"`
	Library []string `json:"library,omitempty" desc:"For its context: the IDs of the library's works that belong in it"`
	Media   []string `json:"media,omitempty" desc:"For its context: the IDs of the media that belong in it"`
	Then    string   `json:"then,omitempty" desc:"Only when the user asked for something to be made in it too: that, whole, in your words. Empty when they only asked for the project"`
}

// startProject is the tool that makes a project, by the name it has in
// every run.
const startProject = project.StartToolName

// makeProject makes the project in asks for, by the request the app's
// button makes, and has the chat go on in it. A chat of another project
// stays there: its works are that one's.
func (c *cli) makeProject(ctx context.Context, in projectToMake) (madeProject, error) {
	if strings.TrimSpace(in.Name) == "" {
		return madeProject{}, errors.New(project.ErrInput, "a project needs its name")
	}
	if c.modeNow(ctx) == agent.ModePlan {
		return madeProject{}, errors.New(project.ErrInput, "in plan mode nothing is made: say in the plan what the project would be")
	}
	if redact.HasMark(saidJSON(in)) {
		return madeProject{}, errors.New(project.ErrInput, "a [hidden-key:...] in it only stands for a key: leave it out")
	}
	in.Name, in.Brief = seenText(in.Name), seenText(in.Brief)
	folder, err := c.folderForProject(ctx, in.Folder)
	if err != nil {
		return madeProject{}, err
	}
	p, err := c.postProject(ctx, in, folder)
	if err != nil {
		return madeProject{}, err
	}
	return c.enterNew(ctx, p, c.fillNew(ctx, p.ID, in), in)
}

// folderForProject is the folder the user named for a project, "" for
// none: one no project has, and by their yes when it is out of their home.
func (c *cli) folderForProject(ctx context.Context, said string) (string, error) {
	if said == "" {
		return "", nil
	}
	s, err := c.projectStore()
	if err != nil {
		return "", err
	}
	defer closeQuietly(s)
	at, err := c.findPlace(s, said)
	if err != nil {
		return "", err
	}
	of := at.projects()
	if p := at.place; p != nil && !p.Workspace {
		of = p.Name
	}
	if of != "" {
		return "", errors.New(project.ErrInput, "that folder is the project "+strconv.Quote(of)+"'s already: ask the user whether to go there instead")
	}
	return at.dir, c.confirmFolder(ctx, at.dir)
}

func (c *cli) postProject(ctx context.Context, n projectToMake, folder string) (project.Project, error) {
	var p project.Project
	body := map[string]string{"name": strings.TrimSpace(n.Name), "brief": n.Brief, "icon": cmp.Or(n.Icon, "lightbulb"), "color": n.Color}
	if folder != "" {
		body["folder"] = folder
	}
	return p, c.askApp(ctx, "POST", things["project"].at[:len(things["project"].at)-1], body, &p)
}

// startWikiOf has the project's wiki written from its description, as the
// dialog does: the project is there without it.
func (c *cli) startWikiOf(ctx context.Context, id string) {
	_ = c.askApp(ctx, "POST", things["project"].at+url.PathEscape(id)+"/wiki", nil, nil)
}

// fillNew puts in a project's context what in gives for it, each on its
// own. It returns what is there, for the agent to tell no
// other (24/12: it said pictures were in it, and none was).
func (c *cli) fillNew(ctx context.Context, id string, in projectToMake) string {
	var with []inThing
	for _, id := range in.Library {
		with = append(with, inThing{Library: id})
	}
	for _, id := range in.Media {
		with = append(with, inThing{Media: id})
	}
	put, why := 0, ""
	for _, x := range with {
		if err := c.changeContext(ctx, things["project"], id, detailSet{AddContext: []inThing{x}}); err != nil {
			why = whyNot(err)
			continue
		}
		put++
	}
	if len(with) == 0 {
		return ""
	}
	said := " Its context is empty."
	if put > 0 {
		said = " Things in its context: " + strconv.Itoa(put) + "."
	}
	if left := len(with) - put; left > 0 {
		said += " Not put there: " + strconv.Itoa(left) + " (" + why + "). Tell the user."
	}
	return said
}

// madeProject is what became of a project made: what the agent is told, and
// whether the chat stays where it was.
type madeProject struct {
	id, name, context, said string
	stays                   bool
}

// enterNew has the chat go on in p, just made, with a title of its own.
func (c *cli) enterNew(ctx context.Context, p project.Project, context string, in projectToMake) (madeProject, error) {
	made := madeProject{id: p.ID, name: p.Name, context: context, said: "The project " + strconv.Quote(p.Name) + " is made." + context}
	if c.project != "" && !c.inWorkspace {
		made.stays = true
		made.said += " This chat stays in its own project, with its works: tell the user the new one is in the sidebar, and ask whether to go there."
		return made, nil
	}
	if err := c.server.GoOnIn(ctx, serve.Onward{Project: p.ID, Name: p.Name, Then: in.Then}); err != nil {
		made.stays = true
		made.said += " This chat could not go there (" + whyNot(err) + "): tell the user it is in the sidebar."
		return made, nil
	}
	// named after what was asked first, "Creating a project" says nothing
	// of it (24/12, Antonio)
	_ = c.server.Retitle(ctx, c.runConversation, nameOr(in.Chat, p.Name))
	return made, nil
}
