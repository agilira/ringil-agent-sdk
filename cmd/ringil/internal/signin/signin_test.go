// signin_test.go: the page only its owner reads
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package signin

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const evilLink = `http://127.0.0.1:1/signin?code=ab"><script>`

// The page holds the link (escaped), readable by its owner alone; one
// there before, a link too, is replaced, its target untouched.
func TestSignInPage(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, Page(codeOf(evilLink)))); err != nil {
		t.Skip("no links here:", err)
	}
	page, err := Write(evilLink, dir)
	if err != nil {
		t.Fatal(err)
	}
	checkPage(t, page)
	if kept, _ := os.ReadFile(target); string(kept) != "keep" {
		t.Fatal("the link's target was written")
	}
}

// checkPage: the link escaped, a plain file, its owner's alone.
func checkPage(t *testing.T, page string) {
	t.Helper()
	b, _ := os.ReadFile(page)
	info, err := os.Lstat(page)
	if err != nil || !strings.Contains(string(b), "code=ab&#34;&gt;&lt;script&gt;") || strings.Contains(string(b), "<script>") || !info.Mode().IsRegular() {
		t.Fatalf("%s %v", b, err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", info.Mode().Perm())
	}
}
