// memoryroot.go: where the memory is, and the state held alone
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"path/filepath"
)

// memoryRoot is the folder of the memory: memory_store.dir, else memory in
// ringil's config directory. It holds the user's memory (a SQLite file
// with the sqlite store), its files (notes/) and the chats' own (chats/).
func (c *cli) memoryRoot() (string, error) {
	if d := c.conf().Memory.Dir; d != "" {
		return d, nil
	}
	return c.defaultMemoryRoot()
}

func (c *cli) defaultMemoryRoot() (string, error) {
	base, err := c.configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "ringil", "memory"), nil
}

// memoryRootOr is the memory's folder (the one chosen for it, if one is),
// else def.
func (c *cli) memoryRootOr(def string) string {
	if mem, err := c.memoryRoot(); err == nil {
		return mem
	}
	return def
}

// dropEmpty removes key when nothing is left under it.
func dropEmpty(ed *edit, key string) {
	if m, ok := ed.w.GetValue(key).(map[string]interface{}); ok && len(m) == 0 {
		ed.set(key, nil)
	}
}
