// start.go: the agent proposes a project, the user says yes
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package project

import (
	"context"

	agent "github.com/agilira/ringil-agent-sdk"
)

// StartToolName is the tool that makes a project of the work at hand.
const StartToolName = "start_project"

// StartOptions configure StartTool.
type StartOptions struct {
	// Started hears of the project made: the host moves the conversation
	// into it, and writes its wiki and first cards from its brief.
	Started func(Project)
	// Folder makes the project's folder, before the project is made: its
	// path, and what takes it back when the project is not made. Nil, the
	// project has none.
	Folder func(name string) (dir string, undo func(), err error)
}

type startIn struct {
	Name  string `json:"name" desc:"The project's name"`
	Brief string `json:"brief" desc:"What it is for, for whom, the tone, what done means, and the work it holds: its wiki and first cards are written from it"`
}

// StartTool lets the agent make a project of the work at hand, when it
// has grown into several steps, sessions or agents. It is destructive: an
// approval shows the project (name, brief) before it is made, so that
// nothing becomes a project without the user's yes.
func (s *Store) StartTool(opts StartOptions) agent.Tool {
	return agent.NewTool(StartToolName, "Make a project of the work at hand: a folder with a wiki and cards that several agents and people share in turn. "+
		"Most tasks are not projects: propose one in words only when the work grows into several steps, sessions or agents, "+
		"and call this once the user agrees (they see it all before it is made). This conversation then belongs to it.",
		func(_ context.Context, in startIn) (string, error) {
			if err := (Project{ID: "p0", Name: in.Name, Brief: in.Brief}).Check(); err != nil {
				return "", agent.ToolError(ErrInput, "Not made: "+agent.ModelMessage(err))
			}
			p, err := s.start(opts, in)
			if err != nil {
				return "", agent.ToolError(ErrInput, "Not made: "+agent.ModelMessage(err))
			}
			if opts.Started != nil {
				opts.Started(p)
			}
			return "Project " + quote(p.Name) + " made (" + p.ID + "); this conversation belongs to it from the next message. " +
				"Its wiki and first cards are being written from the brief.", nil
		}, agent.Destructive())
}

// start makes the project, in a folder of its own when opts.Folder makes
// one; the folder is taken back when the project is not made.
func (s *Store) start(opts StartOptions, in startIn) (Project, error) {
	p := Project{Name: in.Name, Brief: in.Brief}
	undo := func() {}
	if opts.Folder != nil {
		dir, back, err := opts.Folder(in.Name)
		if err != nil {
			return Project{}, err
		}
		p.Folder, p.Made = dir, true
		if back != nil {
			undo = back
		}
	}
	made, err := s.Create(p)
	if err != nil {
		undo()
	}
	return made, err
}
