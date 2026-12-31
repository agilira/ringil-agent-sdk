// telling.go: what Ringil's tools say here beside their descriptions
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"slices"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/redact"
)

// writeTold is how files are written for the user; @@ is which images
// there are for them (toldOf).
const writeTold = " Create, replace or delete a file only if the user asked for it or the work needs it. To change a file, edit it. Do not make a copy with another name. Write finished content without placeholders. Leave out missing information, or ask for it if it matters. Keep a page, an email or a document with images in one folder, and copy its images into that folder.@@ Do not use remote images, stock pictures or empty boxes. Do not add parts that the user's email program adds, such as the unsubscribe link."

// shownTold is said of the files a run makes in the app, which are shown
// under its reply, each in a box that opens it (11/12: the replies linked
// them as on a web page).
const shownTold = " The user sees each file under your reply and can open it from there. Do not link it, and do not tell the user to open or download it. Give each file a title that says what it is, in the user's language."

// commandsTold is on installing programs (24/12).
const commandsTold = " If the user asks for a program, install it. Use the system's installer with unsandboxed. Use one command that first checks whether the program is already installed. On Linux use pkexec, not sudo. The app asks the user for approval, and the system asks for the password. Do not ask the user for the password. If you cannot install the program, tell the user where to get it."

// marksTold is said once, with the first message a key was hidden in: the
// system stays the same for the whole chat, and so does the providers'
// cache of it (24/12: added to the system, it changed it mid-chat).
const marksTold = "[hidden-key:...] replaces a key or a password that is hidden from you. When you edit a file, keep the mark unchanged. Do not search for the value and do not ask the user for it. In your reply, call it \"the key\" or \"the password\"."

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
	own.Messages = marksSaid(req.Messages)
	return p.Provider.Generate(ctx, &own, sink)
}

func (c *cli) toldOf(tool string) string {
	switch {
	case tool == "bash":
		return commandsTold
	case (tool == "write_sheet" || tool == "edit_pdf") && c.shared:
		return shownTold
	case tool != "write_file":
		return ""
	}
	images := " Use images the user has."
	if c.pictures {
		images = " Use images the user has or images you generate."
	}
	told := strings.Replace(writeTold, "@@", images, 1)
	if c.shared {
		told += shownTold
	}
	return told
}

// marksSaid is messages with marksTold after the first that holds a mark,
// in a copy: the chat kept has none of it.
func marksSaid(messages []agent.Message) []agent.Message {
	at := slices.IndexFunc(messages, func(m agent.Message) bool { return m.Role != agent.RoleAssistant && holdsMark(m) })
	if at < 0 {
		return messages
	}
	out := slices.Clone(messages)
	m := &out[at]
	if m.Result != nil {
		result := *m.Result
		result.Content += "\n\n" + marksTold
		m.Result = &result
		return out
	}
	m.Parts = append(slices.Clone(m.Parts), agent.Part{Type: agent.PartText, Text: "\n\n" + marksTold})
	return out
}

func holdsMark(m agent.Message) bool {
	return m.Result != nil && redact.HasMark(m.Result.Content) ||
		slices.ContainsFunc(m.Parts, func(p agent.Part) bool { return redact.HasMark(p.Text) })
}
