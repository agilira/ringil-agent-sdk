//go:build unix

// docopen_unix_test.go: an open FIFO is refused, never opened to block
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// Regression: a FIFO open beside the chat is refused at once, never
// opened (it would block until a writer came).
func TestOpenFifoRefused(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "pipe.mp3")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	if desc, parts := describeNonTextual(artifact.Artifact{Path: fifo, Kind: artifact.Audio}, seeing{audio: true}); len(parts) != 0 || !strings.Contains(desc, "not said here") {
		t.Fatalf("fifo accepted: %q %+v", desc, parts)
	}
	if _, ok := readBounded(fifo, maxOpenAudio); ok {
		t.Fatal("readBounded accepted a FIFO")
	}
}
