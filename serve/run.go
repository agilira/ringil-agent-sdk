// run.go: one run of the API, its event log and its approvals
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"slices"
	"sort"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/delegate"
	"github.com/agilira/ringil-agent-sdk/fonts"
	"github.com/agilira/ringil-agent-sdk/redact"
)

// State is where a run is.
type State string

// Run states.
const (
	Running   State = "running"
	Waiting   State = "waiting" // a tool call waits for approval
	Completed State = "completed"
	Failed    State = "failed"
	Cancelled State = "cancelled"
)

// Snapshot describes a run.
type Snapshot struct {
	ID           string           `json:"id"`
	Profile      string           `json:"profile"`
	Conversation string           `json:"conversation,omitzero"`
	Project      string           `json:"project,omitzero"`
	State        State            `json:"state"`
	Started      time.Time        `json:"started"`
	Finished     time.Time        `json:"finished,omitzero"`
	Text         string           `json:"text,omitzero"`
	Stop         agent.StopReason `json:"stop,omitzero"`
	Turns        int              `json:"turns,omitzero"`
	Usage        agent.Usage      `json:"usage,omitzero"`
	Error        *ErrorInfo       `json:"error,omitzero"`
	Pending      []Approval       `json:"pending,omitzero"`
	// Events is how many events the run has produced; Dropped how many of
	// the oldest are no longer kept.
	Events  int `json:"events"`
	Dropped int `json:"dropped,omitzero"`
}

// ErrorInfo is why a run failed: its code and the message meant for the
// user, never the internal detail.
type ErrorInfo struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Approval is a tool call waiting for a decision. ID, given by the
// server, is what a decision names: call IDs come from the model's
// provider and two waiting calls (the agent's and a worker's) may share
// one.
type Approval struct {
	ID     string          `json:"id"`
	CallID string          `json:"call_id"`
	Tool   string          `json:"tool"`
	Input  json.RawMessage `json:"input"`
	// Worker, when a worker of the agent asks, is its name and task, as
	// "researcher 2".
	Worker string `json:"worker,omitzero"`
	// Rule, when there is one, is the allow rule a "yes, this session" or
	// "yes, always" keeps (as bash(git status*)); without it the answer
	// is this call's only.
	Rule string `json:"rule,omitzero"`
	// Session: "yes, in this conversation" applies (a rule, and a run in a
	// conversation: a one-off run has none to hold it).
	Session bool `json:"session,omitzero"`
	// Explain: a refusal's message reaches the agent (a tool call's; a
	// tool's own question, as a sandbox's, takes yes or no).
	Explain bool `json:"explain,omitzero"`
}

type jobKey struct{}

// ConversationOf is the conversation a run of a server continues, from
// the context its profile's New gets; "" for a run without one.
func ConversationOf(ctx context.Context) string {
	if j, ok := ctx.Value(jobKey{}).(*job); ok {
		return j.conversation
	}
	return ""
}

// ProjectOf is the project a run works on (Request.Project, or its
// conversation's), from the context its profile's New gets; "" for none.
func ProjectOf(ctx context.Context) string {
	if j, ok := ctx.Value(jobKey{}).(*job); ok {
		j.mu.Lock() // a run may move (GoOnIn)
		defer j.mu.Unlock()
		return j.project
	}
	return ""
}

// ModelOf is the model the person chose for a run, provider:model
// (Request.Model, or its conversation's Labels.Model), from the context
// its profile's New gets; "" lets the host choose.
func ModelOf(ctx context.Context) string {
	if j, ok := ctx.Value(jobKey{}).(*job); ok {
		return j.model
	}
	return ""
}

// MemoryOf is "off" where the person turned a run's memory off
// (Request.Memory, or its conversation's Labels.Memory), from the context
// its profile's New gets; "" remembers as the host does.
func MemoryOf(ctx context.Context) string {
	if j, ok := ctx.Value(jobKey{}).(*job); ok {
		return j.memory
	}
	return ""
}

// ThinkingOf is how much the person chose a run's text models think
// (Request.Thinking, or its conversation's Labels.Thinking), from the
// context its profile's New gets; "" lets the host choose.
func ThinkingOf(ctx context.Context) string {
	if j, ok := ctx.Value(jobKey{}).(*job); ok {
		return j.thinking
	}
	return ""
}

