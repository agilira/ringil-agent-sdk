// telling.go: what Ringil's tools say here beside their descriptions
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"slices"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/redact"
)

// writeTold is how files are written for the user.
const writeTold = " Only a file the user asked for, or that the work they asked for needs, is created, replaced or deleted; to change one, edit it in place, never a copy under another name." +
	" What you write is finished, ready to use as it is: no placeholder; what is missing is left out, or asked when it matters, never stood in for." +
	" A page, an email or a document made of files is a folder of its own holding all it needs: the images at hand that fit copied in beside it and linked by paths inside that folder; an image you generate for it is real, never an empty box, a remote or a stock picture. What the program it goes into adds itself, an email's unsubscribe link, is left to it."

// shownTold is said of the files a run makes in the app, which are shown
// under its reply, each in a box that opens it (11/12: the replies linked
// them as on a web page).
const shownTold = " The user sees the files you make under your reply, each in a box that opens it: name one when it helps, never link it, nor say to open or download it. Give each a title: what it is, in their language, never the file's name."

// commandsTold is on installing programs (24/12).
const commandsTold = " A program the user asks for you do install: run the system's own installer outside the sandbox, in one command that also tells whether it is there already, so that they are asked once (on Linux with pkexec, never sudo): the app asks for their yes, and the system for their password, which they never give you. If it cannot be done so, say in a line where they get it."

// marksTold is said once a key was hidden in what the model reads.
const marksTold = "[hidden-key:...] stands for a key or password kept from you on purpose. Copy the mark as it is when you edit its file; never look for the value another way, nor ask the user to write it in the chat. In your reply call it \"the key\" or \"the password\", without the mark."

// telling is the model, told of each tool what Ringil adds to it, and of
// the hidden keys when there is one: a rule comes with what it is about,
// and not without it (Antonio, 24/12).
type telling struct {
	agent.Provider
	c *cli
}

func (p telling) Generate(ctx context.Context, req *agent.Request, sink agent.TextSink) (*agent.Response, error) {
	own := *req
	own.Tools = slices.Clone(req.Tools)
	for i := range own.Tools {
		own.Tools[i].Description += p.c.toldOf(own.Tools[i].Name)
	}
	if slices.ContainsFunc(req.Messages, holdsMark) {
		own.System += "\n\n" + marksTold
	}
	return p.Provider.Generate(ctx, &own, sink)
}

func (c *cli) toldOf(tool string) string {
	switch {
	case tool == "bash":
		return commandsTold
	case tool == "write_file" && c.shared:
		return writeTold + shownTold
	case tool == "write_file":
		return writeTold
	}
	return ""
}

func holdsMark(m agent.Message) bool {
	return m.Result != nil && redact.HasMark(m.Result.Content) ||
		slices.ContainsFunc(m.Parts, func(p agent.Part) bool { return redact.HasMark(p.Text) })
}
