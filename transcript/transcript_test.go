// transcript_test.go: a recording's text, made once
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package transcript

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	goerrors "github.com/agilira/go-errors"
)

// maker makes a file's text of its bytes, once let through its gate.
type maker struct {
	calls, now, most atomic.Int32
	gate             chan struct{} // nil: none
	fail             atomic.Bool
}

func (m *maker) make(ctx context.Context, path string, w Work) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	now := m.now.Add(1)
	defer m.now.Add(-1)
	for most := m.most.Load(); now > most && !m.most.CompareAndSwap(most, now); most = m.most.Load() {
	}
	if m.gate != nil {
		select {
		case <-m.gate:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	if err := w.Same(); err != nil {
		return "", err
	}
	m.calls.Add(1)
	if m.fail.Load() {
		return "", errors.New("down")
	}
	return strings.TrimSpace(string(data)), nil
}

func storeOn(t *testing.T, m *maker, dir string) *Store {
	t.Helper()
	s := New(context.Background(), Config{Dir: dir, Make: m.make, On: func(context.Context) bool { return true }})
	t.Cleanup(s.Close)
	return s
}

func put(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func reads(t *testing.T, s *Store, path, want string) {
	t.Helper()
	if got, err := s.Read(t.Context(), path); err != nil || got != want {
		t.Fatalf("%q %v, want %q", got, err, want)
	}
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never: " + what)
		}
	}
}

// The same content is paid once: read again, under another name, by
// another store on the same folder, even with nothing to say of it;
// changed, it is another recording.
func TestPaidOnce(t *testing.T) {
	for _, text := range []string{"a", ""} {
		m, dir := &maker{}, t.TempDir()
		s := storeOn(t, m, t.TempDir())
		path, other := put(t, filepath.Join(dir, "voce.mp3"), text+" "), put(t, filepath.Join(dir, "altra.ogg"), text+" ")
		reads(t, s, path, text)
		reads(t, s, path, text)
		reads(t, s, other, text)
		reads(t, storeOn(t, m, s.cfg.Dir), path, text)
		if n := m.calls.Load(); n != 1 {
			t.Fatalf("%q: %d calls", text, n)
		}
		put(t, path, "changed")
		reads(t, s, path, "changed")
	}
}

// Start and Read at once share the work, and one who stops waiting does
// not stop it.
func TestWorkOutlivesItsReader(t *testing.T) {
	m := &maker{gate: make(chan struct{})}
	s, path := storeOn(t, m, t.TempDir()), put(t, filepath.Join(t.TempDir(), "a"), "a")
	s.Start(path)
	brief, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := s.Read(brief, path); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if _, ok := s.Ready(path); ok {
		t.Fatal("ready before it is")
	}
	close(m.gate)
	reads(t, s, path, "a")
	if text, ok := s.Ready(path); !ok || text != "a" || m.calls.Load() != 1 {
		t.Fatalf("%q %v, %d calls", text, ok, m.calls.Load())
	}
}

// A failure is kept nowhere: tried anew when it is read again.
func TestFailureTriedAgain(t *testing.T) {
	m := &maker{}
	m.fail.Store(true)
	s, path := storeOn(t, m, t.TempDir()), put(t, filepath.Join(t.TempDir(), "a"), "a")
	if _, err := s.Read(t.Context(), path); err == nil {
		t.Fatal("no failure")
	}
	m.fail.Store(false)
	reads(t, s, path, "a")
}

