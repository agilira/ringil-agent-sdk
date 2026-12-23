// hidden_key_test.go: the key of the marks, made once and whole
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestAgainMarksKeyAtOnce(t *testing.T) {
	bad := 0
	for range 60 {
		dir := t.TempDir()
		file := func() (string, error) { return filepath.Join(dir, "d", "marks.key"), nil }
		marks := make([]string, 8)
		var wg sync.WaitGroup
		for i := range marks {
			wg.Add(1)
			go func() {
				defer wg.Done()
				marks[i], _ = (&cli{hidden: newHiding(file)}).filter().Text(fakeKey)
			}()
		}
		wg.Wait()
		for _, m := range marks {
			if m != marks[0] {
				bad++
				break
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d times in 60 two ringils starting together make different marks", bad)
	}
}

func TestAgainMarksKeyBroken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "marks.key")
	if err := os.WriteFile(path, nil, 0o600); err != nil { // the disk was full, the machine went off
		t.Fatal(err)
	}
	file := func() (string, error) { return path, nil }
	a, _ := (&cli{hidden: newHiding(file)}).filter().Text(fakeKey)
	b, _ := (&cli{hidden: newHiding(file)}).filter().Text(fakeKey)
	if a != b {
		t.Errorf("an empty marks.key is never made again: %s then %s", a, b)
	}
}
