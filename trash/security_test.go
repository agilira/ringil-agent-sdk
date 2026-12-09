// security_test.go: fuzz and boundaries of the trash's records
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build unix && !darwin

package trash

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Whatever a file is named, its info is three lines, and its Path reads
// back as the path.
func FuzzTrashInfo(f *testing.F) {
	for _, s := range []string{"/a/b.md", "/a/b\nPath=/etc/passwd", "/a/%41", "/a/ü ?#.txt", "/a/\r\x00"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, path string) {
		got := trashInfo(path, time.Now())
		lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
		if len(lines) != 3 || !strings.HasPrefix(lines[1], "Path=") {
			t.Fatalf("%q -> %q", path, got)
		}
		back, err := url.PathUnescape(strings.TrimPrefix(lines[1], "Path="))
		if err != nil || back != path {
			t.Fatalf("%q -> %q %v", path, back, err)
		}
	})
}

// A name taken is never taken again, and the trash's names stay in it.
func TestClaimNeverShares(t *testing.T) {
	files, info := t.TempDir(), t.TempDir()
	seen := map[string]bool{}
	for range 5 {
		name, f, err := claim(files, info, "a.txt")
		if err != nil || seen[name] || filepath.Base(name) != name {
			t.Fatalf("%q %v", name, err)
		}
		_ = f.Close()
		seen[name] = true
	}
	// a name in files/ without its info is taken too
	if err := os.WriteFile(filepath.Join(files, "b.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if name, f, err := claim(files, info, "b.txt"); err != nil || name != "b.2.txt" {
		t.Fatalf("%q %v", name, err)
	} else {
		_ = f.Close()
	}
}
