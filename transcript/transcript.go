// transcript.go: a recording's text, made once, in the background
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package transcript keeps the text made of recordings, for agents that
// work on text: what is said in a sound, what is seen in a video. A
// recording is worked on the first time it is met, by its content (its
// SHA-256): the same one under another name, sent again, or met by
// another chat is never paid twice, and a file changed is another
// recording. Start works in the background, as a file arrives; Read waits
// for the text. The work belongs to the store, not to who asked for it:
// one who stops waiting does not stop it.
package transcript

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
)

// Error codes.
const (
	// ErrFile: the recording cannot be read, or changed meanwhile.
	ErrFile errors.ErrorCode = "TRANSCRIPT_FILE"
	// ErrStore: the text cannot be kept.
	ErrStore errors.ErrorCode = "TRANSCRIPT_STORE"
	// ErrClosed: the store is closed.
	ErrClosed errors.ErrorCode = "TRANSCRIPT_CLOSED"
)

const (
	// maxText bounds a text read back.
	maxText = 16 << 20
	// working and waiting bound the recordings worked on at once: all of
	// them, and those of Start, which leave room to who waits.
	working = 4
	waiting = 2
	// maxPendingStarts bounds queued Start goroutines so a burst drops
	// excess background work instead of piling up goroutines.
	maxPendingStarts = 32
	// maxSums bounds the cached path-to-digest map.
	maxSums = 1024
	// keepUnread is how long a text no one reads is kept.
	keepUnread = 90 * 24 * time.Hour
	// keepWork is how old a folder left by Make is when it goes.
	keepWork = 24 * time.Hour
)

// Config is what a Store works with.
type Config struct {
	// Dir is where the texts are kept, the store's alone; Make may work in
	// folders of its own there: one left behind goes in a day.
	Dir string
	// Make is the text of the recording at path, "" when there is nothing
	// to say of it. It reads the file first, then calls w.Same before it
	// spends anything: an error of Same (the file is no longer what it
	// was) ends it. The file may be gone afterwards.
	Make func(ctx context.Context, path string, w Work) (string, error)
	// On says whether there is a model to make it with now.
	On func(ctx context.Context) bool
	// Spare, when set, says whether what nobody waits for may be made now.
	Spare func() bool
	// Failed, when set, is told of a recording Start failed on.
	Failed func(path string, err error)
}

// Work is what Make is given beside the recording.
type Work struct {
	// Same says whether the file is still what it was.
	Same func() error
	// Once is the text make gives of a part of the recording, kept by the
	// part's content: when another part fails, this one is not paid again.
	Once func(part []byte, make func() (string, error)) (string, error)
}

// Store makes recordings' texts and keeps them.
type Store struct {
	cfg  Config
	life context.Context
	end  context.CancelFunc
	// queue holds Start's recordings, work every one worked on, pending
	// caps how many Start goroutines may exist at once.
	queue, work, pending chan struct{}

	mu     sync.Mutex
	closed bool
	jobs   map[string]*job   // by content, those going
	sums   map[string]digest // by path, the last content seen there
	going  sync.WaitGroup
}

type job struct {
	path string
	done chan struct{}
	text string
	err  error
}

// digest is a file's content as it was at size and changed.
type digest struct {
	size    int64
	changed time.Time
	sum     string
}

func (d digest) of(info os.FileInfo) bool {
	return d.size == info.Size() && d.changed.Equal(info.ModTime())
}

// New is a store that works until ctx ends or it is closed.
func New(ctx context.Context, cfg Config) *Store {
	life, end := context.WithCancel(ctx)
	s := &Store{cfg: cfg, life: life, end: end, queue: make(chan struct{}, waiting), work: make(chan struct{}, working),
		pending: make(chan struct{}, maxPendingStarts),
		jobs:    map[string]*job{}, sums: map[string]digest{}}
	s.sweep(time.Now())
	return s
}

// Close stops the work going and waits for it to have ended; what is
// asked afterwards is refused.
func (s *Store) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.end()
	s.going.Wait()
}

// goLocked runs f beside, unless the store is closed; s.mu is held.
func (s *Store) goLocked(f func()) bool {
	if s.closed {
		return false
	}
	s.going.Go(f)
	return true
}

// On says whether texts are made now.
func (s *Store) On(ctx context.Context) bool { return s != nil && s.cfg.On(ctx) }

