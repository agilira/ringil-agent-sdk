// projectscan_test.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"runtime"
	"testing"

	"github.com/agilira/ringil-agent-sdk/gitrepo"
)

// A run's start reads git anew when it is quick; when it is not, the last
// scan from the same commit, not fresh, or none: the run goes without,
// never waits.
func TestScanFor(t *testing.T) {
	folder, first, head := twoCommits(t)
	if s, fresh := scanFor(folder, first); s == nil || !fresh || s.head != head || len(s.ch.Commits) != 1 || s.diffs["b.md"] == "" {
		t.Fatalf("a quick scan: %+v", s)
	}
	// a scan going from another commit: this one starts after it, quick
	<-rescan(folder, head)
	if s, fresh := scanFor(folder, first); s == nil || !fresh || s.since != first {
		t.Fatalf("after one from another commit: %+v", s)
	}
	slowScan(t, folder, first, head)
}

// slowScan: with a scan going that does not end in time, the last one
// from the same commit, not fresh; none from another.
func slowScan(t *testing.T, folder, first, head string) {
	t.Helper()
	v, _ := changesScans.Load(folder)
	slot := v.(*scanSlot)
	slot.mu.Lock()
	slot.running, slot.runningSince = make(chan struct{}), first // a scan that does not end in time
	slot.mu.Unlock()
	if s, fresh := scanFor(folder, first); s == nil || fresh || s.head != head {
		t.Fatal("a slow scan: the last one, from the same commit, not fresh")
	}
	slot.mu.Lock()
	slot.runningSince = head
	slot.mu.Unlock()
	if s, _ := scanFor(folder, head); s != nil {
		t.Fatalf("a slow scan, none from that commit: %+v", s)
	}
	forgetScans(folder)
	if _, ok := changesScans.Load(folder); ok {
		t.Fatal("a folder forgotten is kept")
	}
}

// Git failing (a file it cannot read) is no scan: never "nothing changed",
// which would move the run's start past what was not told.
func TestScanFails(t *testing.T) {
	folder, first, _ := twoCommits(t)
	writeTexts(t, folder, map[string]string{"sub/c.md": "c\n"})
	// a folder no one can read: Windows has no such mode (CI 11/12), root reads it all the same
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		if err := os.Chmod(folder+"/sub", 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(folder+"/sub", 0o700) })
		if s := scanChanges(folder, first); s != nil {
			t.Fatalf("a scan git could not do: %+v", s)
		}
	}
	if s := scanChanges(t.TempDir(), ""); s != nil {
		t.Fatal("a folder with no repository scanned")
	}
}

// twoCommits is a folder with two commits of the person's: the first's
// hash, and the head.
func twoCommits(t *testing.T) (folder, first, head string) {
	t.Helper()
	folder = scanKey(t.TempDir())
	writeTexts(t, folder, map[string]string{"a.md": "a\n"})
	theirCommit(t, folder, "a.md")
	first, _ = gitrepo.Head(folder)
	writeTexts(t, folder, map[string]string{"b.md": "b\n"})
	theirCommit(t, folder, "b.md")
	head, _ = gitrepo.Head(folder)
	return folder, first, head
}
