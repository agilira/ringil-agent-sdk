// stamps.go: a checkout's files with a time of their content's own
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build ignore

// Go keeps a package's test result and does not run it again when nothing
// it is made of, or read, has changed: a file read by a test has changed
// when its time or its size has. A checkout gives every file the time of
// the checkout, so on CI every result was lost. Here each file and folder
// gets a time made from its content's hash: the same content, the same
// time; another content, another.
package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func main() {
	out, err := exec.Command("git", "ls-tree", "-r", "-t", "-z", "HEAD").Output()
	if err != nil {
		stop(err)
	}
	n := 0
	for _, entry := range bytes.Split(bytes.TrimSuffix(out, []byte{0}), []byte{0}) {
		about, path, ok := strings.Cut(string(entry), "\t")
		fields := strings.Fields(about) // mode, kind, hash
		if !ok || len(fields) != 3 || len(fields[2]) < 15 {
			stop(fmt.Errorf("git said %q", entry))
		}
		if fields[0] == "120000" || fields[1] == "commit" {
			continue // a link has the time of what it points to
		}
		// to the nanosecond, for two contents never to share one; whole
		// hundreds, which is what NTFS keeps
		hash, err := strconv.ParseInt(fields[2][:15], 16, 64)
		if err != nil {
			stop(err)
		}
		const span = int64(20 * 365 * 24 * time.Hour / 100)
		at := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(hash%span) * 100)
		if err := os.Chtimes(path, at, at); err != nil {
			stop(err)
		}
		n++
	}
	fmt.Println(n, "files and folders stamped")
}

func stop(err error) {
	fmt.Fprintln(os.Stderr, "stamps:", err)
	os.Exit(1)
}
