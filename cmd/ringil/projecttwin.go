// projecttwin.go: a project asked for that is there already
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/project"
)

// projectTwin is the form that finds the project of the same thing.
type projectTwin struct {
	Number int `json:"number" desc:"The number of the project that is of the same thing as the one asked for: the same activity, event or person; 0 when none is"`
}

// projectTwinAsk is the form of the question about it.
type projectTwinAsk struct {
	Ask string `json:"ask" desc:"One short line: they have that project already, by its name, and whether to go there or make a new one" min:"1" max:"300"`
}

// projectTwinSaid is the form of what they answered.
type projectTwinSaid struct {
	Choice string `json:"choice" desc:"What the user's last message says: to go to the project there is, to make a new one, or something else" enum:"go,new,else"`
}

// maxTwins bounds the projects looked at, those last used.
const maxTwins = 12

// twins are the projects whose name shares a word with name, the last used
// first.
func (c *cli) twins(name string) []project.Project {
	words := longWords(name)
	s, err := c.projectStore()
	if err != nil {
		return nil
	}
	defer closeQuietly(s)
	all, err := s.List()
	if err != nil {
		return nil
	}
	all = slices.DeleteFunc(all, func(p project.Project) bool {
		return p.Workspace || p.Archived || !sameName(p.Name, name) && !slices.ContainsFunc(longWords(p.Name), func(w string) bool { return slices.Contains(words, w) })
	})
	slices.SortStableFunc(all, func(a, b project.Project) int { return lastUsed(b).Compare(lastUsed(a)) })
	return all[:min(len(all), maxTwins)]
}

// longWords are the words of a name that may tell its subject.
func longWords(name string) []string {
	return slices.DeleteFunc(nameWords(name), func(w string) bool { return utf8.RuneCountInString(w) < 4 })
}

// sameName: the names say the same: they are one, however short; or all the words of one, two at least or
// all there are in both, are in the other. A model asked said they were not
// the same thing (tried 24/12).
func sameName(a, b string) bool {
	if one := bareName(a); one != "" && one == bareName(b) {
		return true
	}
	few, many := longWords(a), longWords(b)
	if len(few) > len(many) {
		few, many = many, few
	}
	if len(few) == 0 || len(few) == 1 && len(many) > 1 {
		return false
	}
	return !slices.ContainsFunc(few, func(w string) bool { return !slices.Contains(many, w) })
}

// bareName is a name with no accents, capitals or marks; one of marks alone,
// itself.
func bareName(s string) string {
	return cmp.Or(strings.Join(splitWords(unaccented(s)), " "), strings.TrimSpace(s))
}

// twin asks whether to go to the project there is of the same thing; nil
// when there is none.
func (r railed) twin(f *forms, s projectSheet) (*agent.Response, error) {
	all := r.c.twins(s.Name)
	at := slices.IndexFunc(all, func(p project.Project) bool { return sameName(p.Name, s.Name) })
	if at < 0 && len(all) > 0 {
		var err error
		if at, err = whichTwin(f, s, all); err != nil {
			return nil, err
		}
	}
	if at < 0 {
		return nil, nil
	}
	p := all[at]
	t, err := fill[projectTwinAsk](f, twinAskForm, "The user asked for a new project, and has one of the same thing already, "+strconv.Quote(p.Name)+". Nothing is made yet: ask them.")
	if err != nil {
		return nil, err
	}
	return f.say(onLine(t.Ask)), r.c.setStep(projectSteps{Step: stepTwin, ID: p.ID, Name: p.Name, Then: s.Then})
}

// whichTwin is the place in all of the project of the same thing, -1 for
// none.
func whichTwin(f *forms, s projectSheet, all []project.Project) (int, error) {
	var b strings.Builder
	for i, p := range all {
		b.WriteString("\n" + strconv.Itoa(i+1) + ". " + strconv.Quote(p.Name) + ": " + strconv.Quote(truncateRunes(p.Brief, 300)))
	}
	t, err := fill[projectTwin](f, twinForm, "The user asked for a new project, "+strconv.Quote(s.Name)+": "+strconv.Quote(s.Brief)+"\nThey have these projects:"+b.String()+"\nIs one of them of the same thing?")
	if err != nil || t.Number < 1 || t.Number > len(all) {
		return -1, err
	}
	return t.Number - 1, nil
}

// twinAnswered goes to the project there is, or makes the new one.
func (r railed) twinAnswered(f *forms, st projectSteps) (*agent.Response, error) {
	a, err := fill[projectTwinSaid](f, twinSaidForm, "The user was asked whether to go to their project "+strconv.Quote(st.Name)+" or to make a new one. What did they say?")
	if err != nil {
		return nil, err
	}
	switch a.Choice {
	case "new":
		return r.sheet(f, projectSteps{}, true)
	case "go":
		if !r.c.projectThere(st.ID) { // deleted while they were asked
			return r.sheet(f, projectSteps{}, true)
		}
		return f.call(useAppTool, useAppIn{Action: placeChoose, Place: st.ID, Then: st.Then}), r.c.setStep(projectSteps{})
	}
	return nil, r.c.setStep(projectSteps{})
}

// projectThere: the project of id is still there.
func (c *cli) projectThere(id string) bool {
	return slices.ContainsFunc(c.allProjects(), func(p project.Project) bool { return p.ID == id })
}