// Start has the text of the recording at path made in the background; it
// returns at once. A failure is told to Config.Failed, and the recording
// tried again when it is read. Excess starts beyond maxPendingStarts are
// dropped.
func (s *Store) Start(path string) {
	if s == nil {
		return
	}
	select {
	case s.pending <- struct{}{}:
	default:
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.goLocked(func() {
		defer func() { <-s.pending }()
		s.ahead(path)
	}) {
		<-s.pending
	}
}

// ahead makes the text of the recording at path, that nobody waits for,
// in its turn.
func (s *Store) ahead(path string) {
	if !take(s.life, s.queue) {
		return
	}
	defer func() { <-s.queue }()
	if !s.On(s.life) || s.cfg.Spare != nil && !s.cfg.Spare() {
		return
	}
	if _, err := s.Read(s.life, path); err != nil && s.life.Err() == nil && s.cfg.Failed != nil {
		s.cfg.Failed(path, err)
	}
}

// take takes a place in slots; false when ctx ended first.
func take(ctx context.Context, slots chan struct{}) bool {
	if ctx.Err() != nil {
		return false
	}
	select {
	case slots <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

// Read is the text of the recording at path, "" when there is nothing to
// say of it. It waits for the work going on that content, or does it.
func (s *Store) Read(ctx context.Context, path string) (string, error) {
	sum, err := s.sumOf(ctx, path)
	if err != nil {
		return "", err
	}
	for {
		j := s.jobFor(sum, path)
		select {
		case <-j.done:
		case <-ctx.Done():
			return "", ctx.Err()
		}
		// the same content was being read elsewhere, and went from there
		if j.path != path && errors.HasCode(j.err, ErrFile) {
			continue
		}
		return j.text, j.err
	}
}

// Ready is Read when it costs nothing: the text of a recording met
// already and unchanged since; false otherwise.
func (s *Store) Ready(path string) (string, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return "", false
	}
	s.mu.Lock()
	d, seen := s.sums[path]
	s.mu.Unlock()
	if !seen || !d.of(info) {
		return "", false
	}
	return s.kept(d.sum)
}

// jobFor is the work on the content sum, found at path: the one going, one
// already ended when its text is kept, else a new one. Disk reads of kept
// texts happen outside s.mu.
func (s *Store) jobFor(sum, path string) *job {
	s.mu.Lock()
	if j := s.jobs[sum]; j != nil {
		s.mu.Unlock()
		return j
	}
	s.mu.Unlock()
	if text, ok := s.kept(sum); ok {
		j := &job{path: path, done: make(chan struct{}), text: text}
		close(j.done)
		return j
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[sum]; j != nil {
		return j
	}
	j := &job{path: path, done: make(chan struct{})}
	if !s.goLocked(func() {
		j.text, j.err = s.make(sum, path)
		s.mu.Lock()
		delete(s.jobs, sum)
		s.mu.Unlock()
		close(j.done)
	}) {
		j.err = errors.New(ErrClosed, "the store is closed")
		close(j.done)
		return j
	}
	s.jobs[sum] = j
	return j
}

// make makes the text of the content sum, at path, and keeps it.
func (s *Store) make(sum, path string) (string, error) {
	if !take(s.life, s.work) {
		return "", s.life.Err()
	}
	defer func() { <-s.work }()
	if err := s.writable(); err != nil { // nothing is paid that cannot be kept
		return "", err
	}
	text, err := s.cfg.Make(s.life, path, Work{Once: s.once, Same: func() error {
		if now, err := sumFile(s.life, path); err != nil || now.sum != sum {
			return errors.New(ErrFile, "the recording changed while it was read")
		}
		return nil
	}})
	if err != nil {
		if _, gone := os.Stat(path); gone != nil {
			return "", errors.Wrap(err, ErrFile, "the recording is no longer there")
		}
		return "", err
	}
	if err := s.keep(sum, text); err != nil && s.cfg.Failed != nil {
		s.cfg.Failed(path, err) // paid: given all the same
	}
	return text, nil
}

// once is Work.Once.
func (s *Store) once(part []byte, make func() (string, error)) (string, error) {
	h := sha256.New()
	_, _ = io.WriteString(h, "part\x00") // never a whole recording's name
	_, _ = h.Write(part)
	sum := hex.EncodeToString(h.Sum(nil))
	if text, ok := s.kept(sum); ok {
		return text, nil
	}
	text, err := make()
	if err != nil {
		return "", err
	}
	_ = s.keep(sum, text) // not kept, it is made again: writable said it could be
	return text, nil
}

// writable says whether a text can be kept now.
func (s *Store) writable() error {
	const trial = "writable"
	if err := s.keep(trial, strings.Repeat(" ", 4<<10)); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(s.cfg.Dir, trial+".txt"))
	return nil
}

// Each does each of n pieces of a recording, as many at once as slots
// holds, and gives their texts in order; the first failure stops the
// others.
func Each(ctx context.Context, slots chan struct{}, n int, do func(ctx context.Context, i int) (string, error)) ([]string, error) {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	texts := make([]string, n)
	var all sync.WaitGroup
	for i := range n {
		all.Go(func() {
			if !take(ctx, slots) {
				return
			}
			defer func() { <-slots }()
			text, err := do(ctx, i)
			if err != nil {
				stop(err)
			}
			texts[i] = strings.TrimSpace(text)
		})
	}
	all.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return texts, nil
}

// Joined is each piece's text after the time it starts at, a piece every
// so long; those with none left out.
func Joined(texts []string, every time.Duration) string {
	var out []string
	for i, text := range texts {
		if text != "" {
			out = append(out, "["+Clock(time.Duration(i)*every)+"] "+text)
		}
	}
	return strings.Join(out, "\n\n")
}

// Clock is d as a player shows it: 0:00, 12:00, 1:03:00.
func Clock(d time.Duration) string {
	n := int(d / time.Second)
	if n < 3600 {
		return fmt.Sprintf("%d:%02d", n/60, n%60)
	}
	return fmt.Sprintf("%d:%02d:%02d", n/3600, n/60%60, n%60)
}

// sumOf is the content of the file at path, read again only when its
// size or its time changed.
func (s *Store) sumOf(ctx context.Context, path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", errors.Wrap(err, ErrFile, "the recording cannot be read")
	}
	s.mu.Lock()
	d, seen := s.sums[path]
	s.mu.Unlock()
	if seen && d.of(info) {
		return d.sum, nil
	}
	if d, err = sumFile(ctx, path); err != nil {
		return "", err
	}
	s.mu.Lock()
	if len(s.sums) >= maxSums {
		clear(s.sums)
	}
	s.sums[path] = d
	s.mu.Unlock()
	return d.sum, nil
}

// sumFile reads the regular file at path whole for its digest.
func sumFile(ctx context.Context, path string) (digest, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() { // a pipe would hold the open
		return digest{}, errors.New(ErrFile, "the recording is not a file there")
	}
	f, err := os.Open(path) // #nosec G304 -- a file the caller may read, for its digest
	if err != nil {
		return digest{}, errors.Wrap(err, ErrFile, "the recording cannot be read")
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, reader{ctx, f}); err != nil {
		return digest{}, errors.Wrap(err, ErrFile, "the recording cannot be read")
	}
	return digest{size: info.Size(), changed: info.ModTime(), sum: hex.EncodeToString(h.Sum(nil))}, nil
}

// reader reads r until ctx ends.
type reader struct {
	ctx context.Context
	r   io.Reader
}

func (r reader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

// kept is the text kept of the content sum.
func (s *Store) kept(sum string) (string, bool) {
	root, err := os.OpenRoot(s.cfg.Dir)
	if err != nil {
		return "", false
	}
	defer func() { _ = root.Close() }()
	data, err := atomicfile.Read(root, sum+".txt", maxText)
	if err != nil {
		return "", false
	}
	now := time.Now()
	_ = root.Chtimes(sum+".txt", now, now) // read: kept longer (sweep)
	return string(data), true
}

// keep writes the text of the content sum, an empty one too.
func (s *Store) keep(sum, text string) error {
	if err := os.MkdirAll(s.cfg.Dir, 0o700); err != nil {
		return errors.Wrap(err, ErrStore, "cannot make the texts' folder")
	}
	root, err := os.OpenRoot(s.cfg.Dir)
	if err != nil {
		return errors.Wrap(err, ErrStore, "cannot open the texts' folder")
	}
	defer func() { _ = root.Close() }()
	if err := atomicfile.Write(root, sum+".txt", []byte(text)); err != nil {
		return errors.Wrap(err, ErrStore, "cannot keep the text")
	}
	return nil
}

// sweep removes the texts not read for keepUnread: the text of a
// recording deleted long ago do not outlive it for ever; and the folders
// a conversion cut short left.
func (s *Store) sweep(now time.Time) {
	entries, err := os.ReadDir(s.cfg.Dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		age, at := now.Sub(info.ModTime()), filepath.Join(s.cfg.Dir, e.Name())
		switch {
		case info.IsDir() && age > keepWork:
			_ = os.RemoveAll(at)
		case info.Mode().IsRegular() && age > keepUnread:
			_ = os.Remove(at)
		}
	}
}
