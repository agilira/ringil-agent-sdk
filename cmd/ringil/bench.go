// bench.go: where commands work on the user's files, on copies of them
//
// The commands the model runs for a job never see the user's folder: they are
// given a folder of their own, the bench, with copies of the user's files that
// are of the job (benchgives.go), and what they make is brought back
// (benchbrings.go), never over a file that is there. To hide from them the
// rest of the folder instead was tried first: every program that saved a file
// meanwhile, every folder of thousands of photos, was a way round or a command
// refused (two audits, 31/12).
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/sandbox"
	"github.com/agilira/ringil-agent-sdk/tools/bash"
)

const (
	// maxHeld bounds the bytes copied on a bench, and of a file made there.
	maxHeld = 20 << 30
	// benchLife is how long a bench stays with no command.
	benchLife = 10 * time.Minute
	// benchLeft is how old one is that a run left behind.
	benchLeft = 2 * time.Hour
)

// bench is one request's, its commands one at a time. All that Ringil itself
// does there goes through root: a link a command made, or that came out of an
// archive, leads nowhere else (audit 31/12: a file of the user's outside the
// folder was written so).
type bench struct {
	mu    sync.Mutex
	dir   string
	root  *os.Root
	shell *bash.Shell
	bash  agent.Tool
	born  time.Time
	used  atomic.Int64 // when it was last at work, in Unix nanoseconds

	pythons map[string]*pythonOf // by the run of the agent whose it is
	rest    *time.Timer          // stops them when nothing more is asked of them

	given  map[string]*lent       // the user's files, by their path on the bench
	at     map[string]string      // what commands made, by its path on the bench: where it is in the user's folder
	made   map[string]os.FileInfo // the same, by that place, as it was left there
	over   map[string]fileStamp   // of those that took another name there: the user's own of that name, as it was
	gone   map[string]bool        // what commands took away: given again only if named
	others map[string]fileStamp   // the user's files that are not of the jobs
	jobs   int                    // how many jobs others was found with
	held   int64                  // the bytes copied
	told   map[string]bool        // what the model was told: once is enough
}

// lent is a file of the user's copied on the bench.
type lent struct {
	from    string    // its real path
	was, is fileStamp // it, and the copy, when it was made
}

// windowsWork is the folder in the home that holds the benches on Windows.
const windowsWork = ".ringil-work"

// benchRoot is the folder of all benches. On Windows the sandbox takes no
// folder in AppData, where the caches are; nor is it in a folder named
// ringilDir, that the file tools never read (1/1).
func benchRoot() (string, error) {
	base, err := os.UserCacheDir()
	if runtime.GOOS == "windows" {
		if base, err = os.UserHomeDir(); err == nil {
			base = filepath.Join(base, windowsWork)
		}
	} else {
		base = filepath.Join(base, "ringil")
	}
	if err != nil {
		return "", errors.Wrap(err, ErrTerminal, "no folder for commands")
	}
	root := filepath.Join(base, "bench")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", errors.Wrap(err, ErrTerminal, "no folder for commands")
	}
	return root, nil
}

// newBench is an empty one; asked, the user named the program to use.
func (c *cli) newBench(ctx context.Context, asked bool) (*bench, error) {
	all, err := benchRoot()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(all, "b-")
	if err != nil {
		return nil, errors.Wrap(err, ErrTerminal, "no folder for commands")
	}
	b, err := c.benchIn(ctx, pathsec.Real(dir), asked)
	if err != nil {
		_ = os.RemoveAll(dir) // ours, empty
	}
	return b, err
}

func (c *cli) benchIn(ctx context.Context, dir string, asked bool) (*bench, error) {
	box, err := c.newSandbox()
	if err != nil {
		box = nil // every command is confirmed
	}
	cfg := bash.Config{Dir: dir, Sandbox: box, Read: benchReads(c.homeOr(), bash.ReadDefaults()), Proxy: c.network, Confirm: c.confirmCommand, Limits: sandbox.Limits{FileSize: maxHeld}}
	if base, err := c.configDir(); err == nil {
		cfg.Never = []string{filepath.Join(base, "ringil")}
	}
	c.ownPrograms(ctx, &cfg, asked)
	sh, err := bash.New(cfg)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.Wrap(err, ErrTerminal, "no folder for commands")
	}
	_ = root.MkdirAll(workDir, 0o700) // there for who is told of it
	b := &bench{dir: dir, born: time.Now(), root: root, shell: sh, bash: sh.Tools()[0], pythons: map[string]*pythonOf{},
		given: map[string]*lent{}, at: map[string]string{}, made: map[string]os.FileInfo{}, over: map[string]fileStamp{}, gone: map[string]bool{}, told: map[string]bool{}, others: map[string]fileStamp{}}
	b.touch()
	return b, nil
}

