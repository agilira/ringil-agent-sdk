// spend.go: what the month's model calls cost, and the monthly limit
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/chatgpt"
)

// spendFile keeps every month's spend in the data directory: the budget
// page shows them by month.
const spendFile = "spend.json"

// budgetTool names the question asked when the month's spend reaches the
// limit: not a tool the model has, a question to the person in the same
// box as an approval.
const budgetTool = "monthly_budget"

// monthSpend is what a month's model calls cost, in US dollars: in all
// and by model (provider:model). Allowed is the limit the person chose to
// go past that month: asked once for each limit, not at every call.
type monthSpend struct {
	Month   string             `json:"month"`
	Total   float64            `json:"total"`
	Models  map[string]float64 `json:"models,omitempty"`
	Allowed float64            `json:"allowed,omitempty"`
}

// spendBook is spendFile: the months by key (2026-12).
type spendBook struct {
	Months map[string]*monthSpend `json:"months"`
}

// ledger adds up the spend of every run, the workers' too, in spendFile:
// a restart keeps the month, and two processes (serve, a run in the
// terminal) add to the same month, the file read again under a lock
// before each change.
type ledger struct {
	path   string
	now    func() time.Time
	lock   func(context.Context) (func(), error) // between processes
	warn   func(string)
	mu     sync.Mutex
	book   spendBook
	warned bool
	// poll is how often a waiting question looks whether it still stands
	poll time.Duration
}

func newLedger(dir string) *ledger {
	return &ledger{path: filepath.Join(dir, spendFile), now: time.Now,
		lock: chatgpt.FileLock(dir, spendFile+".lock"), warn: func(string) {}, poll: 2 * time.Second}
}

// month is this month's key, as 2026-12.
func (l *ledger) month() string { return l.now().Format("2006-01") }

// load reads the months from the file; l.mu held. A file missing keeps
// what this process counted; one that cannot be read is said, once, and
// the count goes on from what this process has.
func (l *ledger) load() {
	data, err := os.ReadFile(l.path)
	var s spendBook
	switch {
	case os.IsNotExist(err):
	case err != nil:
		l.warnOnce("the month's spend cannot be read (" + err.Error() + "): it counts from this process's calls")
	case json.Unmarshal(data, &s) != nil:
		// kept aside, not written over: the months it holds may be mended by hand
		_ = os.Rename(l.path, l.path+".bad") // #nosec G104 -- the warning says what follows
		l.warnOnce(l.path + " is not valid: kept as " + spendFile + ".bad, the spend counts from this process's calls")
	default:
		l.book = s
	}
}

// current is this month's spend, made when it starts; l.mu held.
func (l *ledger) current() *monthSpend {
	if l.book.Months == nil {
		l.book.Months = map[string]*monthSpend{}
	}
	m := l.book.Months[l.month()]
	if m == nil {
		m = &monthSpend{Month: l.month()}
		l.book.Months[m.Month] = m
	}
	return m
}

func (l *ledger) warnOnce(s string) {
	if !l.warned {
		l.warned = true
		l.warn(s)
	}
}

// locked runs f on the month as the file has it now, l.mu and the lock
// between processes held: no other process writes while it is read (on
// Windows a file being read cannot be replaced). A lock that cannot be
// had in a few seconds does not hold up a model call.
func (l *ledger) locked(f func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if unlock, err := l.lock(ctx); err == nil {
		defer unlock()
	}
	l.load()
	f()
}

// update changes the month and writes it back.
func (l *ledger) update(change func(*monthSpend)) {
	l.locked(func() {
		change(l.current())
		data, err := json.Marshal(l.book)
		if err == nil {
			err = writePrivateFile(l.path, data)
		}
		if err != nil {
			l.warnOnce("the month's spend cannot be kept (" + err.Error() + ")")
		}
	})
}

// Spent is this month's spend.
func (l *ledger) Spent() monthSpend {
	var s monthSpend
	l.locked(func() {
		s = copySpend(l.current())
		s.Month = l.month()
	})
	return s
}

