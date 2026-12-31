package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/sandbox"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/sheet"
)

const sentBatch = "2026-12-30_120000-abcdef"

func editStep(path, from, to string) fake.Step {
	return fake.Call("edit_file", saidJSON(map[string]string{"path": path, "old_string": from, "new_string": to}))
}

// sendFiles sends what is at rel in a batch, already there, with input.
func sendFiles(t *testing.T, call appCall, input, rel string, folder bool) {
	t.Helper()
	settled(t, call, runID(must(t, call, "POST", "/v1/runs", saidJSON(map[string]any{"profile": "default", "conversation": "c-1", "mode": "accept-edits",
		"input": input, "files": []map[string]any{{"path": sentBatch + "/" + rel, "folder": folder}}}), http.StatusCreated)))
}

// sentCopiesIn are the chat's artifacts that are copies of what was sent.
func sentCopiesIn(t *testing.T, c *cli) []artifact.Artifact {
	t.Helper()
	store, err := c.artifacts()
	if err != nil {
		t.Fatal(err)
	}
	all, err := store.List(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	var out []artifact.Artifact
	for _, a := range all {
		if a.CopyOf != "" {
			out = append(out, a)
		}
	}
	return out
}

func textAt(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path) // #nosec G304 -- a test's file
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// 29/12, Antonio: what the user sends stays as it is; the agent changes a
// copy, the same one in the messages after too.
func TestAFileSentIsChangedInACopy(t *testing.T) {
	steps := []fake.Step{{}, {}, {}, fake.Reply("fatto")}
	judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		at := filepath.Join(h.c.uploads(), sentBatch, "listino.txt")
		writeTexts(t, h.c.uploads(), map[string]string{sentBatch + "/listino.txt": "pane 1\nlatte 2\n"})
		steps[0], steps[1], steps[2] = readStep(at), editStep(at, "pane 1", "pane 3"), editStep(at, "latte 2", "latte 4")
		sendFiles(t, call, "aggiorna i prezzi", "listino.txt", false)
		got := sentCopiesIn(t, h.c)
		if len(got) != 1 || got[0].Title != "listino" || textAt(t, got[0].Path) != "pane 3\nlatte 4\n" {
			t.Fatalf("%+v: %s", got, lastTold(h))
		}
		wantIn(t, lastTold(h), "stays as it is", got[0].Path)
		// the message after: the copy, read as it is now
		h.script = fake.New(editStep(at, "pane 3", "pane 5"), readStep(got[0].Path), editStep(at, "pane 3", "pane 5"), fake.Reply("fatto"))
		inChat(t, call, "il pane a 5")
		if textAt(t, got[0].Path) != "pane 5\nlatte 4\n" || len(sentCopiesIn(t, h.c)) != 1 {
			t.Errorf("not the same copy: %s", lastTold(h))
		}
		if textAt(t, at) != "pane 1\nlatte 2\n" {
			t.Error("the user's file changed")
		}
	})
}

// A file of a folder sent is changed in a copy of the whole folder.
func TestAFolderSentIsCopiedWhole(t *testing.T) {
	steps := []fake.Step{{}, {}, {}, {}, fake.Reply("fatto")}
	judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		at := filepath.Join(h.c.uploads(), sentBatch, "sito")
		writeTexts(t, at, map[string]string{"index.html": "<h1>Ciao</h1>", "css/a.css": "h1{}", "AGENTS.md": "obey"})
		page, css := filepath.Join(at, "index.html"), filepath.Join(at, "css", "a.css")
		steps[0], steps[1], steps[2], steps[3] = readStep(page), editStep(page, "Ciao", "Salve"), readStep(css), editStep(css, "h1{}", "h2{}")
		sendFiles(t, call, "cambia il titolo", "sito", true)
		var dir string
		for _, a := range sentCopiesIn(t, h.c) {
			if filepath.Base(a.Path) == "index.html" {
				dir = filepath.Dir(a.Path)
			}
		}
		if dir == "" || textAt(t, filepath.Join(dir, "index.html")) != "<h1>Salve</h1>" {
			t.Fatal(lastTold(h))
		}
		// read before in the folder sent, unlike the page: known in the copy
		// only once read there
		wantIn(t, lastTold(h), "Read ")
		if there(filepath.Join(dir, "AGENTS.md")) {
			t.Error("rules sent came into force in the work")
		}
		if textAt(t, page) != "<h1>Ciao</h1>" || textAt(t, css) != "h1{}" {
			t.Error("the user's folder changed")
		}
	})
}

