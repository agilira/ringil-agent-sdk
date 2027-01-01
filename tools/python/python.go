// python.go: a session of Python, in the sandbox, that keeps what it worked out
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package python runs code in a Python that stays on between one piece of code
// and the next, in the sandbox: a table read once is there for all that is
// asked of it, and the charts drawn come back as pictures. It speaks with its
// host through its own two pipes, with no port open, on every system.
package python

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	stderrors "errors"
	"image"
	_ "image/png"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/picture"
	"github.com/agilira/ringil-agent-sdk/sandbox"
)

// Error codes.
const (
	// ErrStart: Python could not be started.
	ErrStart errors.ErrorCode = "PYTHON_START"
	// ErrStopped: Python was stopped, or ended, before the code did.
	ErrStopped errors.ErrorCode = "PYTHON_STOPPED"
)

// DefaultMaxOutput is the most text a piece of code gives back, in bytes.
const DefaultMaxOutput = 30_000

// maxAnswer bounds an answer: its text and its pictures.
const (
	maxAnswer   = 64 << 20
	maxPictures = 4
)

// Config is where a Session runs, and with what.
type Config struct {
	// Python is the program, a path of the host's.
	Python string
	// Sandbox runs it: there is no session outside of one.
	Sandbox sandbox.Sandbox
	// Dir is the folder the code works in, that it may write.
	Dir string
	// Mounts are the other folders it sees, its Python's among them.
	Mounts []sandbox.Mount
	// Env and Path are the environment's; Protected and Limits the sandbox's.
	// With PYTHONPYCACHEPREFIX in Env, a folder that stays, libraries open in a
	// fraction of the time.
	Env       map[string]string
	Path      []string
	Protected []string
	Limits    sandbox.Limits
	// MaxOutput bounds the text of an answer; default DefaultMaxOutput.
	MaxOutput int
}

// Result is what a piece of code gave.
type Result struct {
	// Text is what it wrote, the value of its last line, and its error.
	Text string
	// Failed: it ended with an error.
	Failed bool
	// Pictures are the charts it left open, PNG.
	Pictures [][]byte
	// Open are the files it holds open to write in that are not whole before it
	// closes them, by their paths from Dir: a workbook, an archive.
	Open []string
	// Fresh: Python was started for it, and holds nothing of before.
	Fresh bool
}

// Session is a Python that is started at the first code, and again after it
// was stopped; each piece of code starts in Dir. It is safe for concurrent use: one piece of code at a time.
type Session struct {
	cfg  Config
	turn chan struct{} // held by the code that runs

	mu     sync.Mutex // of what follows
	on     *running
	closed bool
}

// running is a Python that is on.
type running struct {
	asks    *os.File
	out     *io.PipeReader
	answers *bufio.Reader // of out
	said    *tail         // outside of any code: why it did not start, say
	stop    context.CancelFunc
	ended   chan struct{}
}

//go:embed session.py
var sessionCode string

// New is a session for cfg: nothing is started yet.
func New(cfg Config) *Session {
	cfg.MaxOutput = cmp.Or(cfg.MaxOutput, DefaultMaxOutput)
	return &Session{cfg: cfg, turn: make(chan struct{}, 1)}
}

// Run runs code. When ctx ends while it runs Python is stopped, with all it
// held; when ctx ends before its turn nothing is lost.
func (s *Session) Run(ctx context.Context, code string) (Result, error) {
	select {
	case s.turn <- struct{}{}:
		defer func() { <-s.turn }()
	case <-ctx.Done():
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	on, fresh, err := s.running()
	if err != nil {
		return Result{}, err
	}
	if fresh { // nothing of the code's: that it answers at all
		if _, _, err := on.ask(ctx, ""); err != nil {
			return Result{}, s.ended(ctx, on, err, ErrStart)
		}
	}
	r, leaked, err := on.ask(ctx, code)
	if err != nil {
		return Result{}, s.ended(ctx, on, err, ErrStopped)
	}
	if leaked {
		on.close()
		s.mu.Lock()
		s.on = nil
		s.mu.Unlock()
	}
	r.Fresh = fresh
	return r, nil
}

// ended puts away on, that gave err, and says why.
func (s *Session) ended(ctx context.Context, on *running, err error, code errors.ErrorCode) error {
	on.close()
	s.mu.Lock()
	s.on = nil
	s.mu.Unlock()
	if ctx.Err() != nil {
		return err
	}
	return errors.Wrap(err, code, strings.TrimSuffix("Python ended: "+on.said.String(), ": "))
}

// running is the Python that is on, started if none is: fresh then.
func (s *Session) running() (on *running, fresh bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, false, errors.New(ErrStopped, "the session is closed")
	}
	if s.on == nil {
		if s.on, err = s.start(); err != nil {
			return nil, false, err
		}
		fresh = true
	}
	return s.on, fresh, nil
}

// Close stops Python, and the code that runs: the session is over.
func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.on != nil {
		s.on.close()
	}
}

