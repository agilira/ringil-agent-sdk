//go:build desktop

// desktop_watch_test.go: what is taken for stuck, and what is not
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// looked is a page and a window's thread, looked at every lookEvery.
type looked struct {
	t       *testing.T
	p       *pulse
	now     time.Time
	seen    bool
	speaks  bool // the page says it is there
	answers bool // the window's thread does
	held    []func()
	page    string
	n       int
}

func newLooked(t *testing.T) *looked {
	w := &looked{t: t, now: time.Unix(1_800_000_000, 0), seen: true, speaks: true, answers: true, page: "p"}
	w.p = &pulse{visible: func() bool { return w.seen }, ask: func(answer func()) { w.held = append(w.held, answer) }, call: func() {}}
	return w
}

// says is a message of the page's.
func (w *looked) says(prefix string) {
	w.n++
	w.p.asked(fmt.Sprintf("%sKEY%s.%d", prefix, w.page, w.n), w.now, (&door{key: "KEY"}).mine)
}

// run lets d pass: what was told stuck, and after how long.
func (w *looked) run(d time.Duration) (stuck, time.Duration) {
	w.t.Helper()
	for start := w.now; w.now.Sub(start) < d; {
		w.now = w.now.Add(lookEvery)
		if w.answers {
			for _, answer := range w.held {
				answer()
			}
			w.held = nil
			if w.speaks {
				w.says(alivePrefix)
			}
		}
		if what, _ := w.p.look(w.now); what != nothingStuck {
			return what, w.now.Sub(start)
		}
	}
	return nothingStuck, 0
}

func TestStuckIsToldInTime(t *testing.T) {
	for want, stop := range map[stuck]func(*looked){
		pageStuck:   func(w *looked) { w.speaks = false },
		windowStuck: func(w *looked) { w.answers = false },
	} {
		w := newLooked(t)
		if what, _ := w.run(time.Minute); what != nothingStuck {
			t.Fatalf("well, and told %s", what)
		}
		stop(w)
		if what, in := w.run(time.Minute); what != want || in > silentFor+lookEvery {
			t.Errorf("%s: told %q after %s", want, what, in)
		}
		if want == pageStuck { // ended, it does not come back: told again
			if what, in := w.run(time.Minute); what != pageStuck || in < doorIn || in > doorIn+lookEvery {
				t.Errorf("told %q after %s more", what, in)
			}
		}
	}
}

// A page that stops before it says anything: the door's, or the app's after it
// (audit 2/1, white for good).
func TestStuckAsItOpens(t *testing.T) {
	for name, x := range map[string]struct {
		opens func(*looked)
		in    time.Duration
	}{
		"after a fall":  {func(w *looked) { w.p.fell(w.now) }, doorIn},
		"past the door": {func(w *looked) { w.p.fell(w.now); w.run(time.Second); w.page = "door"; w.says(openingPrefix) }, pageIn},
	} {
		w := newLooked(t)
		w.run(time.Minute)
		w.speaks = false
		x.opens(w)
		if what, in := w.run(2 * time.Minute); what != pageStuck || in < x.in || in > x.in+lookEvery {
			t.Errorf("%s: told %q after %s", name, what, in)
		}
	}
}

// What a page said as it fell, taken late, does not start the count for the
// next, which is still being opened.
func TestThePageThatFellIsNotHeard(t *testing.T) {
	w := newLooked(t)
	w.run(time.Minute)
	w.speaks = false
	w.p.fell(w.now)
	w.says(alivePrefix)
	if what, _ := w.run(doorIn - time.Second); what != nothingStuck {
		t.Errorf("told %s of the page being opened", what)
	}
}

// A computer so slow that the page took long to open has it waited for as long
// once it is there, and no more than slowest.
func TestSlowToOpenIsSlowAfter(t *testing.T) {
	for took, most := range map[time.Duration]time.Duration{2 * time.Second: silentFor, 12 * time.Second: 12 * time.Second, 50 * time.Second: slowest} {
		w := newLooked(t)
		w.run(time.Second)
		w.speaks = false
		w.says(openingPrefix)
		w.run(took)
		w.says(alivePrefix)
		if what, in := w.run(time.Minute); what != pageStuck || in < most || in > most+lookEvery {
			t.Errorf("opened in %s: told %q after %s, not %s", took, what, in, most)
		}
	}
}