// MediaOf are the models the person chose for a run's generations, by
// kind (Request.Media, or its conversation's Labels.Media), from the
// context its profile's New gets; a kind left out lets the host choose.
// Never another in the chosen one's place: their prices differ.
func MediaOf(ctx context.Context) map[string]string {
	if j, ok := ctx.Value(jobKey{}).(*job); ok {
		return j.media
	}
	return nil
}

// WorkOf is what a run's message asks to make (Request.Work), from the
// context its profile's New gets; "" anything.
func WorkOf(ctx context.Context) string {
	if j, ok := ctx.Value(jobKey{}).(*job); ok {
		return j.work
	}
	return ""
}

// Open is what is open beside a run's chat (S3, 20/12): the artifact shown
// in its panel, of any kind, whether the person edits it in the Canvas
// (by hand, as the agent does) or reads it in the chat's mode (changed by
// asking), and the other tabs open, by ID.
type Open struct {
	Artifact string   `json:"artifact,omitempty"`
	Canvas   bool     `json:"canvas,omitempty"`
	Tabs     []string `json:"tabs,omitempty"`
}

// ChatOf is the chat of the run on ctx as it was when it began, the
// person's message last; nil outside one.
func ChatOf(ctx context.Context) []HistoryMessage {
	if j, ok := ctx.Value(jobKey{}).(*job); ok {
		j.mu.Lock()
		defer j.mu.Unlock()
		return slices.Clone(j.history)
	}
	return nil
}

// BroughtOf is what the person wrote in a run that went on in another
// place (GoOnIn), from the context the New of its second agent gets: the
// message that asked to go is that place's, not of the one left. "" for
// any other agent.
func BroughtOf(ctx context.Context) string {
	if j, ok := ctx.Value(jobKey{}).(*job); ok {
		j.mu.Lock()
		defer j.mu.Unlock()
		return j.brought
	}
	return ""
}

// where is the project j works on now.
func (j *job) where() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.project
}

// maxOpenTabs bounds the tabs a run is told.
const maxOpenTabs = 32

// OpenOf is what is open beside a run's chat (Request.Open), from the
// context its profile's New gets; zero for nothing.
func OpenOf(ctx context.Context) Open {
	if j, ok := ctx.Value(jobKey{}).(*job); ok {
		j.mu.Lock()
		defer j.mu.Unlock()
		return j.open
	}
	return Open{}
}

// SourceOf is what started a run, as the host labelled it with
// StartFrom ("trigger:mail", "telegram"); "" for a run of the API, which
// never sets it.
func SourceOf(ctx context.Context) string {
	if j, ok := ctx.Value(jobKey{}).(*job); ok {
		return j.source
	}
	return ""
}

type entry struct {
	id   int
	data []byte
}

type pending struct {
	approval Approval
	decide   chan agent.Answer // buffered: the decision never blocks the API
	decided  bool
}

type job struct {
	id, profile, conversation string
	source                    string            // who started it, the host's label
	project                   string            // the project it works on
	open                      Open              // what is open beside its chat (OpenOf)
	mode                      agent.Mode        // the approvals chosen for its conversation, if any
	model                     string            // the model chosen, provider:model; "" the host's
	askedModel                string            // the model the request asked, kept by a new conversation
	thinking, askedThinking   string            // the same for the thinking level
	memory, askedMemory       string            // the same for the memory ("off" or "")
	media, askedMedia         map[string]string // the same for the generations' models
	work                      string            // what the run's message asks to make
	compact                   *string           // a compaction's focus; nil, a run of its input
	title                     string            // first message's title while opening
	srv                       *Server

	mu      sync.Mutex
	state   State
	started time.Time
	ended   time.Time
	result  *agent.Result
	err     *ErrorInfo
	log     []entry
	next    int // id of the next event
	bytes   int
	dropped int
	changed chan struct{} // closed and replaced on every change
	ready   chan struct{} // closed once history is set or the run ends
	opened  bool
	history []HistoryMessage
	// files are the images and documents of history's messages, by index
	// (the app shows them while the run holds the conversation)
	files   [][]agent.Part
	cancel  context.CancelFunc
	crew    *delegate.Crew      // its workers, to stop one (StopTask)
	waiting map[string]*pending // by approval ID
	asked   int                 // approvals so far, for their IDs
	onward  *Onward             // where it goes on once this turn ends (GoOnIn)
	went    bool                // it was asked to go on elsewhere: once a run
	brought string              // the person's words, for the agent it goes on with (BroughtOf)
	later   []laterName         // what it renamed, for when it is over
	naming  bool                // it is over: they are being renamed
}

