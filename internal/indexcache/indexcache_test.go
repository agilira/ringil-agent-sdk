// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package indexcache

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
)

// fixture is a directory with its root and a reader of index.json that
// counts its reads ("" for a file not there).
type fixture struct {
	root  *os.Root
	reads int
	read  func() (string, error)
	cache Cache[string]
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	f := &fixture{root: root}
	f.read = func() (string, error) {
		f.reads++
		b, err := os.ReadFile(filepath.Join(dir, "index.json"))
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return string(b), err
	}
	return f
}

// get is the value, which must be want.
func (f *fixture) get(t *testing.T, want string) {
	t.Helper()
	if v, err := f.cache.Get(f.root, "index.json", f.read); err != nil || v != want {
		t.Fatalf("%q %v, want %q", v, err, want)
	}
}

func (f *fixture) write(t *testing.T, content string) {
	t.Helper()
	if err := atomicfile.Write(f.root, "index.json", []byte(content)); err != nil {
		t.Fatal(err)
	}
}

// The value is read once while the file is the same, again once it is
// replaced (of the same size too); a file not there is never kept.
func TestCache(t *testing.T) {
	f := newFixture(t)
	f.get(t, "")
	f.get(t, "")
	for _, content := range []string{"one", "two", "tre"} {
		f.write(t, content)
		for range 3 {
			f.get(t, content)
		}
	}
	if f.reads != 2+3 {
		t.Fatalf("%d reads, want one per file", f.reads)
	}
}

// A read failed is said, and never kept.
func TestCacheFailedRead(t *testing.T) {
	f := newFixture(t)
	f.write(t, "four")
	failed := errors.New("damaged")
	if _, err := f.cache.Get(f.root, "index.json", func() (string, error) { return "", failed }); !errors.Is(err, failed) {
		t.Fatal(err)
	}
	f.get(t, "four")
}
