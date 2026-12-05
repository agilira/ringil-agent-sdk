// memorydir_test.go: the memory's folder and the scratchpads kept, from the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/backup"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// The app asks a move; ringil.yaml changes only once the memory is there,
// at serve's next start; a folder with files, a relative one, one inside
// the memory are refused; asking the folder it is in takes a move back.
func TestMemoryDirMoveAsked(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		def := filepath.Join(h.dir, "ringil", "memory")
		got := memoryDirGet(t, call)
		if got.Dir != def || got.Default != def || got.Next != "" {
			t.Fatalf("GET: %+v", got)
		}
		to := filepath.Join(t.TempDir(), "memoria")
		must(t, call, "PUT", "/v1/settings/memory-dir", jsonDir(to), http.StatusNoContent)
		if got := memoryDirGet(t, call); got.Next != to || got.Dir != def {
			t.Fatalf("after PUT: %+v", got)
		}
		if data, _ := os.ReadFile(filepath.Join(h.dir, "ringil", "ringil.yaml")); strings.Contains(string(data), "dir:") {
			t.Fatalf("ringil.yaml changed before the move:\n%s", data)
		}
		full := t.TempDir()
		_ = os.WriteFile(filepath.Join(full, "x"), []byte("x"), 0o600)
		for _, bad := range []string{"relative/x", full, filepath.Join(def, "inner"), filepath.Join(t.TempDir(), "no", "parent")} {
			must(t, call, "PUT", "/v1/settings/memory-dir", jsonDir(bad), http.StatusBadRequest)
		}
		must(t, call, "PUT", "/v1/settings/memory-dir", jsonDir(def), http.StatusNoContent)
		if got := memoryDirGet(t, call); got.Next != "" {
			t.Fatalf("the move was not taken back: %+v", got)
		}
	})
}

// At the start the memory is copied, checked and its original removed;
// ringil.yaml names the new folder, and the memory is read from there.
func TestMemoryDirMovedAtStart(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		def := filepath.Join(h.dir, "ringil", "memory")
		files := map[string]string{"memory.db": "sqlite", "notes/ferretti-srl.md": "# Ferretti", "chats/tg_1/memory.db": "chat"}
		writeTree(t, def, files)
		to := filepath.Join(t.TempDir(), "memoria")
		must(t, call, "PUT", "/v1/settings/memory-dir", jsonDir(to), http.StatusNoContent)
		if err := h.c.finishMemoryMove(); err != nil {
			t.Fatal(err)
		}
		sameTree(t, to, files)
		if isDir(def) {
			t.Fatal("the original was left")
		}
		if root, _ := h.c.memoryRoot(); root != to {
			t.Fatalf("memory read from %q", root)
		}
		if got := memoryDirGet(t, call); got.Next != "" || got.Dir != to {
			t.Fatalf("after the move: %+v", got)
		}
		// and back to the default
		must(t, call, "PUT", "/v1/settings/memory-dir", `{"dir":""}`, http.StatusNoContent)
		if err := h.c.finishMemoryMove(); err != nil {
			t.Fatal(err)
		}
		if data, _ := os.ReadFile(filepath.Join(def, "notes", "ferretti-srl.md")); string(data) != "# Ferretti" {
			t.Fatalf("not back: %q", data)
		}
		if yaml, _ := os.ReadFile(filepath.Join(h.dir, "ringil", "ringil.yaml")); strings.Contains(string(yaml), "memory_store") {
			t.Fatalf("the default kept a folder:\n%s", yaml)
		}
	})
}

// A move that cannot be done leaves the memory where it was, and says why.
func TestMemoryDirMoveFails(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		def := filepath.Join(h.dir, "ringil", "memory")
		writeTree(t, def, map[string]string{"notes/a.md": "a"})
		to := filepath.Join(t.TempDir(), "memoria")
		must(t, call, "PUT", "/v1/settings/memory-dir", jsonDir(to), http.StatusNoContent)
		writeTree(t, to, map[string]string{"other.txt": "someone's"}) // filled before the restart
		if err := h.c.finishMemoryMove(); err != nil {
			t.Fatal(err)
		}
		if data, _ := os.ReadFile(filepath.Join(def, "notes", "a.md")); string(data) != "a" {
			t.Fatal("the memory moved off")
		}
		if data, _ := os.ReadFile(filepath.Join(to, "other.txt")); string(data) != "someone's" {
			t.Fatal("the folder's own file was touched")
		}
		if got := memoryDirGet(t, call); got.Failed == "" || got.Dir != def {
			t.Fatalf("not told: %+v", got)
		}
	})
}