func newJob(id, profile, conversation string, s *Server) *job {
	return &job{id: id, profile: profile, conversation: conversation, srv: s, state: Running,
		started: s.now(), next: 1, changed: make(chan struct{}), ready: make(chan struct{}), waiting: map[string]*pending{}}
}

func (j *job) setHistory(stored []agent.Message, input agent.Message) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.history = make([]HistoryMessage, 0, len(stored)+1)
	j.files = make([][]agent.Part, 0, len(stored)+1)
	for i, m := range stored {
		j.history = append(j.history, historyMessage(i, m))
		j.files = append(j.files, files(m))
	}
	j.history = append(j.history, historyMessage(len(stored), input))
	j.files = append(j.files, files(input))
	if !j.opened {
		j.opened = true
		close(j.ready)
	}
}

func (j *job) cancelRun() {
	j.mu.Lock()
	c := j.cancel
	j.mu.Unlock()
	if c != nil {
		c()
	}
}

// add appends an agent event to the log.
func (j *job) add(ev agent.Event) {
	if ev.UnknownTool { // a tool made up: refused, nothing was done to tell of (Antonio, 24/12)
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if ev.Kind == agent.EventDone && ev.Result != nil {
		r := *ev.Result
		j.result = &r
	}
	j.append(wire(ev))
}

// addWorker appends a worker's event (delegate.Watch): its steps and its
// end, not its words as they come (the report reaches the agent, and the
// log keeps room for the run's own events).
func (j *job) addWorker(ev agent.Event) {
	if ev.Kind == agent.EventText || ev.Kind == agent.EventToolWriting || ev.UnknownTool {
		return
	}
	w := wire(ev)
	w.Calls = nil // the app shows a worker's steps as they start
	if ev.Kind == agent.EventDone {
		w.Text = ""
	}
	// what it read and wrote, cut: the app shows its steps, and the run's
	// own events keep their room in the log
	if w.Output != nil && len(w.Output.Content) > workerCut {
		w.Output = &wireOutput{Content: cutUTF8(w.Output.Content, workerCut), IsError: w.Output.IsError}
	}
	if w.Call != nil && len(w.Call.Input) > workerCut {
		w.Call = &wireCall{ID: w.Call.ID, Name: w.Call.Name, Input: cutInput(w.Call.Input)}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.append(w)
}

// workerCut bounds a worker's call input and output in the log.
const workerCut = 2048

// cutUTF8 clips s to at most max bytes on a UTF-8 rune boundary, adding "…" if cut.
func cutUTF8(s string, max int) string {
	if len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max] + "…"
}

// cutInput keeps an input's fields, each string cut to a line's worth:
// still JSON, still enough to say the step ("Read a.md").
func cutInput(raw json.RawMessage) json.RawMessage {
	var fields map[string]any
	if json.Unmarshal(raw, &fields) != nil {
		return nil
	}
	for k, v := range fields {
		switch x := v.(type) {
		case string:
			if len(x) > 200 {
				fields[k] = cutUTF8(x, 200)
			}
		case map[string]any, []any:
			delete(fields, k)
		}
	}
	out, err := json.Marshal(fields)
	if err != nil {
		return nil
	}
	return out
}

// append stores one event; j.mu held.
func (j *job) append(w wireEvent) {
	w.ID = j.next
	j.next++
	data, err := json.Marshal(w)
	if err != nil { // never silent: the event is there, without its content
		data, _ = json.Marshal(wireEvent{ID: w.ID, Kind: w.Kind, Run: w.Run, Seq: w.Seq, Error: &ErrorInfo{Code: "UNENCODABLE", Message: "this event could not be encoded"}})
	}
	j.log = append(j.log, entry{w.ID, data})
	j.bytes += len(data)
	for j.bytes > j.srv.maxLog() && len(j.log) > 1 {
		j.bytes -= len(j.log[0].data)
		j.log = j.log[1:]
		j.dropped++
	}
	j.notify()
}

// notify wakes the readers; j.mu held.
func (j *job) notify() {
	close(j.changed)
	j.changed = make(chan struct{})
}

// end records how the run ended.
func (j *job) end(err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.ended = j.srv.now()
	switch {
	case err == nil:
		j.state = Completed
	case stderrors.Is(err, context.Canceled):
		j.state = Cancelled
	default:
		j.state = Failed
	}
	if err != nil {
		j.err = errorInfo(err)
	}
	for _, p := range j.waiting { // the run is over: nobody waits now
		close(p.decide)
	}
	j.waiting = map[string]*pending{}
	j.history = nil
	j.files = nil
	if !j.opened {
		j.opened = true
		close(j.ready)
	}
	j.append(wireEvent{Kind: "run_end", State: string(j.state)})
	j.tell("", false)
}

// RunNotice is what Config.Notice is told of a run: a call of it waits
// for a decision (State Waiting, the Approval asked), the decision came
// (Decided: answered, timed out, or the run ended), or it ended.
type RunNotice struct {
	Run, Conversation, Project string
	// Source is what started it (Request.Source): "" for a chat of the app
	// or the API.
	Source   string
	State    State
	Approval string
	Decided  bool
	// Compaction: the run summed its conversation up (/compact), no answer.
	Compaction bool
}

// tell gives Config.Notice the run's state; approval names the call that
// waits, or was decided (j.mu held).
func (j *job) tell(approval string, decided bool) {
	if j.srv.notices == nil {
		return
	}
	n := RunNotice{Run: j.id, Conversation: j.conversation, Project: j.project, Source: j.source, State: j.state,
		Approval: approval, Decided: decided, Compaction: j.compact != nil}
	if approval != "" && !decided {
		n.State = Waiting
	}
	j.srv.notices.put(n)
}

func errorInfo(err error) *ErrorInfo {
	code := "RUN_FAILED"
	var e *errors.Error
	if stderrors.As(err, &e) {
		code = string(e.Code)
	} else if stderrors.Is(err, context.Canceled) {
		code = "CANCELLED"
	}
	// the provider's words stay in the log: to the person, the app is the
	// provider (07/12)
	return &ErrorInfo{Code: code, Message: userMessage(err)}
}

// userMessage is the first message meant for the user in err's chain;
// without one, a plain sentence: internal detail never leaves.
func userMessage(err error) string {
	for e := err; e != nil; e = stderrors.Unwrap(e) {
		if coded, ok := e.(*errors.Error); ok && coded.UserMsg != "" {
			return coded.UserMsg
		}
	}
	if stderrors.Is(err, context.Canceled) {
		return "The run was cancelled."
	}
	for _, c := range byCode {
		if errors.HasCode(err, c.code) {
			return c.say
		}
	}
	return "The run failed."
}

// byCode says what a provider's failure means when the provider's package
// gave no sentence of its own (02/12: "The run failed." told nothing).
// In order: the first that the error's chain holds.
var byCode = []struct {
	code errors.ErrorCode
	say  string
}{
	{agent.ErrProviderAuth, "The provider refused the key."},
	{agent.ErrProviderRate, "The provider asked to slow down, or its quota is exhausted."},
	{agent.ErrProviderContext, "The conversation is too long for this model."},
	{agent.ErrProviderNotFound, "The provider has no such model, or its address is wrong."},
	{agent.ErrProviderConfig, "The provider is set up wrongly."},
	{agent.ErrProviderInput, "The provider refused the request."},
	{agent.ErrProviderUnavailable, "The provider did not answer."},
	{agent.ErrProviderResponse, "The provider's answer could not be read."},
	{agent.ErrProviderInterrupted, "The provider's answer stopped before its end."},
	{artifact.ErrNotFound, "The file is not there: it was moved or deleted."},
	{artifact.ErrMissing, "The file is no longer on this computer."},
	{fonts.ErrFont, "There is no such font."},
	{fonts.ErrFetch, "Google Fonts could not be reached."},
	{fonts.ErrFontsIO, "The font could not be kept on this computer."},
}

// safeJSON is raw when it is valid JSON, else raw as a JSON string: a
// provider that does not check its tool input must not break the log.
func safeJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || json.Valid(raw) {
		return raw
	}
	q, _ := json.Marshal(string(raw))
	return q
}

