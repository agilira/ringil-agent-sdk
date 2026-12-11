// projectscan.go: what changed in a project's folder, read in the background
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"path/filepath"
	"sync"
	"time"

	"github.com/agilira/ringil-agent-sdk/gitrepo"
	"github.com/agilira/ringil-agent-sdk/pathsec"
)

// scanWait is how long a run's start waits for a scan: a folder git reads
// in less is told as it is now; a bigger one is told as its last scan
// found it, or at the next message (10/12: git alone, no model, never in
// the person's way).
const scanWait = time.Second

// scanKept bounds the files not committed a scan keeps: a folder of
// thousands is told by the first and a count.
const scanKept = 1000

// scansAtOnce bounds the folders read at once: projects opened in a row
// do not read all their folders together.
var scansAtOnce = make(chan struct{}, 2)

// changesScan is what git says changed in a project's folder since a
// commit: the commits, the files not committed, the documents' lines.
type changesScan struct {
	since     string
	head      string // the commit the scan read up to, or before
	ch        gitrepo.Since
	looseMore int               // files not committed beyond those kept
	ours      bool              // a repository Ringil made
	diffs     map[string]string // a document's changed lines, by path
}

// scanSlot keeps a folder's last scan and the one going, if any.
type scanSlot struct {
	mu           sync.Mutex
	last         *changesScan
	running      chan struct{} // closed when the scan going ends
	runningSince string
}

var changesScans sync.Map // folder's real path → *scanSlot

// scanKey is folder as scans are kept by: its real path.
func scanKey(folder string) string { return pathsec.Real(filepath.Clean(folder)) }

// forgetScans drops what is kept of folder: a project gone, or moved.
func forgetScans(folder string) { changesScans.Delete(scanKey(folder)) }

// rescan starts, in the background, a scan of folder since: its end. One
// going since that commit is that one; since another, this starts after it.
func rescan(folder, since string) <-chan struct{} {
	v, _ := changesScans.LoadOrStore(folder, &scanSlot{})
	s := v.(*scanSlot)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running != nil {
		if s.runningSince == since {
			return s.running
		}
		going, done := s.running, make(chan struct{})
		go func() {
			<-going
			<-rescan(folder, since)
			close(done)
		}()
		return done
	}
	done := make(chan struct{})
	s.running, s.runningSince = done, since
	go func() {
		scansAtOnce <- struct{}{}
		got := scanChanges(folder, since)
		<-scansAtOnce
		s.mu.Lock()
		if got != nil { // git failing now: the last one stays
			s.last = got
		}
		s.running = nil
		s.mu.Unlock()
		close(done)
	}()
	return done
}

// scanFor is a scan of folder since for a run's start, and whether it is
// fresh: a new one when git reads the folder within scanWait, else the
// last one kept; nil when there is none since that commit, the run going
// without.
func scanFor(folder, since string) (*changesScan, bool) {
	fresh := false
	select {
	case <-rescan(folder, since):
		fresh = true
	case <-time.After(scanWait):
	}
	v, ok := changesScans.Load(folder)
	if !ok {
		return nil, false
	}
	s := v.(*scanSlot)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last == nil || s.last.since != since {
		return nil, false
	}
	return s.last, fresh && s.running == nil
}

// scanChanges reads what changed in folder since, from git alone; nil
// when git cannot say (no repository, a file unreadable, an index being
// written): what is not read is told later, never passed over.
func scanChanges(folder, since string) *changesScan {
	head, err := gitrepo.Head(folder) // before the changes: a commit in between is told twice, never lost
	if err != nil {
		return nil
	}
	ch, err := gitrepo.Changed(folder, since, changedCommits)
	if err != nil {
		return nil
	}
	s := &changesScan{since: since, head: head, ch: ch, diffs: map[string]string{}}
	if len(ch.Worktree) > scanKept {
		s.looseMore = len(ch.Worktree) - scanKept
		s.ch.Worktree = ch.Worktree[:scanKept:scanKept]
	}
	s.ours, _ = gitrepo.Ours(folder, projectMark)
	loose := s.ch.Worktree
	if !s.ours {
		loose = nil // the person's work in progress: by name only
	}
	docs := ownFirst(changedDocuments(s.ch, loose))
	for _, p := range docs[:min(len(docs), changedDocs)] {
		if d, err := gitrepo.FileDiff(folder, since, p, changedDiff); err == nil && d != "" {
			s.diffs[p] = d
		}
	}
	return s
}
