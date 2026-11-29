// pathgate_test.go: paths from outside, through one gate
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestGatePath(t *testing.T) {
	// a project's dev folder is an ordinary folder (argus v1.10.3)
	ok := []string{"", "notes.md", filepath.Join(t.TempDir(), "x"), filepath.Join(t.TempDir(), "dev", "project")}
	bad := []string{"a\x00b", "a\nb", filepath.Join(t.TempDir(), ".ssh"), filepath.Join(t.TempDir(), ".aws", "credentials")}
	if runtime.GOOS == "linux" {
		bad = append(bad, "/proc/self/environ", "/dev/zero", "/sys/kernel")
	}
	if runtime.GOOS == "windows" {
		bad = append(bad, `\\server\share`, `C:\x\NUL.txt`, `C:\x:stream`)
	}
	for _, p := range ok {
		if err := gatePath("p", p); err != nil {
			t.Errorf("%q: %v", p, err)
		}
	}
	for _, p := range bad {
		if err := gatePath("p", p); err == nil {
			t.Errorf("%q passed", p)
		}
	}
}

// A link that leads to a kernel file is one.
func TestGatePathFollowsLinks(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("/proc is Linux's")
	}
	link := filepath.Join(t.TempDir(), "env")
	if err := os.Symlink("/proc/self/environ", link); err != nil {
		t.Skip("no links here:", err)
	}
	if err := gatePath("p", link); err == nil {
		t.Error("a link to /proc passed")
	}
}

// Every way a trigger is made goes through the gate: the command line
// too, which did not.
func TestTriggerPathGated(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("/proc is Linux's")
	}
	h := newHarness(t, "")
	if !h.c.forbiddenTriggerPath("/proc/self/environ") {
		t.Error("a trigger may watch /proc")
	}
	if h.c.forbiddenTriggerPath(filepath.Join(t.TempDir(), "inbox")) {
		t.Error("an ordinary folder was refused")
	}
}

// The app's folder is served through a Root: a link in it never serves
// a file out of it.
func TestAppFilesStayInTheirFolder(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("app"), 0o600); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(secret, []byte("no"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, "leak.txt")); err != nil {
		t.Skip("no links here:", err)
	}
	app, root, err := appFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	if _, err := fs.ReadFile(app, "index.html"); err != nil {
		t.Fatalf("the app: %v", err)
	}
	if b, err := fs.ReadFile(app, "leak.txt"); err == nil {
		t.Fatalf("a link served a file out of the app's folder: %q", b)
	}
}

// The app's index.html is checked through the Root that serves it: one
// that is a link out of the folder is no app.
func TestAppIndexLinkOutRefused(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(outside, []byte("app"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "index.html")); err != nil {
		t.Skip("no links here:", err)
	}
	if _, root, err := appFiles(dir); err == nil {
		_ = root.Close()
		t.Fatal("an index.html out of the app's folder was taken")
	}
}

// A trigger's folder that became a link to the agent's own state is not
// looked at any more.
func TestWatchableFollowsLaterLinks(t *testing.T) {
	h := newHarness(t, "")
	state := filepath.Join(h.dir, "ringil")
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	watched := filepath.Join(t.TempDir(), "inbox")
	if err := h.c.watchable(watched); err != nil {
		t.Fatalf("a folder not made yet: %v", err)
	}
	if err := os.Symlink(state, watched); err != nil {
		t.Skip("no links here:", err)
	}
	if err := h.c.watchable(watched); err == nil {
		t.Fatal("a trigger may look at the agent's state through a link made later")
	}
}
