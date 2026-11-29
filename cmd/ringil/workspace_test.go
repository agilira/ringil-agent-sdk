// workspace_test.go: where serve's chats work
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/agilira/orpheus/pkg/orpheus"
)

// serve works in Ringil in the user's Documents, made when missing (an
// install, an update after it is deleted).
func TestServeWorkspace(t *testing.T) {
	h := newHarness(t, "")
	h.c.settings = &settings{}
	h.c.settings.current.Store(&config{})
	want := filepath.Join(h.dir, "Documents", "Ringil")
	for range 2 { // the second time it is there already, or deleted
		got, err := h.c.workspace()
		if err != nil || got != want {
			t.Fatalf("workspace %q %v, want %q", got, err, want)
		}
		if info, err := os.Stat(want); err != nil || !info.IsDir() {
			t.Fatalf("not made: %v", err)
		}
		if !marked(want) {
			t.Fatal("the default was not marked")
		}
		if err := os.RemoveAll(want); err != nil {
			t.Fatal(err)
		}
	}
}

// serve.workdir moves it; never into ringil's own directory, nor as a
// relative path.
func TestServeWorkspaceSet(t *testing.T) {
	h := newHarness(t, "")
	h.c.settings = &settings{}
	other := filepath.Join(h.dir, "elsewhere")
	if err := usableFolder(other); err != nil { // chosen in the app: made and marked then
		t.Fatal(err)
	}
	h.c.settings.current.Store(&config{Serve: serveConfig{Workdir: other}})
	if got, err := h.c.workspace(); err != nil || got != other {
		t.Fatalf("serve.workdir: %q %v", got, err)
	}
	inside := filepath.Join(h.dir, "ringil", "files")
	h.c.settings.current.Store(&config{Serve: serveConfig{Workdir: inside}})
	if _, err := h.c.workspace(); err == nil {
		t.Fatal("a working directory inside ringil's own was taken")
	}
	if err := (serveConfig{Workdir: "relative/dir"}).check(); err == nil {
		t.Fatal("a relative serve.workdir was taken")
	}
}

// A link into ringil's own directory, or its data directory, is no
// working directory either.
func TestServeWorkspaceRefusesOwnByLinkAndData(t *testing.T) {
	h := newHarness(t, "")
	h.c.settings = &settings{}
	link := filepath.Join(h.dir, "link")
	if err := os.MkdirAll(filepath.Join(h.dir, "ringil"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(h.dir, "ringil"), link); err != nil {
		t.Skip("no links here:", err)
	}
	for _, dir := range []string{link, filepath.Join(h.dir, "data", "work")} {
		h.c.settings.current.Store(&config{Serve: serveConfig{Workdir: dir}})
		if _, err := h.c.workspace(); err == nil {
			t.Errorf("%s was taken as serve's working directory", dir)
		}
	}
}

// --workspace on ringil serve wins over Documents/Ringil without making it,
// and still refuses ringil's own directories.
func TestServeWorkspaceFlag(t *testing.T) {
	h := newHarness(t, "")
	h.c.settings = &settings{}
	h.c.settings.current.Store(&config{})
	given := filepath.Join(h.dir, "proj")
	var got string
	var gotErr error
	app := orpheus.New("ringil").AddCommand(withWorkspace(orpheus.NewCommand("serve", "s").SetHandler(func(ctx *orpheus.Context) error {
		got, gotErr = h.c.serveWork(ctx)
		return nil
	})))
	if err := app.Run([]string{"serve", "--workspace", given}); err != nil {
		t.Fatal(err)
	}
	if gotErr != nil || got != given {
		t.Fatalf("serveWork: %q %v, want %q", got, gotErr, given)
	}
	if _, err := os.Stat(filepath.Join(h.dir, "Documents", "Ringil")); err == nil {
		t.Fatal("Documents/Ringil was made when --workspace was given")
	}
	if err := app.Run([]string{"serve", "--workspace", given, "--workspace", filepath.Join(h.dir, "ringil")}); err != nil {
		t.Fatal(err)
	}
	if gotErr == nil {
		t.Fatal("a second --workspace inside ringil's own directory was taken")
	}
}

// A folder chosen that is not there (a drive not plugged in) is never
// made again in silence: serve works in the default and says so, and
// takes the folder again once it is back.
func TestServeWorkspaceChosenMissing(t *testing.T) {
	h := newHarness(t, "")
	h.c.settings = &settings{}
	chosen := filepath.Join(t.TempDir(), "usb", "Ringil")
	h.c.settings.current.Store(&config{Serve: serveConfig{Workdir: chosen}})
	got, err := h.c.workspace()
	if err != nil || got != filepath.Join(h.dir, "Documents", "Ringil") || h.c.workdirMissing != chosen {
		t.Fatalf("workspace %q %v, missing %q", got, err, h.c.workdirMissing)
	}
	if _, err := os.Stat(chosen); err == nil {
		t.Fatal("the missing folder was made again")
	}
	plugBack(t, chosen)
	if got, err := h.c.workspace(); err != nil || got != chosen || h.c.workdirMissing != "" {
		t.Fatalf("back: %q %v, missing %q", got, err, h.c.workdirMissing)
	}
}

// A file where the folder chosen should be is no folder: the default.
func TestServeWorkspaceChosenIsAFile(t *testing.T) {
	h := newHarness(t, "")
	h.c.settings = &settings{}
	file := filepath.Join(t.TempDir(), "Ringil")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h.c.settings.current.Store(&config{Serve: serveConfig{Workdir: file}})
	if got, err := h.c.workspace(); err != nil || got != filepath.Join(h.dir, "Documents", "Ringil") || h.c.workdirMissing != file {
		t.Fatalf("workspace %q %v, missing %q", got, err, h.c.workdirMissing)
	}
}

// A drive's mount point left empty while the drive is not plugged in is
// a folder there, but not the one chosen: no marker, the default.
func TestServeWorkspaceEmptyMountPoint(t *testing.T) {
	h := newHarness(t, "")
	h.c.settings = &settings{}
	mount := t.TempDir() // the mount point, empty: the drive's folder is not there
	h.c.settings.current.Store(&config{Serve: serveConfig{Workdir: mount}})
	if got, err := h.c.workspace(); err != nil || got == mount || h.c.workdirMissing != mount {
		t.Fatalf("workspace %q %v, missing %q", got, err, h.c.workdirMissing)
	}
	if marked(mount) {
		t.Fatal("the empty mount point was marked")
	}
}

// A link at the marker's name never writes it out of the folder, and is
// no marker.
func TestWorkdirMarkerLinkOut(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, workdirMarker)); err != nil {
		t.Skip("no links here:", err)
	}
	_ = markWorkdir(dir)
	if b, _ := os.ReadFile(outside); string(b) != "keep" {
		t.Fatalf("the marker was written through a link: %q", b)
	}
	if marked(dir) {
		t.Fatal("a link was taken for the marker")
	}
}

// plugBack puts the folder chosen back, as it was chosen (the drive
// plugged in again).
func plugBack(t *testing.T, chosen string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(chosen), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := usableFolder(chosen); err != nil {
		t.Fatal(err)
	}
}
