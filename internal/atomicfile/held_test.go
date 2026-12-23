// held_test.go: a file another program holds for a moment
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package atomicfile

import (
	"errors"
	"os"
	"testing"
	"time"
)

// A file another program has open for a moment, as an antivirus does, is
// replaced once it lets it go (CI 24/12).
func TestWriteOverAFileHeld(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := Write(root, "x.json", []byte("old")); err != nil {
		t.Fatal(err)
	}
	held, err := os.Open(root.Name() + "/x.json")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(200 * time.Millisecond)
		_ = held.Close()
	}()
	if err := Write(root, "x.json", []byte("new")); err != nil {
		t.Fatal(err)
	}
	if got, err := root.ReadFile("x.json"); err != nil || string(got) != "new" {
		t.Errorf("%q %v", got, err)
	}
}

// Any other failure is said at once, not tried again.
func TestRetryOnlyWhatIsHeld(t *testing.T) {
	tries, no := 0, errors.New("no")
	if err := Retry(func() error { tries++; return no }); !errors.Is(err, no) || tries != 1 {
		t.Errorf("%v after %d tries", err, tries)
	}
}
