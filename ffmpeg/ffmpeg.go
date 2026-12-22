// ffmpeg.go: ffmpeg run on files no one vouches for, shut in the sandbox
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package ffmpeg runs ffmpeg on a person's files, which anyone may have
// made: a recording sent, a video found on the web. A media parser is
// where such files attack, so ffmpeg never runs on the host as it is:
// only in the sandbox (package sandbox), with no network, seeing its own
// executable and the one file it reads, both read-only, and writing in
// one folder of its own, under bounds of time, memory and size; where
// there is no sandbox it does not run (ErrUnavailable), never unconfined.
// Its arguments are this package's alone, the file it reads always named
// "input" in a folder of its own: nothing a person typed reaches its
// command line. The executable is the component's (package component),
// built without network protocols; the sandbox shuts the network all
// the same.
package ffmpeg

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/sandbox"
)

// Error codes.
const (
	// ErrUnavailable: no ffmpeg, or no sandbox to run it in.
	ErrUnavailable errors.ErrorCode = "FFMPEG_UNAVAILABLE"
	// ErrInput: the file is not media ffmpeg reads, or has no stream of
	// the kind asked.
	ErrInput errors.ErrorCode = "FFMPEG_INPUT"
	// ErrRun: ffmpeg failed, or went past its bounds.
	ErrRun errors.ErrorCode = "FFMPEG_RUN"
)

// Bounds of one run.
const (
	// maxInput bounds the file read: a long video at most.
	maxInput = 4 << 30
	// runTimeout bounds one run in time.
	runTimeout = 15 * time.Minute
	// maxOutput bounds what a run writes, each file and all together.
	maxOutput = 512 << 20
	// maxStderr bounds what is kept of ffmpeg's messages.
	maxStderr = 4 << 20 // a book of a thousand chapters names each
)

// Runner runs one ffmpeg executable in a sandbox.
type Runner struct {
	// Bin is the executable: the component's, installed and verified.
	// It should sit in a directory of its own: filepath.Dir(Bin) is
	// mounted read-only when it is outside the sandbox's reserved paths.
	Bin string
	// Box is the sandbox; nil is this platform's (sandbox.New).
	Box sandbox.Sandbox
	// Work is where each run's folders are made; "" is the system's
	// temporary folder.
	Work string
}

// withInput prepares one sandboxed workspace for in with a single
// runTimeout covering everything fn runs.
func (r Runner) withInput(ctx context.Context, in string, fn func(ctx context.Context, box sandbox.Sandbox, inDir, outDir, input string) error) error {
	box, err := r.box()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	dir, err := os.MkdirTemp(r.Work, "ffmpeg-")
	if err != nil {
		return errors.Wrap(err, ErrRun, "cannot make ffmpeg's folder")
	}
	defer func() { _ = os.RemoveAll(dir) }()
	inDir, outDir := filepath.Join(dir, "in"), filepath.Join(dir, "out")
	input, err := placeInput(in, inDir)
	if err != nil {
		return err
	}
	if err := os.Mkdir(outDir, 0o700); err != nil {
		return errors.Wrap(err, ErrRun, "cannot make ffmpeg's folder")
	}
	return fn(ctx, box, inDir, outDir, input)
}

// run is ffmpeg run on the file at in, once for each of cmds (its
// arguments, given the input's path), all writing in the folder out, which
// is where they run. One that fails does not undo the others (a damaged
// file read where it can be): the first failure is the answer when none
// succeeds. The file is linked (or copied) into a folder
// of its own, which ffmpeg sees read-only. It gives ffmpeg's messages,
// and done, which removes the folders: the caller reads out first.
func (r Runner) run(ctx context.Context, in string, cmds ...func(input string) []string) (out, said string, done func(), err error) {
	box, err := r.box()
	if err != nil {
		return "", "", nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	dir, err := os.MkdirTemp(r.Work, "ffmpeg-")
	if err != nil {
		cancel()
		return "", "", nil, errors.Wrap(err, ErrRun, "cannot make ffmpeg's folder")
	}
	done = func() {
		cancel()
		_ = os.RemoveAll(dir)
	}
	inDir, out := filepath.Join(dir, "in"), filepath.Join(dir, "out")
	input, err := placeInput(in, inDir)
	if err == nil {
		err = os.Mkdir(out, 0o700)
	}
	if err == nil {
		said, err = r.startAll(ctx, box, inDir, out, input, cmds)
	}
	if err != nil {
		done()
		return "", "", nil, err
	}
	return out, said, done, nil
}

// startAll runs each of cmds in turn, as run says; time run out, or no
// sandbox, ends them all.
func (r Runner) startAll(ctx context.Context, box sandbox.Sandbox, inDir, outDir, input string, cmds []func(string) []string) (string, error) {
	var said string
	var failed error
	succeeded := false
	for _, args := range cmds {
		s, err := r.start(ctx, box, inDir, outDir, args(input))
		switch {
		case err == nil:
			said, succeeded = s, true
		case ctx.Err() != nil, errors.HasCode(err, ErrUnavailable):
			return "", err
		case failed == nil:
			failed = err
		}
	}
	if !succeeded {
		return "", failed
	}
	return said, nil
}

// box is the sandbox to run in, or ErrUnavailable: never none.
func (r Runner) box() (sandbox.Sandbox, error) {
	if r.Bin == "" {
		return nil, errors.New(ErrUnavailable, "ffmpeg is not installed")
	}
	if r.Box != nil {
		return r.Box, nil
	}
	box, err := sandbox.New()
	if err != nil {
		return nil, errors.Wrap(err, ErrUnavailable, "ffmpeg runs only in the sandbox, which this system does not give")
	}
	return box, nil
}

// placeInput puts the file at in into dir as "input" with its extension
// (ffmpeg guesses some formats by it): a hard link when it is a plain
// regular file (not a symlink) on Unix, else a copy, within maxInput.
func placeInput(in, dir string) (string, error) {
	linfo, lerr := os.Lstat(in)
	info, err := os.Stat(in)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New(ErrInput, "the file is not there")
	}
	if info.Size() > maxInput {
		return "", errors.New(ErrInput, "the file is too large (over 4 GiB)")
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", errors.Wrap(err, ErrRun, "cannot make ffmpeg's folder")
	}
	name := filepath.Join(dir, "input"+plainExt(in))
	// On Windows a hard link shares the file's permissions: granting the
	// sandbox the link would grant it the user's own file. A copy there.
	// Also copy when in is a symlink so we never link a dangling symlink
	// into the sandbox.
	if runtime.GOOS != "windows" && lerr == nil && linfo.Mode().IsRegular() && os.Link(in, name) == nil {
		return name, nil
	}
	return name, copyFile(in, name)
}

