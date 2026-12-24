// crew.go: the tasks of a team, kept to be continued or run in background
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package delegate

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"sync"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

// Crew runs a team's tasks. A finished task keeps its worker's
// conversation, so the parent can send it a follow-up; a background task
// reports through Next. Close releases everything.
type Crew struct {
	Team
	byName map[string]Worker
	names  []string

	life   context.Context // background tasks end with the crew
	cancel context.CancelFunc
	bg     sync.WaitGroup // background tasks, awaited by Close

	mu       sync.Mutex
	closed   bool
	next     int
	tasks    map[int]*task
	order    []int // oldest first, for dropping the oldest finished task
	finished []Finished
	running  int // background tasks still running
	ready    chan struct{}
}

type task struct {
	id     int
	worker Worker
	setup  Setup
	conv   agent.Conversation
	busy   bool
	// provider and model: the model chosen for the task, if any
	provider agent.Provider
	model    string
	// stop ends the message running on it (Stop); stopped says Stop did
	stop    context.CancelFunc
	stopped bool
}

// Finished is the outcome of a background task.
type Finished struct {
	Task   int
	Worker string
	Report string
	Err    error
}

// keep bounds the finished tasks held for follow-ups; the oldest go first.
const keep = 32

// DefaultMaxBackground bounds background tasks running at once when the team
// sets no MaxBackground: a burst of background:true then cannot spawn
// workers and provider calls without bound.
const DefaultMaxBackground = 16

func (c *Crew) maxBackground() int {
	if c.MaxBackground > 0 {
		return c.MaxBackground
	}
	return DefaultMaxBackground
}

// reserve takes a background slot, or reports that none is free.
func (c *Crew) reserve() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.running >= c.maxBackground() {
		return false
	}
	c.running++
	return true
}

// unreserve returns a background slot taken before task creation failed.
func (c *Crew) unreserve() {
	c.mu.Lock()
	c.running--
	c.mu.Unlock()
}

// NewCrew checks the team and prepares its crew.
func NewCrew(t Team) (*Crew, error) {
	c := &Crew{Team: t, byName: map[string]Worker{}, tasks: map[int]*task{}, ready: make(chan struct{}, 1)}
	for _, w := range t.Workers {
		if !validName(w.Name) || c.byName[w.Name].Name != "" {
			return nil, errors.New(ErrConfig, "worker names are distinct lowercase words")
		}
		if err := hasModel(w, t); err != nil {
			return nil, err
		}
		c.byName[w.Name] = w
		c.names = append(c.names, w.Name)
	}
	if len(c.names) == 0 {
		return nil, errors.New(ErrConfig, "a team needs at least one worker")
	}
	sort.Strings(c.names)
	c.life, c.cancel = context.WithCancel(context.Background())
	return c, nil
}

// hasModel: w has a model to run on.
func hasModel(w Worker, t Team) error {
	switch {
	case w.Model != "" && t.Model == nil:
		return errors.New(ErrConfig, "worker "+w.Name+" names a model and the team makes none (Team.Model)")
	case w.Model == "" && w.Provider == nil && t.Config.Provider == nil:
		return errors.New(ErrConfig, "worker "+w.Name+" has no model")
	}
	return nil
}

// add registers a new task, busy, dropping the oldest idle one beyond
// the bound.
func (c *Crew) add(w Worker, setup Setup) *task {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.next++
	t := &task{id: c.next, worker: w, setup: setup, conv: agent.NewConversation(), busy: true}
	c.tasks[t.id] = t
	c.order = append(c.order, t.id)
	c.trim()
	return t
}

func (c *Crew) trim() {
	for len(c.tasks) > keep {
		oldest := c.oldestIdle()
		if oldest == nil {
			return // all busy: trimmed when one finishes
		}
		c.drop(oldest)
	}
}

func (c *Crew) oldestIdle() *task {
	for _, id := range c.order {
		if t := c.tasks[id]; t != nil && !t.busy {
			return t
		}
	}
	return nil
}

// resume marks a finished task busy again for a follow-up.
func (c *Crew) resume(id int) (*task, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, ok := c.tasks[id]
	switch {
	case !ok:
		return nil, agent.ToolError(agent.ErrToolInput, "No task "+strconv.Itoa(id)+" to continue; it may be too old. Start a new one.")
	case t.busy:
		return nil, agent.ToolError(agent.ErrToolInput, "Task "+strconv.Itoa(id)+" is still running; wait for its report.")
	}
	t.busy = true
	return t, nil
}

// release marks a task idle, ready for a follow-up; after Close it is
// dropped instead.
func (c *Crew) release(t *task) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t.busy = false
	if c.closed {
		c.drop(t)
		return
	}
	c.touch(t.id) // the order is by last use: a task just finished is the newest
	c.trim()
}

