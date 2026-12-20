// applocal_test.go: files and folders of this computer given by their path
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/serve"
)

// localTree is a folder to give: two files, one in a subfolder, a link
// out of it and a key file, which are left.
func localTree(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Foto cena")
	for name, data := range map[string]string{"menu.txt": "menu", "piatti/primo.jpg": "jpg", ".env": "SECRET=1"} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	outside := filepath.Join(t.TempDir(), "other.txt")
	if err := os.WriteFile(outside, []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link.txt")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	return dir
}

func fromJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

// A path given is checked: absolute, there, in no place no agent reads,
// none of ringil's own.
func TestLocalCheck(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(_ *harness, _ *serve.Server, call appCall) {
		// a serve not the desktop window's has no such route
		must(t, call, "POST", "/v1/local/check", fromJSON(map[string]string{"from": t.TempDir()}), http.StatusNotFound)
	})
	appAPIDesktop(t, func(h *harness, _ *serve.Server, call appCall) {
		dir := localTree(t)
		out := must(t, call, "POST", "/v1/local/check", fromJSON(map[string]string{"from": dir}), http.StatusOK)
		if !strings.Contains(out, `"folder":true`) || !strings.Contains(out, `"name":"Foto cena"`) {
			t.Fatalf("a folder: %s", out)
		}
		out = must(t, call, "POST", "/v1/local/check", fromJSON(map[string]string{"from": filepath.Join(dir, "menu.txt")}), http.StatusOK)
		if !strings.Contains(out, `"bytes":4`) || strings.Contains(out, `"folder"`) {
			t.Fatalf("a file: %s", out)
		}
		home, _ := os.UserHomeDir()
		data, _ := h.c.dataDir()
		for _, bad := range []string{"menu.txt", filepath.Join(dir, "missing"), filepath.Join(dir, ".env"), filepath.Join(home, ".ssh"), data, ""} {
			must(t, call, "POST", "/v1/local/check", fromJSON(map[string]string{"from": bad}), http.StatusBadRequest)
		}
	})
}

// A folder given to a document's context is listed, its files by their
// paths, each readable then; links and keys left; a file is no folder
// (20/12, Antonio: a folder in a document's context).
func TestLocalList(t *testing.T) {
	appAPIDesktop(t, func(_ *harness, _ *serve.Server, call appCall) {
		dir := localTree(t)
		var got struct {
			Files []localOut `json:"files"`
		}
		if err := json.Unmarshal([]byte(must(t, call, "POST", "/v1/local/list", fromJSON(map[string]string{"from": dir}), http.StatusOK)), &got); err != nil {
			t.Fatal(err)
		}
		real := absReal(dir)
		want := []localOut{
			{Path: filepath.Join(real, "menu.txt"), Name: "menu.txt", Bytes: 4},
			{Path: filepath.Join(real, "piatti", "primo.jpg"), Name: "piatti/primo.jpg", Bytes: 3},
		}
		if !reflect.DeepEqual(got.Files, want) {
			t.Fatalf("%+v", got.Files)
		}
		if b := must(t, call, "POST", "/v1/local/read", fromJSON(map[string]string{"from": got.Files[1].Path}), http.StatusOK); b != "jpg" {
			t.Fatalf("a file listed, read: %q", b)
		}
		must(t, call, "POST", "/v1/local/list", fromJSON(map[string]string{"from": filepath.Join(dir, "menu.txt")}), http.StatusBadRequest)
	})
}

// A folder given with a message is copied with the files sent, whole but
// for links and keys; a file read is the file.
func TestLocalUpload(t *testing.T) {
	appAPIDesktop(t, func(h *harness, _ *serve.Server, call appCall) {
		dir := localTree(t)
		batch := uploadLocalFolder(t, call, dir)
		at := filepath.Join(h.c.uploads(), batch, "Foto cena")
		if b, _ := os.ReadFile(filepath.Join(at, "piatti", "primo.jpg")); string(b) != "jpg" {
			t.Fatalf("the subfolder's file: %q", b)
		}
		for _, left := range []string{"link.txt", ".env"} {
			if _, err := os.Lstat(filepath.Join(at, left)); !os.IsNotExist(err) {
				t.Fatalf("%s copied", left)
			}
		}
		// a file, into the same batch; the same name again: refused
		file := fromJSON(map[string]string{"from": filepath.Join(dir, "menu.txt"), "as": "menu.txt", "batch": batch})
		if out := must(t, call, "POST", "/v1/uploads/local", file, http.StatusCreated); !strings.Contains(out, batch+"/menu.txt") {
			t.Fatalf("%s", out)
		}
		must(t, call, "POST", "/v1/uploads/local", file, http.StatusBadRequest)
		must(t, call, "POST", "/v1/uploads/local", fromJSON(map[string]string{"from": dir, "as": "a/b"}), http.StatusBadRequest)
		if out := must(t, call, "POST", "/v1/local/read", fromJSON(map[string]string{"from": filepath.Join(dir, "menu.txt")}), http.StatusOK); out != "menu" {
			t.Fatalf("read %q", out)
		}
		must(t, call, "POST", "/v1/local/read", fromJSON(map[string]string{"from": dir}), http.StatusBadRequest)
	})
}

