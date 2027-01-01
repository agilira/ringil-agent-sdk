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
	"time"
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

// No page without a code, nor in a folder others write.
func TestSignInPageRefused(t *testing.T) {
	dir := t.TempDir()
	for _, link := range []string{"http://127.0.0.1:1/signin", "http://127.0.0.1:1/%zz?code=a", ""} {
		if _, err := Write(link, dir); err == nil || !strings.Contains(err.Error(), "no code") {
			t.Errorf("%q: %v", link, err)
		}
	}
	if _, err := Write(evilLink, filepath.Join(dir, "none")); err == nil || !strings.Contains(err.Error(), "is not private") {
		t.Error("a folder that is not there:", err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.Chmod(dir, 0o777); err != nil { // #nosec G302 -- what is refused
		t.Fatal(err)
	}
	if _, err := Write(evilLink, dir); err == nil || !strings.Contains(err.Error(), "is not private") {
		t.Error("a folder of everyone:", err)
	}
}

// A spent code's page goes, and the old ones; another's and any other file
// stay.
func TestSignInPagesGo(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, age time.Duration) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, time.Time{}, time.Now().Add(-age)); err != nil {
			t.Fatal(err)
		}
		return p
	}
	there := func(p string) bool { _, err := os.Lstat(p); return err == nil }
	old, fresh, other := write(Page("old"), 16*time.Minute), write(Page("fresh"), 14*time.Minute), write("notes.html", time.Hour)
	mine, err := Write("http://127.0.0.1:1/signin?code=mine", dir)
	if err != nil {
		t.Fatal(err)
	}
	if there(old) || !there(fresh) || !there(other) || !there(mine) {
		t.Errorf("old %v, fresh %v, other %v, mine %v", there(old), there(fresh), there(other), there(mine))
	}
	Forget(dir, "mine")
	Forget(filepath.Join(dir, "none"), "fresh")
	if there(mine) || !there(fresh) || !there(other) {
		t.Errorf("forgotten: mine %v, fresh %v, other %v", there(mine), there(fresh), there(other))
	}
}