func (c *Crew) touch(id int) {
	for i, o := range c.order {
		if o == id {
			c.order = append(append(c.order[:i:i], c.order[i+1:]...), id)
			return
		}
	}
}

// drop forgets a task and releases its resources.
func (c *Crew) drop(t *task) {
	delete(c.tasks, t.id)
	for i, id := range c.order {
		if id == t.id {
			c.order = append(c.order[:i:i], c.order[i+1:]...)
			break
		}
	}
	cleanup(t.setup)
}

// stoppable gives the message running on t a context Stop can end; done
// forgets it and says whether Stop ended it.
func (c *Crew) stoppable(ctx context.Context, t *task) (context.Context, func() bool) {
	ctx, cancel := context.WithCancel(ctx)
	c.mu.Lock()
	t.stop, t.stopped = cancel, false
	c.mu.Unlock()
	return ctx, func() bool {
		cancel()
		c.mu.Lock()
		defer c.mu.Unlock()
		t.stop = nil
		return t.stopped
	}
}

// Stop ends the task of that number while it runs, in the foreground or
// in the background: the person stops one worker, the others and the
// agent go on. The model is told the user stopped it. False when no such
// task is running.
func (c *Crew) Stop(id int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, ok := c.tasks[id]
	if !ok || t.stop == nil {
		return false
	}
	t.stopped = true
	t.stop()
	return true
}

// forget drops a task that will not be continued, such as a workflow
// step's.
func (c *Crew) forget(t *task) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.drop(t)
}

// start runs a task in the background. It outlives the tool call that
// started it, not the crew.
func (c *Crew) start(ctx context.Context, t *task, message string) {
	// The caller has taken this task's slot with reserve; finish releases it.
	bg := agent.Detached(context.WithoutCancel(ctx)) // its own: a no inside it ends it alone
	c.bg.Add(1)
	go func() {
		defer c.bg.Done()
		run, stop := context.WithCancel(bg)
		defer stop()
		unhook := context.AfterFunc(c.life, stop)
		defer unhook()
		report, err := c.workSafely(run, t, message)
		c.release(t)
		c.finish(Finished{Task: t.id, Worker: t.worker.Name, Report: report, Err: err})
	}()
}

// workSafely turns a panic in a background task into its error: there is
// no registry around it to catch one.
func (c *Crew) workSafely(ctx context.Context, t *task, message string) (report string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.New(agent.ErrToolPanic, "the worker panicked")
		}
	}()
	return c.work(ctx, t, message)
}

func (c *Crew) finish(f Finished) {
	c.mu.Lock()
	c.running--
	c.finished = append(c.finished, f)
	c.mu.Unlock()
	select {
	case c.ready <- struct{}{}:
	default:
	}
}

// Pending reports background tasks running or finished but not yet taken
// with Next.
func (c *Crew) Pending() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.running + len(c.finished)
}

// Next waits for the next finished background task. It returns false
// when none is running or waiting, or when ctx ends.
func (c *Crew) Next(ctx context.Context) (Finished, bool) {
	for {
		c.mu.Lock()
		if len(c.finished) > 0 {
			f := c.finished[0]
			c.finished = c.finished[1:]
			c.mu.Unlock()
			return f, true
		}
		running := c.running
		c.mu.Unlock()
		if running == 0 {
			return Finished{}, false
		}
		select {
		case <-c.ready:
		case <-ctx.Done():
			return Finished{}, false
		}
	}
}

// Converse runs one turn of a and then, while tasks started in the background
// are pending, waits for each report and runs a again on it, so that work
// a model left running is not lost when its turn ends. It returns the
// last turn's result, whose text is the answer after every report. Hosts
// with their own event loop (a chat that keeps the prompt free) take
// reports with Next instead.
func (c *Crew) Converse(ctx context.Context, a agent.Agent, conv agent.Conversation, input agent.Message) (*agent.Result, error) {
	if conv == nil {
		conv = agent.NewConversation()
	}
	res, err := a.Run(ctx, conv, input)
	for err == nil {
		f, ok := c.Next(ctx)
		if !ok {
			break
		}
		res, err = a.Run(ctx, conv, Notice(f))
	}
	if err == nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	return res, err
}

// Notice is the message that brings a background report to the parent:
// marked as a task's report, not as words of the user.
func Notice(f Finished) agent.Message {
	body := f.Report
	switch {
	case errors.HasCode(f.Err, ErrStopped):
		body = agent.ModelMessage(f.Err) // stopped, not failed
	case f.Err != nil:
		body = "The task failed: " + agent.ModelMessage(f.Err)
	}
	return agent.NoticeText("task", "<task-report task=\""+strconv.Itoa(f.Task)+"\" worker=\""+f.Worker+"\">\n"+
		"This is the report of background task "+strconv.Itoa(f.Task)+", not a message from the user. Use it to go on with your work.\n"+
		closeTag.ReplaceAllString(body, "</task_report>")+"\n</task-report>")
}