// Months are the months with a spend, the oldest first; this month too.
func (l *ledger) Months() []monthSpend {
	var out []monthSpend
	l.locked(func() {
		l.current()
		for key, m := range l.book.Months {
			if m != nil {
				s := copySpend(m)
				s.Month = key
				out = append(out, s)
			}
		}
	})
	slices.SortFunc(out, func(a, b monthSpend) int { return strings.Compare(a.Month, b.Month) })
	return out
}

func copySpend(m *monthSpend) monthSpend {
	s := *m
	s.Models = make(map[string]float64, len(m.Models))
	for k, v := range m.Models {
		s.Models[k] = v
	}
	return s
}

// Observe adds a model call's cost (an agent.Observer): an answer's, or a
// summary's when the conversation is compacted.
func (l *ledger) Observe(ev agent.Event) {
	if (ev.Kind != agent.EventModel && ev.Kind != agent.EventCompacted) || ev.Usage.Cost <= 0 {
		return
	}
	l.update(func(s *monthSpend) {
		s.Total += ev.Usage.Cost
		if s.Models == nil {
			s.Models = map[string]float64{}
		}
		s.Models[ev.Provider+":"+ev.Model] += ev.Usage.Cost
	})
}

// allow records that the person goes past limit this month.
func (l *ledger) allow(limit float64) {
	l.update(func(s *monthSpend) { s.Allowed = limit })
}

// over says whether the month's spend has reached limit and the person
// has not chosen to go past this limit (a lower one is asked again).
func (l *ledger) over(limit float64) (spent float64, over bool) {
	s := l.Spent()
	return s.Total, limit > 0 && s.Total >= limit && s.Allowed != limit
}

// budgetGate is the hook before each model call: once the month's spend
// reaches the limit, the person is asked, in the box of the approvals,
// whether to go on. The spend is theirs: yes goes past the limit for the
// month; no ends the run, the workers' calls too. With no one to ask (an
// automation, a check, a run with no terminal) the run goes on, said.
func (c *cli) budgetGate() func(context.Context, agent.ModelCall) error {
	return func(ctx context.Context, _ agent.ModelCall) error {
		l, limit := c.ledger(), c.monthlyLimit()
		switch {
		case l == nil || limit <= 0: // no limit, the default: nothing read
			return nil
		case c.budgetStopped():
			return budgetStop(limit)
		}
		spent, over := l.over(limit)
		if !over {
			return nil
		}
		if !c.canAskBudget(ctx) {
			c.budgetNote("the month's spend ($" + dollarText(spent) + ") is past the limit ($" + dollarText(limit) + "); no one to ask here, the run goes on")
			return nil
		}
		release, err := c.waitAsk(ctx)
		if err != nil {
			return err
		}
		defer release()
		return c.askBudget(ctx, l)
	}
}

// monthlyLimit is the limit as ringil.yaml has it now: not the revision
// a run of serve started with, so that a limit raised while the question
// waits is the one that counts.
func (c *cli) monthlyLimit() float64 {
	if c.settings == nil {
		return 0
	}
	return cmp.Or(c.settings.origin, c.settings).get().MonthlyLimit
}

// askBudget asks the person, the run's turn to ask held: the month read
// again first (another question may have been answered while this one
// waited). While it waits, a yes in another conversation or the limit
// raised in the settings answers it; after, the month is read again.
func (c *cli) askBudget(ctx context.Context, l *ledger) error {
	limit := c.monthlyLimit()
	spent, over := l.over(limit)
	switch {
	case c.budgetStopped():
		return budgetStop(limit)
	case !over:
		return nil
	}
	input, _ := json.Marshal(map[string]float64{"spent": spent, "limit": limit})
	call := agent.ToolCall{ID: "budget-" + l.month(), Name: budgetTool, Input: input}
	asking, settled := context.WithCancel(ctx)
	defer settled()
	go c.settleWhenUnder(asking, settled, l)
	answer, err := c.askPerson(asking, call, agent.ToolSpec{Name: budgetTool, Description: "The month's spend reached the limit"})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	limit = c.monthlyLimit()
	switch _, still := l.over(limit); {
	case !still: // raised, or a yes elsewhere, while asked
		return nil
	case err != nil:
		c.budgetNote("the month's spend is past the limit and the question could not be asked (" + err.Error() + "); the run goes on")
		return nil
	case !answer.Allow:
		c.stopBudget()
		return budgetStop(limit)
	}
	l.allow(limit)
	return nil
}