// A page that stopped while it was out of sight is told of once it is back
// (audit 2/1); one that says it is still not seen is left alone.
func TestStuckOutOfSight(t *testing.T) {
	for _, says := range []bool{false, true} {
		w := newLooked(t)
		w.run(time.Minute)
		w.says(quietPrefix)
		w.seen, w.speaks = false, false
		if what, _ := w.run(time.Hour); what != nothingStuck {
			t.Fatalf("told %s out of sight", what)
		}
		w.seen = true
		w.run(time.Second)
		if says {
			w.says(quietPrefix)
		}
		if what, in := w.run(time.Hour); (what == pageStuck) == says || in > doorIn+lookEvery {
			t.Errorf("back in sight, and it says so %v: told %q after %s", says, what, in)
		}
	}
}

// A silence that is no fault of the page's.
func TestSilenceThatIsNormal(t *testing.T) {
	for name, silence := range map[string]func(*looked){
		"out of sight": func(w *looked) { w.seen = false },
		"said by the page": func(w *looked) {
			w.n++
			w.says(quietPrefix)
			w.n -= 2
			w.says(alivePrefix) // said before, taken after
		},
		"back in sight": func(w *looked) {
			w.seen = false
			w.run(time.Hour)
			w.seen = true
			if what, _ := w.run(silentFor - time.Second); what != nothingStuck {
				t.Errorf("told %s as it came back", what)
			}
			w.speaks = true
		},
		"this computer slept": func(w *looked) {
			w.speaks = true
			w.now = w.now.Add(time.Hour)
		},
		"a slow computer": func(w *looked) { // all of it late, the page with it
			for range 8 {
				w.run(lookEvery)
				w.now = w.now.Add(time.Second)
			}
			w.speaks = true
		},
		"hidden over an hour": func(w *looked) {
			w.seen = false
			for range 3 {
				w.run(time.Hour)
			}
			w.seen = true
			if what, _ := w.run(silentFor - time.Second); what != nothingStuck {
				t.Errorf("told %s after coming back from >1h hidden", what)
			}
			w.speaks = true
		},
	} {
		w := newLooked(t)
		w.run(10 * time.Second)
		w.speaks = false
		silence(w)
		if what, _ := w.run(time.Minute); what != nothingStuck {
			t.Errorf("%s: told %s", name, what)
		}
	}
}

// The program started again in place of a stuck one opens where that one
// was, and the falls go on being counted: never again and again.
func TestStartedAgain(t *testing.T) {
	t.Setenv(resumeEnv, "")
	now := time.Unix(1_800_000_000, 0)
	before := &door{key: "A", now: func() time.Time { return now }}
	before.resume()
	if !before.opened() || before.fragment() != "#ringil-desktop=A" {
		t.Fatalf("a first start opened %s", before.fragment())
	}
	before.here(`{"path":"/chat/a","file":"f","kind":"pdf","said":"p.1"}`)
	for i := 1; i <= maxFalls; i++ {
		before.leave()
		told := false
		after := &door{key: "B", now: before.now, fallen: func(pagePlace) { told = true }}
		after.resume()
		if os.Getenv(resumeEnv) != "" {
			t.Fatal("still there for the programs started from this one")
		}
		if after.often() != (i == maxFalls) {
			t.Errorf("start %d: too often %v", i, after.often())
		}
		if goesOn := after.opened(); goesOn != (i < maxFalls) || !strings.Contains(after.fragment(), "%2Fchat%2Fa") || told {
			t.Errorf("start %d: on by itself %v, %s, told again %v", i, goesOn, after.fragment(), told)
		}
		before = after
	}
}

// Nor when it stops each time before its page is asked for.
func TestStartedAgainBeforeItOpens(t *testing.T) {
	t.Setenv(resumeEnv, "")
	starts := 0
	for ; starts < 50; starts++ {
		d := &door{now: func() time.Time { return time.Unix(1_800_000_000, 0) }}
		if d.resume(); d.often() {
			break
		}
		d.leave()
	}
	if starts != maxFalls {
		t.Errorf("started again %d times", starts)
	}
}

func TestFallNote(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	w := &watcher{beat: &pulse{}, stateDir: func() (string, error) { return dir, nil }, silent: 4 * time.Second}
	at := pagePlace{Path: "/chat/secret", File: "secret-id", Kind: "docx"}
	w.fell(at)
	w.fell(at)
	b, err := os.ReadFile(filepath.Join(dir, fallsFile))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"what":"page silent","file":"docx","seconds":4`) ||
		!strings.Contains(lines[1], `"what":"page fell","file":"docx","stacks":"goroutine`) || strings.Contains(string(b), "secret") {
		t.Errorf("noted %s", b)
	}
}