func (j *job) finished() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return !j.ended.IsZero()
}

func (j *job) isOpened() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.opened
}

func (j *job) finishedAt() time.Time {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.ended
}

func (j *job) snapshot() Snapshot {
	j.mu.Lock()
	defer j.mu.Unlock()
	s := Snapshot{ID: j.id, Profile: j.profile, Conversation: j.conversation, Project: j.project, State: j.state,
		Started: j.started, Finished: j.ended, Error: j.err, Events: j.next - 1, Dropped: j.dropped}
	if j.result != nil {
		s.Text, s.Stop, s.Turns, s.Usage = j.result.Text, j.result.Stop, j.result.Turns, j.result.Usage
	}
	for _, p := range j.waiting {
		s.Pending = append(s.Pending, p.approval)
	}
	sort.Slice(s.Pending, func(a, b int) bool { // in the order asked: "a9" before "a10"
		x, y := s.Pending[a].ID, s.Pending[b].ID
		return len(x) < len(y) || (len(x) == len(y) && x < y)
	})
	if len(s.Pending) > 0 && j.state == Running {
		s.State = Waiting
	}
	return s
}

// since returns the events after id, a channel closed at the next
// change, how many asked-for events were dropped, and whether the run is
// over.
func (j *job) since(id int) (out []entry, changed <-chan struct{}, missed int, over bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.log) > 0 && j.log[0].id > id+1 {
		missed = j.log[0].id - id - 1
	}
	i := sort.Search(len(j.log), func(k int) bool { return j.log[k].id > id })
	out = append(out, j.log[i:]...)
	return out, j.changed, missed, !j.ended.IsZero()
}

