// event.go: what a running agent reports
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import "time"

// Observer receives every event of a run, in order, whether the caller
// uses Run or Stream: for logging, metrics, tracing, a UI. It is called
// synchronously, before the event reaches the stream, so it must be quick
// and must not keep the Event's pointers past the call.
//
// The order holds within one run. One observer given to several runs at
// once (concurrent conversations, delegated workers running in parallel
// or in the background) is called from several goroutines: it must be
// safe for concurrent use, and tell runs apart by Event.Run. An observer
// that panics is recovered and given no more events of that run.
//
// Every run ends, for observers, with EventDone or EventFailed: also one
// whose reader stopped early (ErrAgentStopped) or whose loop panicked
// (ErrAgentPanic, then the panic goes on), so that counts of runs going
// on stay right.
type Observer func(Event)

// EventKind identifies an [Event].
type EventKind string

// Event kinds, in the order they occur within a turn.
const (
	// EventStarted opens every run: Run is its ID.
	EventStarted EventKind = "started"
	// EventRecovered reports a call of an interrupted earlier run that was
	// answered as interrupted, not executed again.
	EventRecovered EventKind = "recovered"
	// EventText carries a streamed text delta.
	EventText EventKind = "text"
	// EventRecalled reports the memories added to this run's context;
	// Text says how many, Err is set when the memory could not be read.
	EventRecalled EventKind = "recalled"
	// EventContext reports that Config.Context failed (Err); the run goes
	// on without that context.
	EventContext EventKind = "context"
	// EventCompacted precedes a model call that was sent a shortened view
	// of the conversation; Text says what was left out, Usage what a
	// summary cost.
	EventCompacted EventKind = "compacted"
	// EventModel follows every model call, with its usage, and the web
	// searches the model ran by itself in it (Searches).
	EventModel EventKind = "model"
	// EventToolWriting says what call the model is writing: Call has its
	// tool, and once more, when written, the short texts its input begins
	// with (a file's path, before the file's text). The call may still not
	// come, or come under another ID.
	EventToolWriting EventKind = "tool_writing"
	// EventToolStart precedes a tool call.
	EventToolStart EventKind = "tool_start"
	// EventLoop reports a model repeating itself: Call is the call, Text
	// what was done ("repeated": it ran and brought nothing; "blocked"; "stopped").
	EventLoop EventKind = "loop"
	// EventToolEnd follows a tool call, with the result the model will see
	// and, if it failed, the full error for the host.
	EventToolEnd EventKind = "tool_end"
	// EventDone ends a successful run and carries its Result.
	EventDone EventKind = "done"
	// EventFailed ends a run that failed; Err is why. Stream yields it
	// together with the error.
	EventFailed EventKind = "failed"
)

// Event is one step of a run. Events carry content (text, tool input and
// results): they belong to the caller. Logging adapters must keep to the
// metadata (package eventlog does).
type Event struct {
	Kind EventKind
	// Run identifies the run; Seq numbers its events from 1, in the one
	// order every observer and the stream see; Time is when it happened.
	Run  string
	Seq  int
	Time time.Time
	// Duration is how long the model call (EventModel: from the request,
	// compaction of its view and a retry for an overlong context included,
	// to the end of the answer, streamed text included) or the tool call
	// (EventToolEnd) took.
	Duration time.Duration
	// Began is when the tool call began to run (EventToolEnd): after its
	// approval, and before the other calls of its batch were recorded.
	// Zero for a call that did not run.
	Began time.Time
	// Parent is the run whose tool started this one (a delegated task),
	// "" for a top-level run. Worker and Task are set on the events of a
	// delegated task (package delegate): which worker ran it, and the
	// task's number.
	Parent string
	// ParentCall is the call of Parent's tool that started this run: of
	// several calls running at once, the one this run belongs to.
	ParentCall string
	Worker     string
	Task       int
	// UnknownTool is set on the tool events of a call to a name the agent
	// does not have: the name is the model's invention.
	UnknownTool bool
	Text        string
	Call        *ToolCall
	// Output is the tool result the model will see, on EventToolEnd.
	Output *ToolResult
	// Err is the host-side error of a failed tool call. The model saw only
	// Output.Content.
	Err error
	// Usage is a model call's (EventModel, EventCompacted), or on
	// EventToolEnd the Cost the tool paid for itself (ToolSpent).
	Usage Usage
	Stop  StopReason
	// Searches are the web searches the model ran by itself, on
	// EventModel (PartSearch parts).
	Searches []Part
	// Calls are the calls the model asked for in its answer, on EventModel,
	// before the first starts: a host can show those still waiting.
	Calls []ToolCall
	// Result is set on EventDone.
	Result *Result
	// Model is the model that answered, on EventModel (the router's
	// choice, else its provider's ModelInfo.Name), Provider where it runs
	// when a router says, Switched the models left during the call. On
	// EventCompacted, the model that wrote the summary, when one did.
	Model    string
	Provider string
	Switched []ModelSwitch
	// Memories are the memories added to this run's context, on
	// EventRecalled: the recalled ones the conversation did not hold yet,
	// as the model sees them.
	Memories []MemoryRecord
}
