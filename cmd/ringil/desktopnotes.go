// desktopnotes.go: what the desktop app tells with the system's own
// notifications, when its window is not the one in front
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	stderrors "errors"
	"net/url"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// desktopNote is one notification: Kind says what in the person's
// language, about Name (a chat's title, an automation's); a click opens
// Path, the app's page. A note with the ID of one still shown replaces it.
type desktopNote struct {
	ID, Kind, Name, Path string
}

// The notes' kinds.
const (
	noteDone             = "done"              // a chat's run ended
	noteFailed           = "failed"            // a chat's run failed
	noteWaiting          = "waiting"           // a call waits for the person's ok
	noteAutomation       = "automation"        // an automation ran
	noteAutomationFailed = "automation_failed" // an automation failed
	noteRestart          = "restart"           // a change is in force from the next start
)

// desktopNotifier shows notes, and takes one away by its ID when it is
// told no more (a call decided): the desktop app's window sets one,
// which tells them only while the window is not in front (where the
// person sees the app already).
type desktopNotifier interface {
	note(desktopNote)
	drop(id string)
}

// tellDesktop shows n where there is a desktop app; nowhere else.
func (c *cli) tellDesktop(n desktopNote) {
	if c.desktopNotes != nil {
		c.desktopNotes.note(n)
	}
}

// runNotice is serve's Config.Notice: a chat that ended (cancelled is
// the person's own doing; a compaction answers nothing), and a call that
// waits, a chat's, an automation's, a workflow's, until it is decided. An automation's end is told by automationNote, with its
// name.
func (c *cli) runNotice(store agent.Store) func(serve.RunNotice) {
	return func(n serve.RunNotice) {
		if c.desktopNotes == nil {
			return
		}
		note := desktopNote{ID: "run-" + n.Run, Path: "/automations"}
		if n.Approval != "" {
			note.ID += "-" + n.Approval
		}
		if n.Decided { // nothing waits now
			c.desktopNotes.drop(note.ID)
			return
		}
		if note.Kind = runNoteKind(n); note.Kind == "" {
			return
		}
		switch {
		case automated(n):
		case n.Conversation != "":
			note.Path = "/chat/" + url.PathEscape(n.Conversation)
			note.Name = chatTitle(store, n.Conversation)
		default: // a step of a workflow the app runs
			note.Path = "/workflows"
		}
		c.tellDesktop(note)
	}
}

// automated: an automation's run; another agent's (A2A) is a chat.
func automated(n serve.RunNotice) bool {
	return n.Source != "" && n.Source != serve.SourceA2A
}

// runNoteKind is what n tells, "" nothing: a call waits, a chat's run
// ended. An automation's end is told by automationNote.
func runNoteKind(n serve.RunNotice) string {
	switch {
	case n.State == serve.Waiting:
		return noteWaiting
	case automated(n) || n.Conversation == "" || n.Compaction:
		return ""
	case n.State == serve.Completed:
		return noteDone
	case n.State == serve.Failed:
		return noteFailed
	}
	return ""
}

// chatTitle is the title of the chat id, "" when it has none yet.
func chatTitle(store agent.Store, id string) string {
	if store == nil {
		return ""
	}
	list, err := store.List(context.Background())
	if err != nil {
		return ""
	}
	for _, s := range list {
		if strings.EqualFold(s.ID, id) {
			return s.Title
		}
	}
	return ""
}

// automationNote tells how the automation name went: err nil, it ran;
// serve stopping (cancelled) is nothing to tell.
func (c *cli) automationNote(name string, err error) {
	if stderrors.Is(err, context.Canceled) {
		return
	}
	note := desktopNote{ID: "automation-" + name, Kind: noteAutomation, Name: name, Path: "/automations"}
	if err != nil {
		note.Kind = noteAutomationFailed
	}
	c.tellDesktop(note)
}

// restartNote tells that why (restartFor) needs a restart, once for the
// same changes.
func (c *cli) restartNote(why string) {
	c.restartTold.Lock()
	told := why == "" || why == c.restartTold.why
	c.restartTold.why = why
	c.restartTold.Unlock()
	if !told {
		c.tellDesktop(desktopNote{ID: noteRestart, Kind: noteRestart, Path: "/settings"})
	}
}

// noteWords are a note's title and text in lang ("it", else English).
func noteWords(lang string, n desktopNote) (title, body string) {
	words := noteText["en"]
	if w, ok := noteText[lang]; ok {
		words = w
	}
	title = n.Name
	switch {
	case title != "":
	case n.Kind == noteDone || n.Kind == noteFailed:
		title = words["newChat"]
	default:
		title = "Ringil"
	}
	return title, words[n.Kind]
}

var noteText = map[string]map[string]string{
	"it": {
		noteDone:             "Ringil ha finito.",
		noteFailed:           "Ringil si è fermato per un errore.",
		noteWaiting:          "Ringil aspetta il tuo ok per continuare.",
		noteAutomation:       "Automazione eseguita.",
		noteAutomationFailed: "Automazione non riuscita.",
		noteRestart:          "Una modifica alle impostazioni vale dal prossimo riavvio.",
		"newChat":            "Nuova chat",
	},
	"en": {
		noteDone:             "Ringil is done.",
		noteFailed:           "Ringil stopped on an error.",
		noteWaiting:          "Ringil needs your OK to go on.",
		noteAutomation:       "The automation ran.",
		noteAutomationFailed: "The automation failed.",
		noteRestart:          "A settings change takes effect at the next restart.",
		"newChat":            "New chat",
	},
}