func (s *Session) start() (*running, error) {
	if s.cfg.Sandbox == nil {
		return nil, errors.New(ErrStart, "no sandbox for Python")
	}
	env := map[string]string{"PYTHONUTF8": "1", "MPLBACKEND": "Agg"}
	maps.Copy(env, s.cfg.Env)
	if env["PYTHONPYCACHEPREFIX"] == "" { // no place of its own for them: none beside the user's files
		env["PYTHONDONTWRITEBYTECODE"] = "1"
	}
	limits := s.cfg.Limits
	limits.Memory = cmp.Or(limits.Memory, 4<<30)  // half of what most computers have: the user's own programs are on too
	limits.CPU = cmp.Or(limits.CPU, 24*time.Hour) // of the session, not of a piece of code: Run's ctx bounds that
	in, asks, err := os.Pipe()                    // of the system's: one of ours would hold Wait until something is asked
	if err != nil {
		return nil, errors.Wrap(err, ErrStart, "Python was not started")
	}
	answers, out := io.Pipe()
	said := &tail{}
	ctx, stop := context.WithCancel(context.Background()) // it outlives the call that starts it
	p, err := s.cfg.Sandbox.Start(ctx, sandbox.Spec{
		Argv: []string{s.cfg.Python, "-P", "-c", sessionCode, strconv.Itoa(s.cfg.MaxOutput)},
		Dir:  filepath.ToSlash(s.cfg.Dir), Env: env, Path: slashed(s.cfg.Path),
		Mounts: append([]sandbox.Mount{{Source: s.cfg.Dir, Writable: true}}, s.cfg.Mounts...),
		Limits: limits, Protected: s.cfg.Protected,
		Stdin: in, Stdout: out, Stderr: said,
	})
	if err != nil {
		stop()
		_, _ = in.Close(), asks.Close()
		return nil, errors.Wrap(err, ErrStart, "Python was not started")
	}
	r := &running{asks: asks, out: answers, answers: bufio.NewReader(answers), said: said, stop: stop, ended: make(chan struct{})}
	go func() {
		defer close(r.ended)
		err := p.Wait()
		_ = out.CloseWithError(cmp.Or(err, io.EOF))
		_ = in.Close()
	}()
	return r, nil
}

// tail keeps the end of what is written to it.
type tail struct {
	mu   sync.Mutex
	kept []byte
}

const maxTail = 2000

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.kept = append(t.kept, p...)
	t.kept = t.kept[max(0, len(t.kept)-maxTail):]
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(sandbox.PlainOutput(strings.ToValidUTF8(string(t.kept), "")))
}

// slashed are paths as the sandbox names them.
func slashed(paths []string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = filepath.ToSlash(p)
	}
	return out
}

// ask gives code to Python and waits for its answer.
func (r *running) ask(ctx context.Context, code string) (Result, bool, error) {
	type answered struct {
		Result
		leaked bool
		err    error
	}
	got := make(chan answered, 1)
	go func() {
		res, leaked, err := r.exchange(code)
		got <- answered{res, leaked, err}
	}()
	select {
	case a := <-got:
		return a.Result, a.leaked, a.err
	case <-ctx.Done():
		r.close() // ends the exchange too
		<-got
		return Result{}, false, ctx.Err()
	}
}

func (r *running) exchange(code string) (Result, bool, error) {
	id := rand.Text()[:12]
	ask, err := json.Marshal(map[string]string{"id": id, "code": code})
	if err != nil {
		return Result{}, false, errors.Wrap(err, ErrStopped, "the code cannot be sent")
	}
	if _, err := r.asks.Write(append(ask, '\n')); err != nil {
		return Result{}, false, errors.Wrap(err, ErrStopped, "Python ended")
	}
	line, err := r.line()
	if err != nil {
		return Result{}, false, errors.Wrap(err, ErrStopped, "Python ended before the code did")
	}
	var a struct {
		ID       string   `json:"id"`
		Text     string   `json:"text"`
		Failed   bool     `json:"failed"`
		Pictures []string `json:"pictures"`
		Open     []string `json:"open"`
		Leaked   bool     `json:"leaked"`
	}
	if err := json.Unmarshal(line, &a); err != nil {
		return Result{}, false, errors.Wrap(err, ErrStopped, "Python's answer is not one")
	}
	if a.ID != id {
		return Result{}, false, errors.New(ErrStopped, "Python's answer is out of order")
	}
	out := Result{Text: a.Text, Failed: a.Failed, Open: a.Open}
	for _, p := range a.Pictures[:min(len(a.Pictures), maxPictures)] {
		if png, err := base64.StdEncoding.DecodeString(p); err == nil && validPNG(png) {
			out.Pictures = append(out.Pictures, png)
		}
	}
	return out, a.Leaked, nil
}

func validPNG(data []byte) bool {
	if len(data) == 0 || len(data) > agent.MaxImageBytes || !bytes.HasPrefix(data, []byte("\x89PNG")) {
		return false
	}
	c, format, err := image.DecodeConfig(bytes.NewReader(data))
	return err == nil && format == "png" && picture.Bounded(c)
}

// line is the next line of Python's, of maxAnswer at most.
func (r *running) line() ([]byte, error) {
	var out []byte
	for {
		part, err := r.answers.ReadSlice('\n')
		if len(out)+len(part) > maxAnswer {
			return nil, errors.New(ErrStopped, "the answer is too long")
		}
		out = append(out, part...)
		if !stderrors.Is(err, bufio.ErrBufferFull) {
			return out, err
		}
	}
}

// close stops Python and waits for it to have ended. Nobody reads its answers
// any more, and one under way would hold Wait.
func (r *running) close() {
	_, _ = r.asks.Close(), r.out.Close()
	r.stop()
	<-r.ended
}
