//go:build desktop

// desktop_watch.go: the window and its page looked at while they run: one
// that answers no more is ended, and comes back where it was
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"os"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/pagewatch"
	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
)

// silentFor is how long the page, or the window's thread, may not answer.
// The page says it is there each second while it is seen (desktop.ts); a
// Word file of 5000 paragraphs and a sheet of 300,000 cells kept it silent
// 1.3 s at most (2/1/2027): room for a computer three times slower.
const silentFor = 5 * time.Second

// A page being opened has longer: the window's door, which is nothing, and
// then the app, all to be read and drawn. At a fiftieth of this computer the
// app took 40 s (2/1/2027). A page that took long to open is waited for as
// long once it is there, up to slowest: the computer is a slow one.
const (
	doorIn  = 10 * time.Second
	pageIn  = time.Minute
	slowest = 20 * time.Second
)

// lookEvery is how often they are looked at. A look that comes late is this
// computer's fault, asleep or with no time to give: its delay is nobody's
// silence.
const lookEvery = 500 * time.Millisecond

// The page's messages, the window's key after each: it is there; it is not
// to be waited for (out of sight, printing) until it says it is; another is
// being opened in its place (the door says so as long as it is there).
const (
	alivePrefix   = "ringil:alive:"
	quietPrefix   = "ringil:quiet:"
	openingPrefix = "ringil:opening:"
)

// pulse is what is known of the page and of the window's thread.
type pulse struct {
	ask     func(answer func()) // answer called on the window's thread; never waits
	visible func() bool         // the window is on the screen; on its thread
	call    func()              // has the page say how it is

	mu       sync.Mutex
	order    order
	page     time.Time     // when it last said it is there; zero, not waited for
	patience time.Duration // how long it may be silent, when more than silentFor
	opening  time.Time     // since when a page is being opened; zero, none is
	within   time.Duration // how long that may take
	wanted   time.Time     // when the window's thread was asked; zero, it answered
	seen     bool
	looked   time.Time
}

// order is the page's last message of a kind: each is taken on a goroutine
// of its own, and an older one may come after.
type order struct {
	page string
	n    int
	gone string // the page that fell: what it said before comes to nothing
}

// next is whether said (a page's own name, a point, a number that grows)
// comes after the last one.
func (o *order) next(said string) bool {
	page, num, _ := strings.Cut(said, ".")
	n, err := strconv.Atoi(num)
	if err != nil || page == o.page && n <= o.n || page == o.gone && page != "" {
		return false
	}
	o.page, o.n = page, n
	return true
}

// asked takes the page's messages (mine, the door's: its key's only).
func (p *pulse) asked(m string, now time.Time, mine func(m, prefix string) (string, bool)) {
	for prefix, take := range map[string]func(time.Time){
		alivePrefix:   p.there,
		quietPrefix:   func(time.Time) { p.page, p.opening = time.Time{}, time.Time{} },
		openingPrefix: func(now time.Time) { p.opens(now, pageIn) },
	} {
		if said, ok := mine(m, prefix); ok {
			p.mu.Lock()
			if p.order.next(said) {
				take(now)
			}
			p.mu.Unlock()
			return
		}
	}
}

// there is the page saying so.
func (p *pulse) there(now time.Time) {
	if !p.opening.IsZero() {
		p.patience = max(p.patience, min(now.Sub(p.opening), slowest))
	}
	p.page, p.opening = now, time.Time{}
}

// opens has a page expected within d.
func (p *pulse) opens(now time.Time, d time.Duration) {
	p.page, p.opening, p.within = time.Time{}, now, d
}

// fell has the door expected, and nothing more heard of the page that was.
func (p *pulse) fell(now time.Time) {
	p.mu.Lock()
	p.order.gone = p.order.page
	p.opens(now, doorIn)
	p.mu.Unlock()
}

// stuck is what stopped answering, and for how long.
type stuck string

const (
	nothingStuck stuck = ""
	pageStuck    stuck = "page silent"
	windowStuck  stuck = "window stuck"
)

// look says what answers no more; a page told of is another being opened.
func (p *pulse) look(now time.Time) (stuck, time.Duration) {
	p.mu.Lock()
	if late := now.Sub(p.looked) - lookEvery; !p.looked.IsZero() && late > 0 {
		p.page, p.opening, p.wanted = movedOn(p.page, late, now), movedOn(p.opening, late, now), movedOn(p.wanted, late, now)
	}
	p.looked = now
	asked := p.wanted
	if asked.IsZero() {
		p.wanted = now
	} else if since := now.Sub(asked); since >= silentFor {
		p.mu.Unlock()
		return windowStuck, since
	}
	if !asked.IsZero() {
		// the page speaks through the window's thread: silent with it, it
		// says nothing of its own
		p.mu.Unlock()
		return nothingStuck, 0
	}
	what, silent := p.pageSilent(now)
	p.mu.Unlock()
	p.ask(p.answered)
	return what, silent
}

func (p *pulse) pageSilent(now time.Time) (stuck, time.Duration) {
	since, most := p.page, max(p.patience, silentFor)
	if since.IsZero() {
		since, most = p.opening, p.within
	}
	silent := now.Sub(since)
	if !p.seen || since.IsZero() || silent < most {
		return nothingStuck, 0
	}
	p.opens(now, doorIn)
	return pageStuck, silent
}

// movedOn is a time moved on by d, never past now; none stays none.
func movedOn(at time.Time, d time.Duration, now time.Time) time.Time {
	if at.IsZero() {
		return at
	}
	if at = at.Add(d); at.After(now) {
		return now
	}
	return at
}

