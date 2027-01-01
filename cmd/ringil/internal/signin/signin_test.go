// signin_test.go: the page only its owner reads
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package signin

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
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

// refused: no page of link in dir, and why.
func refused(t *testing.T, link, dir, why string) {
	t.Helper()
	if _, err := Write(link, dir); err == nil || !strings.Contains(err.Error(), why) {
		t.Errorf("%q in %s: %v, want %q", link, dir, err, why)
	}
}

// No page without a code, nor in a folder others write.
func TestSignInPageRefused(t *testing.T) {
	dir := t.TempDir()
	for _, link := range []string{"http://127.0.0.1:1/signin", "http://127.0.0.1:1/%zz?code=a", ""} {
		refused(t, link, dir, "no code")
	}
	refused(t, evilLink, filepath.Join(dir, "none"), "is not private")
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.Chmod(dir, 0o777); err != nil { // #nosec G302 -- what is refused
		t.Fatal(err)
	}
	refused(t, evilLink, dir, "is not private")
}

// aged writes an empty file of name in dir, as old as age.
func aged(t *testing.T, dir, name string, age time.Duration) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, time.Time{}, time.Now().Add(-age)); err != nil {
		t.Fatal(err)
	}
}

// left are the files of dir, by name.
func left(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// A spent code's page goes, and the old ones; another's and any other file
// stay.
func TestSignInPagesGo(t *testing.T) {
	dir := t.TempDir()
	aged(t, dir, Page("old"), 16*time.Minute)
	aged(t, dir, Page("fresh"), 14*time.Minute)
	aged(t, dir, "notes.html", time.Hour)
	if _, err := Write("http://127.0.0.1:1/signin?code=mine", dir); err != nil {
		t.Fatal(err)
	}
	stay := []string{Page("fresh"), "notes.html"}
	all := append([]string{Page("mine")}, stay...)
	slices.Sort(all)
	if got := left(t, dir); !slices.Equal(got, all) {
		t.Errorf("once one is written: %q, want %q", got, all)
	}
	Forget(dir, "mine")
	Forget(filepath.Join(dir, "none"), "fresh")
	if got := left(t, dir); !slices.Equal(got, stay) {
		t.Errorf("once mine is forgotten: %q, want %q", got, stay)
	}
}