// Kept, each run's scratchpad has its conversation's folder; those older
// than the days set go at the start, the folder left empty with them.
func TestScratchpadsKept(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		root := filepath.Join(t.TempDir(), "audit")
		body, _ := json.Marshal(map[string]any{"keep": true, "dir": root, "days": 30})
		must(t, call, "PUT", "/v1/settings/scratchpads", string(body), http.StatusNoContent)
		var got scratchIO
		_ = json.Unmarshal([]byte(must(t, call, "GET", "/v1/settings/scratchpads", "", http.StatusOK)), &got)
		if !got.Keep || got.Dir != root || got.Days != 30 {
			t.Fatalf("GET: %+v", got)
		}
		run := h.c.forRun()
		run.runConversation = "telegram:42"
		dir, err := run.keptScratch()
		if err != nil || filepath.Dir(dir) != filepath.Join(root, "telegram_42") {
			t.Fatalf("scratchpad %q %v", dir, err)
		}
		old := filepath.Join(root, "c-old", "2026-01-01T00-00-00Z-abcdef")
		writeTree(t, old, map[string]string{"plan.md": "x"})
		past := time.Now().Add(-31 * 24 * time.Hour)
		_ = os.Chtimes(old, past, past)
		h.c.clearKeptScratch()
		if isDir(filepath.Dir(old)) {
			t.Fatal("an old scratchpad was kept")
		}
		must(t, call, "PUT", "/v1/settings/scratchpads", `{"keep":false}`, http.StatusNoContent)
		if yaml, _ := os.ReadFile(filepath.Join(h.dir, "ringil", "ringil.yaml")); strings.Contains(string(yaml), "scratchpads") {
			t.Fatalf("off left settings:\n%s", yaml)
		}
		for _, bad := range []string{`{"keep":true,"dir":"relative"}`, `{"keep":true,"days":-1}`} {
			must(t, call, "PUT", "/v1/settings/scratchpads", bad, http.StatusBadRequest)
		}
	})
}

// The folder dialog says what the folder is for.
func TestPickSaysWhatFor(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		var title string
		h.c.canPick = func() bool { return true }
		h.c.pickFolder = func(_ context.Context, _, tt string) (string, error) { title = tt; return "", nil }
		must(t, call, "POST", "/v1/settings/workdir/pick", `{"for":"memory"}`, http.StatusOK)
		if !strings.Contains(title, "memory") {
			t.Fatalf("title %q", title)
		}
		must(t, call, "POST", "/v1/settings/workdir/pick", `{"for":"other"}`, http.StatusBadRequest)
	})
}

func memoryDirGet(t *testing.T, call appCall) memoryDirIO {
	t.Helper()
	var got memoryDirIO
	if err := json.Unmarshal([]byte(must(t, call, "GET", "/v1/settings/memory-dir", "", http.StatusOK)), &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func finishMove(t *testing.T, h *harness) {
	t.Helper()
	if err := h.c.finishMemoryMove(); err != nil {
		t.Fatal(err)
	}
}

func sameTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, text := range files {
		if data, err := os.ReadFile(filepath.Join(root, rel)); err != nil || string(data) != text {
			t.Fatalf("%s: %q %v", rel, data, err)
		}
	}
}

func jsonDir(dir string) string {
	body, _ := json.Marshal(map[string]string{"dir": dir})
	return string(body)
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, text := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// Retention removes only the scratchpads it made: a folder chosen that
// holds the person's own folders keeps them, however old.
func TestScratchpadsRetentionKeepsOthers(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		root := t.TempDir()
		body, _ := json.Marshal(map[string]any{"keep": true, "dir": root, "days": 1})
		must(t, call, "PUT", "/v1/settings/scratchpads", string(body), http.StatusNoContent)
		mine := filepath.Join(root, "Progetti", "2019")
		writeTree(t, mine, map[string]string{"bilancio.xlsx": "x"})
		empty := filepath.Join(root, "Vuota")
		_ = os.MkdirAll(empty, 0o700)
		past := time.Now().Add(-400 * 24 * time.Hour)
		_ = os.Chtimes(mine, past, past)
		h.c.clearKeptScratch()
		if !isDir(mine) || !isDir(empty) {
			t.Fatal("a folder of the person's was removed")
		}
	})
}

// With another ringil using the state, the memory does not move: the
// request waits for a start with none.
func TestMemoryDirMoveWaitsForOthers(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		def := filepath.Join(h.dir, "ringil", "memory")
		writeTree(t, def, map[string]string{"notes/a.md": "a"})
		to := filepath.Join(t.TempDir(), "memoria")
		must(t, call, "PUT", "/v1/settings/memory-dir", jsonDir(to), http.StatusNoContent)
		root, _ := h.c.stateRoot()
		other, err := backup.Use(root)
		if err != nil {
			t.Fatal(err)
		}
		finishMove(t, h)
		_ = other()
		if got := memoryDirGet(t, call); got.Dir != def || got.Next != to || got.Failed != "" || isDir(to) {
			t.Fatalf("moved under another ringil: %+v", got)
		}
		finishMove(t, h)
		if got := memoryDirGet(t, call); got.Dir != to {
			t.Fatalf("not moved once alone: %+v", got)
		}
		if !slices.Contains(h.c.ownDirs(), to) {
			t.Fatalf("the moved memory is not ringil's own: %v", h.c.ownDirs())
		}
	})
}

// An import names in ringil.yaml the memory folder of this machine, not
// the archive's.
func TestImportKeepsTheMemoryDir(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ringil.yaml")
	_ = os.WriteFile(path, []byte("models: [openai:m]\nmemory_store:\n  dir: /elsewhere/memoria\n"), 0o600)
	if err := keepMemoryDir(path, ""); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "memory_store") {
		t.Fatalf("the archive's folder stayed:\n%s", data)
	}
	if err := keepMemoryDir(path, "/here/memoria"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "dir: /here/memoria") {
		t.Fatalf("this machine's folder not named:\n%s", data)
	}
}

// The memory cannot go into the folder the chats work in: serve would
// refuse that folder at its next start, and not start.
func TestMemoryDirNotInWorkdir(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		work := t.TempDir()
		h.c.cwd = func() (string, error) { return work, nil }
		must(t, call, "PUT", "/v1/settings/memory-dir", jsonDir(filepath.Join(work, "Memoria")), http.StatusBadRequest)
	})
}