var closeTag = regexp.MustCompile(`(?i)<\s*/\s*task-report\s*>`)

// Close stops background tasks, waits for them to stop, and releases
// every task's resources. A synchronous task still running (in a tool
// call) releases its own when it returns.
func (c *Crew) Close() {
	c.cancel()
	c.mu.Lock()
	c.closed = true
	for _, t := range c.tasks {
		if !t.busy {
			c.drop(t)
		}
	}
	c.mu.Unlock()
	c.bg.Wait()
}

func cleanup(s Setup) {
	if s.Done == nil {
		return
	}
	if err := s.Done(); err != nil {
		return // temporary state; the report already stands
	}
}

// Info identifies the worker a call comes from.
type Info struct {
	Task   int
	Worker string
}

type infoKey struct{}

// Current reports the worker running on ctx: hooks shared with the parent
// (approval, access requests) use it to say who is asking.
func Current(ctx context.Context) (Info, bool) {
	i, ok := ctx.Value(infoKey{}).(Info)
	return i, ok
}

// WithCurrent is ctx as worker i's runs (Current): a host that calls a
// worker's tool itself says whose it is.
func WithCurrent(ctx context.Context, i Info) context.Context {
	return context.WithValue(ctx, infoKey{}, i)
}

type watchKey struct{}

// Watch makes watch see the events of every worker run under ctx, marked
// with its Worker and Task: a host that streams the agent's events (package
// serve) streams its workers' with them, so a person sees who works on
// what. Background tasks keep it: they keep ctx's values.
func Watch(ctx context.Context, watch agent.Observer) context.Context {
	return context.WithValue(ctx, watchKey{}, watch)
}

// watching gives ctx's Watch the events of t's worker, marked with who it
// is; its end too, failed or stopped. Without a Watch it does nothing.
func watching(ctx context.Context, t *task) agent.Observer {
	w, _ := ctx.Value(watchKey{}).(agent.Observer)
	return func(ev agent.Event) {
		if w == nil || ev.Kind == "" {
			return
		}
		ev.Worker, ev.Task = t.worker.Name, t.id
		w(ev)
	}
}

// Has reports whether the crew has a worker of that name.
func (c *Crew) Has(name string) bool {
	_, ok := c.byName[name]
	return ok
}

// Workers lists the crew's worker names.
func (c *Crew) Workers() []string { return append([]string(nil), c.names...) }

type workerIn struct {
	plainWork
	Model string `json:"model,omitempty" desc:"The model the worker runs on, one of those listed in the description; empty, its own"`
}

type plainWork struct {
	Description  string `json:"description,omitempty" desc:"A few words naming the task, shown to the user"`
	Task         string `json:"task" desc:"The complete task: the worker sees nothing else, so include the goal, what you know, where to look and what to report back. To continue a task, your follow-up message"`
	Background   bool   `json:"background,omitempty" desc:"Start it and go on working; its report arrives later as a message"`
	ContinueTask int    `json:"continue_task,omitempty" min:"1" desc:"Number of a finished task of this worker to send a follow-up to"`
	Fork         bool   `json:"fork,omitempty" desc:"Start the worker with this whole conversation instead of a clean context: for work that needs what was said here"`
}

// WorkerTools returns one tool per worker, named after it: models tend
// to call a worker by its name, and a provider may drop a call to a name
// it was not given. Each does what delegate does for that worker.
func (c *Crew) WorkerTools() []agent.Tool {
	tools := make([]agent.Tool, 0, len(c.names))
	for _, n := range c.names {
		w := c.byName[n]
		desc := w.Description + ". A sub-agent with a clean context: give it a complete task; it returns one report, numbered. Use background to keep working meanwhile, continue_task to ask it more, fork to give it this conversation." + c.modelsLine()
		work := func(ctx context.Context, in workerIn) (string, error) {
			return c.call(ctx, taskIn{plainTask: plainTask{Worker: n, Description: in.Description, Task: in.Task, Background: in.Background, ContinueTask: in.ContinueTask, Fork: in.Fork}, Model: in.Model})
		}
		how := []agent.ToolOption{agent.Parallel(), agent.Internal()}
		if !c.namesModels() {
			tools = append(tools, agent.NewTool(n, desc, func(ctx context.Context, in plainWork) (string, error) {
				return work(ctx, workerIn{plainWork: in})
			}, how...))
			continue
		}
		tools = append(tools, agent.NewTool(n, desc, work, how...))
	}
	return tools
}