// plainExt is in's extension when it is a plain one (letters and digits,
// 8 at most), else none.
func plainExt(in string) string {
	ext := strings.ToLower(filepath.Ext(in))
	if len(ext) < 2 || len(ext) > 9 || strings.IndexFunc(ext[1:], func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) >= 0 {
		return ""
	}
	return ext
}

// copyFile copies the regular file at from to a new file at to, refusing
// files that grow past maxInput.
func copyFile(from, to string) error {
	src, err := os.Open(from) // #nosec G304 -- the file asked of us, read only
	if err != nil {
		return errors.Wrap(err, ErrInput, "the file cannot be read")
	}
	defer func() { _ = src.Close() }()
	if info, err := src.Stat(); err != nil || !info.Mode().IsRegular() {
		return errors.New(ErrInput, "the file is not there")
	}
	dst, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // #nosec G304 -- a new name in our folder
	if err != nil {
		return errors.Wrap(err, ErrRun, "cannot copy the file for ffmpeg")
	}
	n, err := io.Copy(dst, io.LimitReader(src, maxInput+1))
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return errors.Wrap(err, ErrRun, "cannot copy the file for ffmpeg")
	}
	if n > maxInput {
		return errors.New(ErrInput, "the file is too large (over 4 GiB)")
	}
	return nil
}

// start runs ffmpeg with args in box: its own folder and the input's
// read-only, out writable, no network, bounded. The caller bounds ctx.
func (r Runner) start(ctx context.Context, box sandbox.Sandbox, inDir, outDir string, args []string) (string, error) {
	var stderr bytes.Buffer
	mounts := []sandbox.Mount{{Source: inDir}, {Source: outDir, Writable: true}}
	if bin := filepath.Dir(r.Bin); !sandbox.Reserved(filepath.ToSlash(bin)) {
		mounts = append(mounts, sandbox.Mount{Source: bin})
	}
	p, err := box.Start(ctx, sandbox.Spec{
		Argv:    append([]string{r.Bin}, args...),
		Dir:     filepath.ToSlash(outDir),
		Mounts:  mounts,
		Network: sandbox.NoNetwork,
		Limits:  sandbox.Limits{Memory: 4 << 30, Processes: 256, CPU: runTimeout, FileSize: maxOutput, OpenFiles: 128},
		Stdin:   strings.NewReader(""),
		Stdout:  io.Discard,
		Stderr:  &limitedWriter{w: &stderr, left: maxStderr},
	})
	if err != nil {
		return "", errors.Wrap(err, ErrUnavailable, "ffmpeg could not be started in the sandbox")
	}
	if err := p.Wait(); err != nil {
		return "", runError(ctx, err, stderr.String())
	}
	return stderr.String(), nil
}

// runError says why a run failed: its time ran out, the input had no
// stream of the kind asked or was not media, or ffmpeg failed.
func runError(ctx context.Context, err error, said string) error {
	switch {
	case ctx.Err() != nil:
		return errors.Wrap(ctx.Err(), ErrRun, "ffmpeg took too long")
	case strings.Contains(said, "matches no streams"), strings.Contains(said, "does not contain any stream"):
		return errors.New(ErrInput, "the file has no stream of the kind asked")
	case strings.Contains(said, "Invalid data found"), strings.Contains(said, "could not find codec"), strings.Contains(said, "no decoder found"):
		return errors.New(ErrInput, "the file is not media ffmpeg reads, or it is damaged")
	}
	return errors.Wrap(err, ErrRun, "ffmpeg failed: "+lastLine(said))
}

// lastLine is the last line of s that says something.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// limitedWriter keeps the first left bytes written, and drops the rest.
type limitedWriter struct {
	w    io.Writer
	left int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.left > 0 {
		n := min(len(p), l.left)
		_, _ = l.w.Write(p[:n])
		l.left -= n
	}
	return len(p), nil
}