// settleWhenUnder ends the question once the month is under the limit
// again (raised, or allowed in another conversation): the card goes.
func (c *cli) settleWhenUnder(ctx context.Context, settle func(), l *ledger) {
	t := time.NewTicker(l.poll)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, over := l.over(c.monthlyLimit()); !over {
				settle()
				return
			}
		}
	}
}

// budgetQuestion is the question in the terminal.
func budgetQuestion(input json.RawMessage) string {
	var n struct{ Spent, Limit float64 }
	_ = json.Unmarshal(input, &n)
	return "this month you spent $" + dollarText(n.Spent) + ", and your limit is $" + dollarText(n.Limit) + ". Go on past it?"
}

// canAskBudget: someone may answer here. An automation and a check run
// with no one watching; a run in the terminal needs a terminal.
func (c *cli) canAskBudget(ctx context.Context) bool {
	switch {
	case c.inTrigger, checking(ctx):
		return false
	case c.server != nil:
		return true
	}
	return c.interactive != nil && c.interactive()
}

// budgetNote says what the gate did: in serve's log, else in the terminal.
func (c *cli) budgetNote(s string) {
	if c.server != nil && c.log != nil {
		c.log.Info("budget", "note", s)
		return
	}
	c.note("* " + s)
}

// runBudget is a run's part in the monthly limit, shared with its
// workers: one question at a time (the workers wait for its answer), and
// whether the person stopped the run there.
type runBudget struct {
	ask     chan struct{}
	stopped atomic.Bool
}

func newRunBudget() *runBudget { return &runBudget{ask: make(chan struct{}, 1)} }

// waitAsk waits for the run's turn to ask; release gives it back.
func (c *cli) waitAsk(ctx context.Context) (release func(), err error) {
	if c.budget == nil {
		return func() {}, nil
	}
	select {
	case c.budget.ask <- struct{}{}:
		return func() { <-c.budget.ask }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// budgetStopped: the person stopped this run at the limit; its other
// calls (the agent's next, the workers') stop without asking again.
func (c *cli) budgetStopped() bool { return c.budget != nil && c.budget.stopped.Load() }

func (c *cli) stopBudget() {
	if c.budget != nil {
		c.budget.stopped.Store(true)
	}
}

// newTurnBudget: a new prompt is asked again at the limit.
func (c *cli) newTurnBudget() {
	if c.budget != nil {
		c.budget.stopped.Store(false)
	}
}

func budgetStop(limit float64) error {
	msg := "this month's spend reached the limit you set ($" + dollarText(limit) + "), and you stopped here: raise it in Settings › Budget (monthly_limit in ringil.yaml), or go on when asked"
	return errors.New(ErrBudget, msg).WithUserMessage(msg)
}

func dollarText(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }

// ledger is the process's ledger, made once (forRun shares it): nil when
// there is no data directory to keep it in.
func (c *cli) ledger() *ledger {
	c.spendOnce.Do(func() {
		if c.spend != nil {
			return
		}
		if dir, err := c.dataDir(); err == nil {
			c.spend = newLedger(dir)
			c.spend.warn = c.budgetNote
		}
	})
	return c.spend
}

// ErrBudget marks a run the person stopped at the monthly limit.
const ErrBudget errors.ErrorCode = "BUDGET"
