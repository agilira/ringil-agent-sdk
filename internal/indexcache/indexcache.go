// Package indexcache keeps an index file as read, for as long as the
// file is the same: a store read at each request (a picture shown, each
// range of a video) reads and decodes it only when it changed, under no
// lock (11/12: every media request queued on the store's lock).
//
// The file must be written by replacing it (atomicfile.Write: a new file
// renamed over the old), so that a read never sees half of one, and a
// write is a new file: its identity tells it from the one kept.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0
package indexcache

import (
	"os"
	"sync"

	"github.com/agilira/ringil-agent-sdk/internal/filestamp"
)

// Cache keeps one file's decoded value. Its zero value is ready. The
// value is shared: its callers read it, never change it.
type Cache[T any] struct {
	mu   sync.Mutex
	info os.FileInfo // the file the value was read from
	val  T
}

// Get is the value of name in root: the one kept while the file is the
// same one (same file, modification time and size), else read anew by
// read and kept. A file not there is read (read says what that is) and
// not kept.
func (c *Cache[T]) Get(root *os.Root, name string, read func() (T, error)) (T, error) {
	info, err := root.Stat(name)
	if err != nil {
		return read()
	}
	c.mu.Lock()
	if c.info != nil && same(c.info, info) {
		v := c.val
		c.mu.Unlock()
		return v, nil
	}
	c.mu.Unlock()
	// read after the stat: replaced meanwhile, the value is of a newer
	// file than info, and the next Get, seeing that newer file, reads it
	// again (never an older value kept as the newer)
	v, err := read()
	if err != nil {
		return v, err
	}
	c.mu.Lock()
	c.info, c.val = info, v
	c.mu.Unlock()
	return v, nil
}

// same says whether a and b are the same file, unchanged: its stamp
// too, not its time and size alone (an inode taken again by the next
// write, within a coarse tick).
func same(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && filestamp.Of(a) == filestamp.Of(b)
}
