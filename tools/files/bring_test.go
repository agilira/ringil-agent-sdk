// bring_test.go: a file put in the user's folder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// savesMeanwhile saves the user's file once the new one is being written.
type savesMeanwhile struct {
	io.Reader
	path string
}

func (s savesMeanwhile) Read(p []byte) (int, error) {
	_ = os.WriteFile(s.path, []byte("salvato dall'utente"), 0o600)
	return s.Reader.Read(p)
}

func TestBringKeepsWhatIsSavedMeanwhile(t *testing.T) {
	dir := t.TempDir()
	ws, err := New(Config{Dirs: []string{dir}})
	if err != nil {
		t.Fatal(err)
	}
	none := func(string) bool { return false }
	real, _, err := ws.Bring(t.Context(), strings.NewReader("uno"), filepath.Join(dir, "a.txt"), none)
	if err != nil {
		t.Fatal(err)
	}
	as := func(string) bool { return true }
	if _, _, err = ws.Bring(t.Context(), strings.NewReader("due"), real, as); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ws.Bring(t.Context(), savesMeanwhile{strings.NewReader("tre"), real}, real, as); err == nil {
		t.Error("it says it was put there")
	}
	got, _ := os.ReadFile(real)
	left, _ := os.ReadDir(dir)
	if string(got) != "salvato dall'utente" || len(left) != 1 {
		t.Errorf("%q, %d files", got, len(left))
	}
}