// Regression (audit 23/12): one written over while it is read spends
// nothing and is not kept; the same content read elsewhere, whose own
// file went, is still read from the file that is there.
func TestChangedOrGoneMeanwhile(t *testing.T) {
	m := &maker{gate: make(chan struct{})}
	s, dir := storeOn(t, m, t.TempDir()), t.TempDir()
	first, second := put(t, filepath.Join(dir, "1"), "a"), put(t, filepath.Join(dir, "2"), "a")
	got := make(chan error, 2)
	read := func(p, want string) {
		text, err := s.Read(context.Background(), p)
		if err == nil && text != want {
			err = errors.New(text)
		}
		got <- err
	}
	go read(first, "a")
	until(t, "working", func() bool { return m.now.Load() == 1 })
	go read(second, "a")
	time.Sleep(20 * time.Millisecond) // the second joins the first's work
	if err := os.Remove(first); err != nil {
		t.Fatal(err)
	}
	close(m.gate)
	if a, b := <-got, <-got; (a == nil) == (b == nil) || m.calls.Load() != 1 {
		t.Fatalf("%v, %v, %d calls: want the file still there read, the other not", a, b, m.calls.Load())
	}
}

// Regression (audit 23/12): many read at once are worked on a few at a
// time.
func TestBounded(t *testing.T) {
	m := &maker{gate: make(chan struct{})}
	s, dir := storeOn(t, m, t.TempDir()), t.TempDir()
	var all sync.WaitGroup
	for i := range 20 {
		p := put(t, filepath.Join(dir, strconv.Itoa(i)), strconv.Itoa(i))
		all.Go(func() { reads(t, s, p, filepath.Base(p)) })
	}
	until(t, "full", func() bool { return m.now.Load() == working })
	time.Sleep(20 * time.Millisecond)
	close(m.gate)
	all.Wait()
	if n := m.most.Load(); n != working {
		t.Fatalf("%d at once", n)
	}
}

// Regression (audit 23/12): Close ends the work going, waits for it, and
// refuses what comes after, whoever asks meanwhile.
func TestClose(t *testing.T) {
	m := &maker{gate: make(chan struct{})}
	s, dir := storeOn(t, m, t.TempDir()), t.TempDir()
	var all sync.WaitGroup
	for i := range 30 {
		p := put(t, filepath.Join(dir, strconv.Itoa(i)), strconv.Itoa(i))
		all.Go(func() { s.Start(p); _, _ = s.Read(context.Background(), p) })
	}
	until(t, "working", func() bool { return m.now.Load() > 0 })
	s.Close()
	all.Wait()
	if m.now.Load() != 0 || m.calls.Load() != 0 {
		t.Fatal("work went on")
	}
	s.Start(filepath.Join(dir, "0"))
	if _, err := s.Read(t.Context(), filepath.Join(dir, "0")); err == nil {
		t.Fatal("read after Close")
	}
}

// What nobody waits for is not made with no model, nor when Spare says
// not now; no store does nothing.
func TestNotSpent(t *testing.T) {
	m, path := &maker{}, put(t, filepath.Join(t.TempDir(), "a"), "a")
	for _, c := range []struct{ on, spare bool }{{false, true}, {true, false}} {
		s := New(t.Context(), Config{Dir: t.TempDir(), Make: m.make, On: func(context.Context) bool { return c.on }, Spare: func() bool { return c.spare }})
		s.Start(path)
		time.Sleep(20 * time.Millisecond)
		s.Close()
	}
	var none *Store
	none.Start(path)
	none.Close()
	if none.On(t.Context()) || m.calls.Load() != 0 {
		t.Fatalf("%d calls", m.calls.Load())
	}
}

// Pieces come in order, each after its time, those with nothing left out;
// the first failure ends them all.
func TestEachAndJoined(t *testing.T) {
	slots := make(chan struct{}, 2)
	texts, err := Each(t.Context(), slots, 3, func(_ context.Context, i int) (string, error) {
		return []string{" a ", "", "c"}[i], nil
	})
	if got := Joined(texts, 45*time.Minute); err != nil || got != "[0:00] a\n\n[1:30:00] c" {
		t.Fatalf("%q %v", got, err)
	}
	down := errors.New("down")
	if _, err := Each(t.Context(), slots, 50, func(ctx context.Context, i int) (string, error) {
		if i == 7 {
			return "", down
		}
		return "", nil
	}); !errors.Is(err, down) {
		t.Fatal(err)
	}
}