// uploadLocalFolder sends the folder dir as "Foto cena": its batch.
func uploadLocalFolder(t *testing.T, call appCall, dir string) string {
	t.Helper()
	var got struct {
		Path, Batch string
		Folder      bool
	}
	out := must(t, call, "POST", "/v1/uploads/local", fromJSON(map[string]string{"from": dir, "as": "Foto cena"}), http.StatusCreated)
	if err := json.Unmarshal([]byte(out), &got); err != nil || !got.Folder || got.Path != got.Batch+"/Foto cena" {
		t.Fatalf("%s", out)
	}
	return got.Batch
}

// A batch not the server's is refused, and nothing is removed for it.
func TestLocalUploadRefused(t *testing.T) {
	appAPIDesktop(t, func(h *harness, _ *serve.Server, call appCall) {
		dir := localTree(t)
		victim := filepath.Join(filepath.Dir(h.c.uploads()), "x")
		if err := os.MkdirAll(victim, 0o755); err != nil {
			t.Fatal(err)
		}
		must(t, call, "POST", "/v1/uploads/local", fromJSON(map[string]string{"from": dir, "as": "x", "batch": ".."}), http.StatusBadRequest)
		if !isDir(victim) {
			t.Fatal("a folder outside the files sent was removed")
		}
	})
}

// A folder not copied whole leaves nothing: a name the server refuses,
// after one it takes (a backslash, which no Windows file name holds).
func TestLocalUploadPartialLeavesNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a backslash is no file name's on Windows")
	}
	appAPIDesktop(t, func(h *harness, _ *serve.Server, call appCall) {
		batch := uploadLocalFolder(t, call, localTree(t))
		bad := filepath.Join(t.TempDir(), "Bad")
		for _, n := range []string{"a.txt", "b\\c.txt"} {
			if err := os.MkdirAll(bad, 0o755); err != nil || os.WriteFile(filepath.Join(bad, n), []byte("x"), 0o644) != nil {
				t.Fatal(err)
			}
		}
		must(t, call, "POST", "/v1/uploads/local", fromJSON(map[string]string{"from": bad, "as": "Bad", "batch": batch}), http.StatusBadRequest)
		if _, err := os.Stat(filepath.Join(h.c.uploads(), batch, "Bad")); !os.IsNotExist(err) {
			t.Fatal("a folder copied in part was left")
		}
	})
}

// A file or a folder given to a project is copied into its folder,
// beside what is there.
func TestLocalImport(t *testing.T) {
	appAPIDesktop(t, func(h *harness, _ *serve.Server, call appCall) {
		dir := localTree(t)
		p := newProject(t, call, `{"name":"Cena"}`)
		must(t, call, "POST", "/v1/projects/"+p.ID+"/import", fromJSON(map[string]string{"from": dir}), http.StatusCreated)
		if b, _ := os.ReadFile(filepath.Join(p.Folder, "Foto cena", "piatti", "primo.jpg")); string(b) != "jpg" {
			t.Fatalf("not copied: %q", b)
		}
		if _, err := os.Lstat(filepath.Join(p.Folder, "Foto cena", ".env")); !os.IsNotExist(err) {
			t.Fatal("a key file copied")
		}
		file := fromJSON(map[string]string{"from": filepath.Join(dir, "menu.txt")})
		must(t, call, "POST", "/v1/projects/"+p.ID+"/import", file, http.StatusCreated)
		if out := must(t, call, "POST", "/v1/projects/"+p.ID+"/import", file, http.StatusCreated); !strings.Contains(out, `"menu 2.txt"`) {
			t.Fatalf("a name taken: %s", out)
		}
		must(t, call, "POST", "/v1/projects/nope/import", file, http.StatusNotFound)
		// the same folder again: beside the first, never into it
		if out := must(t, call, "POST", "/v1/projects/"+p.ID+"/import", fromJSON(map[string]string{"from": dir}), http.StatusCreated); !strings.Contains(out, `"Foto cena 2"`) {
			t.Fatalf("a folder's name taken: %s", out)
		}
		if b, _ := os.ReadFile(filepath.Join(p.Folder, "Foto cena 2", "menu.txt")); string(b) != "menu" {
			t.Fatalf("second copy: %q", b)
		}
	})
}