// Approve is an approval hook for agent.Config.Approve: the caller says
// yes or no, and why not (no rule is kept: that is a Policy's, see Ask).
func (s *Server) Approve(ctx context.Context, call agent.ToolCall, _ agent.ToolSpec) (agent.Decision, error) {
	a, err := s.ask(ctx, call, "", true)
	// a person's plain no ends the run, words go on with them (as Policy)
	return agent.Decision{Allow: a.Allow, Message: a.Message, Stop: err == nil && !a.Allow && a.Stop && a.Message == ""}, err
}

// Ask is a Policy's Ask (agent.Policy.Ask): the API caller answers a
// tool call as people answer the coding agents: yes, yes for this
// conversation, yes always (Remember: the Policy keeps the rule, its host
// where the next session reads it), or no with what the agent should do
// instead. It waits until the caller decides (POST
// /v1/runs/{id}/approvals/{approval}), the run ends, or ApprovalTimeout
// passes, which refuses it. Outside a run of this server it refuses.
func (s *Server) Ask(ctx context.Context, call agent.ToolCall, spec agent.ToolSpec) (agent.Answer, error) {
	rule := ""
	if r, ok := agent.RuleFor(call, spec); ok && spec.Name != "" {
		rule = r.String()
	}
	return s.ask(ctx, call, rule, true)
}

// Confirm asks the API caller a tool's own question about call (a command
// outside the sandbox, a domain): yes or no, nothing kept.
func (s *Server) Confirm(ctx context.Context, call agent.ToolCall) (bool, error) {
	a, err := s.ask(ctx, call, "", false)
	return a.Allow, err
}

func (s *Server) ask(ctx context.Context, call agent.ToolCall, rule string, explain bool) (agent.Answer, error) {
	j, ok := ctx.Value(jobKey{}).(*job)
	if !ok || j.srv != s {
		return agent.Answer{}, fail(ErrInput, "not a run of this server")
	}
	p := j.ask(call, worker(ctx), rule, explain)
	timer := time.NewTimer(s.approvalTimeout())
	defer timer.Stop()
	var answer agent.Answer
	how := "caller"
	select {
	case answer = <-p.decide:
	case <-timer.C:
		how = "timeout"
	case <-ctx.Done():
		how = "cancelled"
	}
	return j.settle(p, answer, how), nil
}

// worker names the worker asking, "" for the agent itself.
func worker(ctx context.Context) string {
	if info, ok := delegate.Current(ctx); ok {
		return info.Worker + " " + strconv.Itoa(info.Task)
	}
	return ""
}