// What nobody read for long goes when a store opens, and a folder left by
// work cut short; the rest stays.
func TestSweep(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "ffmpeg-1"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, age := range map[string]time.Duration{"old.txt": keepUnread + time.Hour, "new.txt": time.Hour, "ffmpeg-1": keepWork + time.Hour} {
		if filepath.Ext(name) != "" {
			put(t, filepath.Join(dir, name), "x")
		}
		at := time.Now().Add(-age)
		if err := os.Chtimes(filepath.Join(dir, name), at, at); err != nil {
			t.Fatal(err)
		}
	}
	storeOn(t, &maker{}, dir)
	if left, _ := os.ReadDir(dir); len(left) != 1 || left[0].Name() != "new.txt" {
		t.Fatalf("%v", left)
	}
}

// Floods beyond maxPendingStarts drop excess background work without
// blocking, and the path-to-digest cache stays bounded.
func TestStartDropsExcessAndBoundsSums(t *testing.T) {
	gate := make(chan struct{})
	m := &maker{gate: gate}
	s := storeOn(t, m, t.TempDir())
	dir := t.TempDir()
	for i := range maxPendingStarts + 10 {
		s.Start(put(t, filepath.Join(dir, "f"+strconv.Itoa(i)), "x"+strconv.Itoa(i)))
	}
	if len(s.pending) > maxPendingStarts {
		t.Fatalf("pending=%d > %d", len(s.pending), maxPendingStarts)
	}
	close(gate)
	s.Close()

	s2 := storeOn(t, &maker{}, t.TempDir())
	for i := range maxSums + 5 {
		p := put(t, filepath.Join(dir, "s"+strconv.Itoa(i)), "c"+strconv.Itoa(i))
		if _, err := s2.sumOf(t.Context(), p); err != nil {
			t.Fatal(err)
		}
	}
	s2.mu.Lock()
	n := len(s2.sums)
	s2.mu.Unlock()
	if n > maxSums {
		t.Fatalf("sums=%d > %d", n, maxSums)
	}
}

// Regression (audit 23/12): a part made is not paid again when another
// fails; its text is kept by its content.
func TestPartsPaidOnce(t *testing.T) {
	paid, down := map[string]int{}, "c"
	say := func(part string) (string, error) {
		if part == down {
			return "", goerrors.New(ErrFile, "down")
		}
		paid[part]++
		return "says " + part, nil
	}
	s := New(t.Context(), Config{Dir: t.TempDir(), On: func(context.Context) bool { return true },
		Make: func(_ context.Context, _ string, w Work) (string, error) {
			var out strings.Builder
			for _, part := range []string{"a", "b", "a", "c"} {
				text, err := w.Once([]byte(part), func() (string, error) { return say(part) })
				if err != nil {
					return "", err
				}
				out.WriteString(text + ",")
			}
			return out.String(), nil
		}})
	defer s.Close()
	p := os.Args[0] // any file
	for range 3 {
		if _, err := s.Read(t.Context(), p); err == nil {
			t.Fatal("no failure")
		}
	}
	down = ""
	text, err := s.Read(t.Context(), p)
	if err != nil || text != "says a,says b,says a,says c," || !maps.Equal(paid, map[string]int{"a": 1, "b": 1, "c": 1}) {
		t.Fatalf("%q %v %v", text, err, paid)
	}
}

// Nothing is paid that cannot be kept (audit 23/12: a full disk paid the
// same recording at each read).
func TestNothingPaidThatCannotBeKept(t *testing.T) {
	notDir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notDir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(t.Context(), Config{Dir: notDir, On: func(context.Context) bool { return true },
		Make: func(context.Context, string, Work) (string, error) { t.Error("made"); return "", nil }})
	defer s.Close()
	if _, err := s.Read(t.Context(), notDir); !goerrors.HasCode(err, ErrStore) {
		t.Fatal(err)
	}
}