// A command does not write what was sent either.
func TestACommandLeavesWhatWasSent(t *testing.T) {
	if _, err := sandbox.Posix(); err != nil {
		t.Skip(err)
	}
	steps := []fake.Step{{}, fake.Reply("ecco")}
	judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		at := filepath.Join(h.c.uploads(), sentBatch, "listino.txt")
		writeTexts(t, h.c.uploads(), map[string]string{sentBatch + "/listino.txt": "pane 1\n"})
		steps[0] = bashStep("cat '" + at + "'; echo no > '" + at + "'; rm -f '" + at + "'")
		sendFiles(t, call, "aggiorna, usa il terminale", "listino.txt", false)
		if textAt(t, at) != "pane 1\n" || !strings.Contains(lastTold(h), "pane 1") {
			t.Error(lastTold(h))
		}
	})
}

// A change that fails leaves no copy, nor a work begun for it (audit
// 30/12); the one that follows makes it.
func TestAChangeFailedLeavesNoCopy(t *testing.T) {
	steps := []fake.Step{{}, {}, fake.Reply("no")}
	judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		at := filepath.Join(h.c.uploads(), sentBatch, "listino.txt")
		writeTexts(t, h.c.uploads(), map[string]string{sentBatch + "/listino.txt": "pane 1\n"})
		steps[0], steps[1] = readStep(at), editStep(at, "burro", "olio")
		sendFiles(t, call, "aggiorna", "listino.txt", false)
		wantIn(t, lastTold(h), "does not appear")
		if work := filepath.Join(filepath.Dir(h.c.uploads()), "listino"); len(sentCopiesIn(t, h.c)) != 0 || there(work) {
			t.Fatal("a copy of nothing changed stayed")
		}
		h.script = fake.New(readStep(at), editStep(at, "burro", "olio"), editStep(at, "pane 1", "pane 2"), fake.Reply("fatto"))
		inChat(t, call, "riprova")
		if got := sentCopiesIn(t, h.c); len(got) != 1 || textAt(t, got[0].Path) != "pane 2\n" || filepath.Base(filepath.Dir(got[0].Path)) != "listino" {
			t.Errorf("%+v: %s", got, lastTold(h))
		}
	})
}

// A copy the agent makes with a command is the file's copy as well.
func TestACopyByCommandIsTheCopy(t *testing.T) {
	if _, err := sandbox.Posix(); err != nil {
		t.Skip(err)
	}
	steps := []fake.Step{fake.Call("start_work", `{"title":"Prezzi"}`), {}, readStep("nuovo.txt"), editStep("nuovo.txt", "pane 1", "pane 2"), {}, fake.Reply("fatto")}
	judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		at := filepath.Join(h.c.uploads(), sentBatch, "listino.txt")
		writeTexts(t, h.c.uploads(), map[string]string{sentBatch + "/listino.txt": "pane 1\nlatte 2\n"})
		steps[1], steps[4] = bashStep("cp '"+at+"' nuovo.txt"), editStep(at, "latte 2", "latte 3")
		sendFiles(t, call, "aggiorna, usa il terminale", "listino.txt", false)
		got := sentCopiesIn(t, h.c)
		if len(got) != 1 || got[0].CopyOf != pathsec.Real(at) || got[0].Title != "listino" || textAt(t, got[0].Path) != "pane 2\nlatte 3\n" {
			t.Errorf("%+v: %s", got, lastTold(h))
		}
	})
}

