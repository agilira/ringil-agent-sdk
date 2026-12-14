// mainpage_unix_test.go: a work's main page, a FIFO among its files
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build unix

package serve

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// audit 14/12: a file that is not a plain one, named a page (a FIFO held
// the list), is never read nor the main page.
func TestMainPageNoFIFO(t *testing.T) {
	dir, files := pages(t, "b.html", ``, "c.html", `<a href="b.html">b</a>`)
	fifo := filepath.Join(dir, "a.html")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skip(err)
	}
	files = append(files, artifact.Artifact{Path: fifo, Kind: artifact.HTML})
	done := make(chan string, 1)
	go func() { done <- mainPage(files, pagesRead) }()
	select {
	case got := <-done:
		if got != filepath.Join(dir, "b.html") {
			t.Fatalf("with a FIFO: %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a FIFO held it")
	}
}