// answered runs on the window's thread.
func (p *pulse) answered() {
	seen := p.visible()
	p.mu.Lock()
	if seen && !p.seen { // back in sight: counted from here
		if !p.page.IsZero() && p.page.Before(p.looked) {
			p.page = p.looked
		}
		if !p.opening.IsZero() && p.opening.Before(p.looked) {
			p.opening = p.looked
		}
		if p.page.IsZero() && p.opening.IsZero() { // it may have stopped out of sight, where it is not waited for
			p.opens(p.looked, doorIn)
			go p.call()
		}
	}
	p.seen, p.wanted = seen, time.Time{}
	p.mu.Unlock()
}

// watcher looks at them, and ends what answers no more.
type watcher struct {
	beat     *pulse
	entry    *door
	stateDir func() (string, error)
	restart  func() // this program, again

	mu     sync.Mutex
	silent time.Duration // the page's, before it was ended
}

func (w *watcher) run(ctx context.Context) {
	tick := time.NewTicker(lookEvery)
	defer tick.Stop()
	w.beat.mu.Lock()
	w.beat.opens(time.Now(), pageIn) // the window's first page, its browser to be started
	w.beat.mu.Unlock()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		switch what, since := w.beat.look(time.Now()); what {
		case pageStuck:
			w.mu.Lock()
			w.silent = since
			w.mu.Unlock()
			go pagewatch.End() // it waits for the window's thread, which may stop now
		case windowStuck:
			if w.entry.often() { // started again already, and no better
				continue
			}
			w.entry.mu.Lock()
			kind := w.entry.place.Kind
			w.entry.mu.Unlock()
			noteFall(w.stateDir, fallNote{At: time.Now(), What: string(what), File: kind, Seconds: since.Seconds()})
			w.entry.leave()
			w.restart()
			return
		}
	}
}

// fell notes a page that fell, by itself or ended here.
func (w *watcher) fell(at pagePlace) {
	n := fallNote{At: time.Now(), What: "page fell", File: at.Kind}
	w.mu.Lock()
	if w.silent > 0 {
		n.What, n.Seconds, w.silent = string(pageStuck), w.silent.Seconds(), 0
	}
	w.mu.Unlock()
	w.beat.fell(n.At)
	noteFall(w.stateDir, n)
}

// stopsIn is how long serve may take to end before the program starts again.
const stopsIn = time.Second

// restartStuck starts this program again from a window that answers no
// more: serve is stopped first, its runs kept as they are; the window's own
// end, which that asks for, may never come.
func (c *cli) restartStuck(sv desktopRun) func() {
	return func() {
		restarting.Store(true)
		sv.stop()
		if sv.ended != nil {
			select {
			case <-sv.ended:
			case <-time.After(stopsIn):
			}
		}
		if restarting.Swap(false) { // not ended by itself meanwhile (run)
			c.flushTraces()
			c.restart()
			c.note("ringil could not start again by itself: open it again")
			os.Exit(exitError) // a window that answers nothing, and would keep another from opening
		}
	}
}

// resumed is what a program started again in place of one whose window was
// stuck is told: the door's, and who it waits for.
type resumed struct {
	PID   int        `json:"pid"`
	Place pagePlace  `json:"place"`
	Falls []pageFall `json:"falls"`
}

// resumeEnv carries it.
const resumeEnv = "RINGIL_RESUME"

// endsIn is how long the program before is waited for.
const endsIn = 5 * time.Second

// resume takes it, once the program before has ended (Windows, where both
// run for a moment; elsewhere this is the same process).
func (d *door) resume() {
	var r resumed
	said := os.Getenv(resumeEnv)
	_ = os.Unsetenv(resumeEnv) // no program started from here is told
	if said == "" || json.Unmarshal([]byte(said), &r) != nil || len(r.Falls) == 0 {
		d.expect()
		return
	}
	if p, err := os.FindProcess(r.PID); err == nil && r.PID != os.Getpid() {
		ended := make(chan struct{})
		go func() { _, _ = p.Wait(); close(ended) }()
		select {
		case <-ended:
		case <-time.After(endsIn):
		}
	}
	d.place, d.falls, d.noted = r.Place, r.Falls, true
}

// leave has the next program take it, this fall counted: the next may
// stop before it opens anything.
func (d *door) leave() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.fell()
	b, err := json.Marshal(resumed{PID: os.Getpid(), Place: d.place, Falls: d.falls})
	if err == nil {
		_ = os.Setenv(resumeEnv, string(b))
	}
}

// fallsFile keeps, in the state's folder, what each fall was, for who looks
// for its cause: never a name, an address or a word of the person's.
const (
	fallsFile = "window-falls.log"
	fallsMost = 1 << 20
)

type fallNote struct {
	At      time.Time `json:"at"`
	What    string    `json:"what"`
	File    string    `json:"file,omitempty"` // its kind
	Seconds float64   `json:"seconds,omitempty"`
	Stacks  string    `json:"stacks"`
}

// noteFall writes one; not written, the window comes back all the same.
func noteFall(stateDir func() (string, error), n fallNote) {
	var b strings.Builder
	_ = pprof.Lookup("goroutine").WriteTo(&b, 1)
	n.Stacks = b.String()
	line, err := json.Marshal(n)
	if err != nil {
		return
	}
	dir, err := stateDir()
	if err != nil || os.MkdirAll(dir, 0o700) != nil {
		return
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return
	}
	defer func() { _ = root.Close() }()
	was, _ := root.ReadFile(fallsFile) // none at the first
	if len(was) > fallsMost {
		was = nil
	}
	_ = atomicfile.WriteMode(root, fallsFile, append(append(was, line...), '\n'), 0o600)
}