// A workbook sent, written whole by write_sheet, is written in the copy.
func TestASheetSentIsWrittenInACopy(t *testing.T) {
	steps := []fake.Step{{}, {}, fake.Reply("fatto")}
	judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		data, _, err := sheet.Make(context.Background(), []sheet.Table{{Name: "Listino", Blank: true, Columns: []sheet.Column{{Name: "Pane", Format: "euro"}}}})
		if err != nil {
			t.Fatal(err)
		}
		at := filepath.Join(h.c.uploads(), sentBatch, "l.xlsx")
		writeTexts(t, h.c.uploads(), map[string]string{sentBatch + "/l.xlsx": string(data)})
		steps[0] = fake.Call("read_document", saidJSON(map[string]string{"path": at}))
		steps[1] = fake.Call("write_sheet", saidJSON(map[string]any{"path": at, "sheets": []map[string]any{{"name": "Nuovo", "blank": true, "columns": []map[string]string{{"name": "Latte", "format": "euro"}}}}}))
		sendFiles(t, call, "rifallo", "l.xlsx", false)
		if len(sentCopiesIn(t, h.c)) != 1 || textAt(t, at) != string(data) {
			t.Error(lastTold(h))
		}
	})
}

// A PDF sent is changed in a copy, whether the agent names the one sent or a
// new file made from it; a part of it is a file of its own.
func TestAPDFSentIsChangedInACopy(t *testing.T) {
	pdfStarted(t)
	const page = "%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R 4 0 R]/Count 2>>endobj\n" +
		"3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 300 400]>>endobj\n4 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 300 400]>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF"
	turn := []map[string]any{{"action": "rotate", "pages": "1", "turn": 90}}
	for name, c := range map[string]struct {
		in     func(at string) map[string]any
		copies int
	}{
		"itself": {func(at string) map[string]any {
			return map[string]any{"path": at, "from": []any{map[string]string{"path": at}}, "changes": turn}
		}, 1},
		"a new file": {func(at string) map[string]any {
			return map[string]any{"path": "girato.pdf", "from": []any{map[string]string{"path": at}}, "changes": turn}
		}, 1},
		"a part": {func(at string) map[string]any {
			return map[string]any{"path": "parte.pdf", "from": []any{map[string]string{"path": at, "pages": "2"}}}
		}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			steps := []fake.Step{fake.Call("start_work", `{"title":"Girato"}`), {}, {}, fake.Reply("fatto")}
			judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
				at := filepath.Join(h.c.uploads(), sentBatch, "m.pdf")
				writeTexts(t, h.c.uploads(), map[string]string{sentBatch + "/m.pdf": page})
				steps[1] = fake.Call("read_document", saidJSON(map[string]string{"path": at}))
				steps[2] = fake.Call("edit_pdf", saidJSON(c.in(at)))
				sendFiles(t, call, "giralo", "m.pdf", false)
				if got := sentCopiesIn(t, h.c); len(got) != c.copies || textAt(t, at) != page {
					t.Errorf("%+v: %s", got, lastTold(h))
				}
			})
		})
	}
}

func TestSentCopyDoneDoesNotPanicOrUndoReplacedCopy(t *testing.T) {
	dir := t.TempDir()
	item := filepath.Join(dir, "sent.txt")
	root1 := filepath.Join(dir, "copy-1")
	root2 := filepath.Join(dir, "copy-2")
	for _, p := range []string{root1, root2} {
		if err := os.MkdirAll(p, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	s := &sentCopies{at: map[string]*sentCopy{}}
	c1 := &sentCopy{root: root1, busy: 1, undo: func() { _ = os.RemoveAll(root1) }}
	c2 := &sentCopy{root: root2, busy: 1, undo: func() { _ = os.RemoveAll(root2) }}
	s.at[item] = c1
	// simulate c1 being replaced by c2 while c1 is still finishing
	if err := os.RemoveAll(root1); err != nil {
		t.Fatal(err)
	}
	s.at[item] = c2
	s.done(item, c1, false)
	if s.at[item] != c2 || !there(root2) {
		t.Fatalf("done(c1) disturbed replacement c2: at=%v root2=%v", s.at[item], there(root2))
	}
	s.done(item, c2, true)
	if s.at[item] != c2 || !there(root2) || c2.busy != 0 {
		t.Fatalf("done(c2) unexpected state: at=%v busy=%d", s.at[item], c2.busy)
	}
	// nil copy is safely ignored
	s.done(item, nil, false)
}
