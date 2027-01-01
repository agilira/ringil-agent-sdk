// tools.go: tools offered by default, harmless by construction
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"math"
	"slices"
	"strconv"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
)

// clock is replaced in tests.
var clock = time.Now

type nowIn struct {
	Zone string `json:"zone,omitempty" desc:"IANA time zone, e.g. Europe/Rome; default: local"`
}

type calcIn struct {
	A  float64 `json:"a"`
	Op string  `json:"op" enum:"+,-,*,/" desc:"Operation"`
	B  float64 `json:"b"`
}

// coreTools are sent whole with every request, as Claude Code keeps its
// own loaded: files, the shell, search, the web, the workers, the task
// list, memory, artifacts and skills. The others (automations, skills' making,
// MCP servers, workflows, notes, ...) are listed by a line and loaded
// with tool_search when needed: their schemas, sent each time, drowned
// the instructions of a mid-sized model (02/12).
var coreTools = []string{
	"read_file", "write_file", "edit_file", "write_sheet", "edit_sheet", "edit_pdf", editImagesTool, organizeTool, "glob", "grep", "list_directory", "read_document",
	openTerminalTool, runPythonTool, "bash", "bash_output", "bash_kill", // but the first, once open (lastResort)
	"explore", "general", "todo_write",
	"remember", "recall", "forget", startWorkTool, "add_artifact", // forget too: found through tool_search it cost a step and a row (05/12)
	"load_skill", "read_skill_file", "run_skill_script",
	"notes", planTool, // plan mode writes and presents its plan there, and the mode changes mid-chat
	"web_search",      // when a search provider has a key; found through tool_search, it cost a step (03/12)
	generateImageTool, // when a model makes images: a creative suite's everyday work (06/12)
	useAppTool,        // "let's work in X" is said in any chat; searched for, the agent would only read the folder (23/12)
	createProjectTool, // "let's make a project": said in any chat (24/12)
	startProject,      // the workflow's own, hidden from the model (railed)
	detailsTool,       // "pin this", "tag that photo": said in any chat (24/12)
	viewMediaTool,     // when the models see pictures: looking at them is that work too (21/12)
	pickFontsTool,     // a page's typefaces, before it is written: searched for, they would be remembered instead (27/12)
	tryPageTool,       // where pages are drawn: an app made is tried before it is said done (27/12)
}

// core are the tools sent whole for this run: coreTools, and the one a
// /automate run is told to call, with its parameters (audit
// 02/12: a light entry left the model guessing them).
func (c *cli) core() []string {
	out := slices.Clone(coreTools)
	if c.automating {
		out = append(out, "create_trigger", "create_skill")
	}
	return out
}

// builtinTools are read-only and touch nothing outside the process: enough
// to see the loop work without granting the model anything.

func builtinTools() (agent.Registry, error) {
	return agent.NewRegistry(
		agent.NewTool("now", "Current date and time", now, agent.ReadOnly()),
		agent.NewTool("calculate", "Apply one arithmetic operation to two numbers", calculate, agent.ReadOnly()),
	)
}

func now(_ context.Context, in nowIn) (string, error) {
	loc := time.Local
	if in.Zone != "" {
		var err error
		if loc, err = time.LoadLocation(in.Zone); err != nil {
			return "", agent.ToolError("UNKNOWN_ZONE", "Unknown time zone; use an IANA name such as Europe/Rome.")
		}
	}
	return clock().In(loc).Format("Monday 2 January 2006, 15:04:05 MST"), nil
}

func calculate(_ context.Context, in calcIn) (string, error) {
	var r float64
	switch in.Op {
	case "+":
		r = in.A + in.B
	case "-":
		r = in.A - in.B
	case "*":
		r = in.A * in.B
	case "/":
		if in.B == 0 {
			return "", agent.ToolError("DIVISION_BY_ZERO", "Division by zero.")
		}
		r = in.A / in.B
	}
	if math.IsInf(r, 0) || math.IsNaN(r) {
		return "", agent.ToolError("OVERFLOW", "The result is not a finite number.")
	}
	return strconv.FormatFloat(r, 'g', -1, 64), nil
}
