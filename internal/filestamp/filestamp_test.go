// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package filestamp

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func stamp(t *testing.T, p string) string {
	t.Helper()
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return Of(info)
}

// The same file unchanged has one stamp; rewritten with the same size
// and its time set back, another (where the system says the change).
func TestStamp(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a")
	if err := os.WriteFile(p, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := stamp(t, p)
	if stamp(t, p) != before {
		t.Fatal("the same file, two stamps")
	}
	info, _ := os.Stat(p)
	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(p, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if changed(info) != "" && stamp(t, p) == before {
		t.Fatal("rewritten, its time set back: the same stamp")
	}
}