// ask records a call waiting for approval.
func (j *job) ask(call agent.ToolCall, worker, rule string, explain bool) *pending {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.asked++
	p := &pending{approval: Approval{ID: "a" + strconv.Itoa(j.asked), CallID: call.ID, Tool: call.Name, Input: safeJSON(call.Input), Worker: worker,
		Rule: rule, Session: rule != "" && j.conversation != "", Explain: explain}, decide: make(chan agent.Answer, 1)}
	j.waiting[p.approval.ID] = p
	a := p.approval
	j.append(wireEvent{Kind: "approval", Approval: &a})
	j.tell(a.ID, false)
	return p
}

// settle closes a call's wait and returns the decision: a caller's
// decision accepted while the wait was ending still counts.
func (j *job) settle(p *pending, answer agent.Answer, how string) agent.Answer {
	j.mu.Lock()
	defer j.mu.Unlock()
	if how != "caller" && p.decided {
		answer, how = <-p.decide, "caller" // buffered: already there
	}
	p.decided = true                             // no decision is accepted after this
	answer.Message = redact.Dots(answer.Message) // told, kept and read by the model
	if j.waiting[p.approval.ID] == p {
		delete(j.waiting, p.approval.ID)
	}
	j.tell(p.approval.ID, true)
	if j.ended.IsZero() {
		j.append(wireEvent{Kind: "approval_decided", Decision: &Decision{ID: p.approval.ID, CallID: p.approval.CallID, Allowed: answer.Allow, By: how,
			Remember: rememberName[answer.Remember], Message: answer.Message}})
	}
	if !answer.Allow && answer.Message != "" { // the person's words, said as theirs
		answer.Message = SaidNo + answer.Message
	}
	return answer
}

// SaidNo begins the message of a refusal the person gave words to.
const SaidNo = "The user did not approve this call, and said: "

// MaxExplain bounds what a refusal tells the agent.
const MaxExplain = 4000

var rememberName = map[agent.Scope]string{agent.RememberSession: "session", agent.RememberProject: "always"}

// decide gives the caller's answer on a waiting call: a rule is kept
// only of a call that has one, a message only with a refusal that
// reaches the agent.
func (j *job) decide(approval string, a agent.Answer) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	p, ok := j.waiting[approval]
	if !ok || p.decided {
		return fail(ErrNotFound, "no call of this run waits for that decision")
	}
	if err := checkAnswer(p.approval, a); err != nil {
		return err
	}
	p.decided = true
	p.decide <- a
	return nil
}

func checkAnswer(ap Approval, a agent.Answer) error {
	if err := checkRemember(ap, a); err != nil {
		return err
	}
	switch {
	case a.Message != "" && (a.Allow || !ap.Explain):
		return fail(ErrInput, "only a no to a tool call says why")
	case len(a.Message) > MaxExplain || !utf8.ValidString(a.Message):
		return fail(ErrInput, "what the agent is told is UTF-8 text of at most 4000 bytes")
	}
	return nil
}

func checkRemember(ap Approval, a agent.Answer) error {
	switch {
	case a.Remember != agent.RememberNone && (!a.Allow || ap.Rule == ""):
		return fail(ErrInput, "only a yes to a call with a rule is remembered")
	case a.Remember == agent.RememberSession && !ap.Session:
		return fail(ErrInput, "a run with no conversation has no session to remember it in")
	}
	return nil
}

// Decide answers a run's waiting tool call, named by its approval ID.
func (s *Server) Decide(id, approval string, a agent.Answer) error {
	j, err := s.job(id)
	if err != nil {
		return err
	}
	return j.decide(approval, a)
}

// Decision is how a waiting call was decided: by the caller, a timeout,
// or the run's end.
type Decision struct {
	ID      string `json:"id"`
	CallID  string `json:"call_id"`
	Allowed bool   `json:"allowed"`
	By      string `json:"by"`
	// Remember is "session" or "always" when the yes keeps a rule.
	Remember string `json:"remember,omitzero"`
	// Message is what the person told the agent with a no.
	Message string `json:"message,omitzero"`
}

// artifact records a file an artifact tool added in the run. One added
// after the run ended (by a background task the run did not wait for) is
// not an event: the stream is over; the app lists it.
func (j *job) artifact(a artifact.Artifact) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.ended.IsZero() {
		return
	}
	j.append(wireEvent{Kind: "artifact", Artifact: &a})
}