// benchReads are, of all, what programs are made of: in the home only what
// really is in a hidden folder, not a link's to the user's own, nor who they
// are for git; and what was installed for them alone.
func benchReads(home string, all []string) []string {
	if home == "" {
		return all
	}
	out := slices.DeleteFunc(all, func(p string) bool {
		rel, err := filepath.Rel(pathsec.Real(home), pathsec.Real(p))
		in := err == nil && filepath.IsLocal(rel)
		return in && (!strings.HasPrefix(rel, ".") || strings.Contains(rel, "git"))
	})
	if lib := filepath.Join(home, ".local", "lib"); isDir(lib) {
		out = append(out, lib)
	}
	return out
}

// sweepBenches takes away those of a run that did not end well.
func sweepBenches() {
	root, err := benchRoot()
	if err != nil {
		return
	}
	all, _ := os.ReadDir(root)
	for _, d := range all {
		if info, err := d.Info(); err == nil && time.Since(info.ModTime()) > benchLeft {
			_ = os.RemoveAll(filepath.Join(root, d.Name())) // #nosec G703 -- a folder of ours, listed in ours
		}
	}
}

// touch says the bench is at work.
func (b *bench) touch() {
	now := time.Now()
	b.used.Store(now.UnixNano())
	_ = os.Chtimes(b.dir, now, now)
}

// idle is for how long nothing was done on it.
func (b *bench) idle() time.Duration { return time.Since(time.Unix(0, b.used.Load())) }

func (b *bench) close() error {
	b.stopPython()
	err := b.shell.Close()
	_ = b.root.Close()
	if rerr := os.RemoveAll(b.dir); err == nil && rerr != nil {
		err = errors.Wrap(rerr, ErrTerminal, "the folder of the commands is still there")
	}
	return err
}

func (c *cli) homeOr() string {
	if c.home == nil {
		return ""
	}
	home, _ := c.home()
	return home
}

// copyIn copies the file at from on the bench, as rel, with its date: commands
// put photos in order by it.
func (b *bench) copyIn(ctx context.Context, from, rel string) error {
	in, err := os.Open(from) // #nosec G304 -- a file the file tools' rules let read
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if err := b.root.MkdirAll(filepath.Dir(rel), 0o700); err != nil {
		return err
	}
	_ = b.root.Remove(rel) // a link there would be written through
	out, err := b.root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	for err == nil {
		if err = ctx.Err(); err == nil {
			_, err = io.CopyN(out, in, 64<<20) // by the system itself, where it can
		}
	}
	if cerr := out.Close(); err == io.EOF {
		err = cerr
	}
	if err != nil {
		return err
	}
	return b.root.Chtimes(rel, time.Now(), info.ModTime())
}

// maxCode is the largest code whose paths are looked at.
const maxCode = 1 << 20

// codeAt is the text of the file rel of the bench, if it is code.
func (b *bench) codeAt(rel string) (string, bool) {
	info, err := b.root.Lstat(rel)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxCode || kindOfFile(filepath.Join(b.dir, rel)) != "" {
		return "", false
	}
	data, err := b.root.ReadFile(rel)
	return string(data), err == nil && !strings.ContainsRune(string(data), 0)
}

func stampAt(path string) fileStamp {
	info, err := os.Lstat(path)
	if err != nil {
		return fileStamp{}
	}
	return leftAs(info)
}

// there are the files on the bench, but Python's own (pyLibs); the other hidden
// ones only if all.
func (b *bench) there(all bool) map[string]fileStamp {
	out := map[string]fileStamp{}
	_ = filepath.WalkDir(b.dir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return skipEntry(d)
		case p == b.dir:
		case p == filepath.Join(b.dir, pyLibs), !all && unlisted(p):
			return skipEntry(d)
		case d.Type().IsRegular():
			if info, err := d.Info(); err == nil {
				rel, _ := filepath.Rel(b.dir, p)
				out[rel] = leftAs(info)
			}
		}
		return nil
	})
	return out
}

func unlisted(path string) bool {
	name := filepath.Base(path)
	return strings.HasPrefix(name, ".") || unlistedDirs[name] || exists(filepath.Join(path, "pyvenv.cfg"))
}

// keep takes off the bench all files but those, and what is no result.
func (b *bench) keep(those func(rel string) bool) {
	for rel := range b.there(true) {
		if !those(rel) && !inWork(rel) {
			_ = b.root.Remove(rel)
			delete(b.given, rel)
			delete(b.at, rel)
		}
	}
}
