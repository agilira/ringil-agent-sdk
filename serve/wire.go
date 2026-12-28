// wire.go: events as the API sends them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"encoding/json"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
)

// wireEvent is one event of a run on the API. ID numbers the run's
// events for resuming a stream (Last-Event-ID). Agent events keep their
// kind and carry their content: the API's caller owns the run. The
// server's own kinds are "approval", "approval_decided", "artifact" (a
// new version of one, its description), "moved" (the chat went on in
// another place, GoOnIn) and "run_end".
type wireEvent struct {
	ID     int       `json:"id"`
	Kind   string    `json:"kind"`
	Run    string    `json:"run,omitzero"`
	Seq    int       `json:"seq,omitzero"`
	Time   time.Time `json:"time,omitzero"`
	Parent string    `json:"parent,omitzero"`
	Worker string    `json:"worker,omitzero"`
	Task   int       `json:"task,omitzero"`
	// ParentCall: the parent's call (delegate) that started this worker
	ParentCall string           `json:"parent_call,omitzero"`
	MS         int64            `json:"ms,omitzero"`
	Text       string           `json:"text,omitzero"`
	Call       *wireCall        `json:"call,omitzero"`
	Output     *wireOutput      `json:"output,omitzero"`
	Error      *ErrorInfo       `json:"error,omitzero"`
	Usage      agent.Usage      `json:"usage,omitzero"`
	Stop       agent.StopReason `json:"stop,omitzero"`
	// Model is the model that answered (a model event: the router's
	// choice), Provider where it runs, Switched the models left on the
	// way, and why.
	Model    string              `json:"model,omitzero"`
	Provider string              `json:"provider,omitzero"`
	Switched []agent.ModelSwitch `json:"switched,omitzero"`
	// Searches are the web searches the model ran by itself (a model
	// event).
	Searches []wireSearch `json:"searches,omitzero"`
	// Calls are those the model asked for at once (a model event), when more
	// than one: some wait for others, and start later.
	Calls []wireCall `json:"calls,omitzero"`
	// Recalled are the memories added to the run's context (a recalled
	// event).
	Recalled []wireMemory       `json:"recalled,omitzero"`
	Turns    int                `json:"turns,omitzero"`
	State    string             `json:"state,omitzero"`
	Approval *Approval          `json:"approval,omitzero"`
	Decision *Decision          `json:"decision,omitzero"`
	Artifact *artifact.Artifact `json:"artifact,omitzero"`
	// Moved is where the chat is now and what went with it (a moved
	// event).
	Moved *ConversationMoved `json:"moved,omitzero"`
}

type wireCall struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input,omitzero"`
}

// wireSearch is a web search the model ran by itself: what it searched
// and the pages found.
type wireSearch struct {
	Query string       `json:"query"`
	Found []agent.Page `json:"found,omitzero"`
	// Widget is the search's own rendering, to show as it is under the
	// answer (Google's Search Suggestions).
	Widget string `json:"widget,omitzero"`
}

func wireSearches(parts []agent.Part) []wireSearch {
	var out []wireSearch
	for _, p := range parts {
		if p.Type == agent.PartSearch {
			out = append(out, wireSearch{Query: p.Text, Found: p.Found, Widget: p.Widget()})
		}
	}
	return out
}

// wireMemory is a memory recalled for a turn: its ID, its text and whose
// it is, a project's or the person's (agent.MemoryRecord).
type wireMemory struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	Project string `json:"project,omitzero"`
	Always  bool   `json:"always,omitzero"`
}

func wireMemories(recs []agent.MemoryRecord) []wireMemory {
	var out []wireMemory
	for _, r := range recs {
		out = append(out, wireMemory{ID: r.ID, Text: r.Content, Project: r.Project, Always: r.Always})
	}
	return out
}

type wireOutput struct {
	Content string `json:"content"`
	IsError bool   `json:"is_error,omitzero"`
}

// maxWaitingInput bounds the input of a call told before it starts: a
// file's text would go twice, and take the log's room.
const maxWaitingInput = 8 << 10

func wire(ev agent.Event) wireEvent {
	w := wireEvent{Kind: string(ev.Kind), Run: ev.Run, Seq: ev.Seq, Time: ev.Time, Parent: ev.Parent,
		Worker: ev.Worker, Task: ev.Task, ParentCall: ev.ParentCall, MS: ev.Duration.Milliseconds(), Text: ev.Text, Usage: ev.Usage, Stop: ev.Stop, Model: ev.Model,
		Provider: ev.Provider, Switched: ev.Switched, Searches: wireSearches(ev.Searches), Recalled: wireMemories(ev.Memories)}
	if ev.Call != nil {
		w.Call = &wireCall{ID: ev.Call.ID, Name: ev.Call.Name, Input: safeJSON(ev.Call.Input)}
	}
	if len(ev.Calls) > 1 {
		for _, c := range ev.Calls {
			said := wireCall{ID: c.ID, Name: c.Name}
			if len(c.Input) <= maxWaitingInput {
				said.Input = safeJSON(c.Input)
			}
			w.Calls = append(w.Calls, said)
		}
	}
	if ev.Output != nil {
		w.Output = &wireOutput{Content: ev.Output.Content, IsError: ev.Output.IsError}
	}
	if ev.Err != nil {
		w.Error = errorInfo(ev.Err)
	}
	if ev.Kind == agent.EventDone && ev.Result != nil {
		w.Text, w.Turns, w.Usage = ev.Result.Text, ev.Result.Turns, ev.Result.Usage
	}
	return w
}
