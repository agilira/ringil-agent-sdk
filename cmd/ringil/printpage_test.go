// printpage_test.go: a page of the chat becomes a PDF
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/camera"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/delegate"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// pressOf prints any page as twoPages, and keeps the page it was given.
func pressOf(t *testing.T, given *[]string) camera.Printer {
	return func(ctx context.Context, s camera.Sheet) (camera.Printout, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Link, nil)
		if err != nil {
			return camera.Printout{}, err
		}
		got, err := http.DefaultClient.Do(req) // #nosec G704 -- the page under test, on this computer
		if err != nil {
			return camera.Printout{}, err
		}
		defer func() { _ = got.Body.Close() }()
		page, err := io.ReadAll(got.Body)
		if err != nil {
			t.Error(err)
		}
		*given = append(*given, string(page[bytes.LastIndex(page, []byte("</script>"))+1:])) // after the camera's own
		return camera.Printout{Said: `10 10 1 0 0 0 0 {"Pages":2,"Softened":3}`, Links: "[]"}, os.WriteFile(s.Plain, []byte(strings.ReplaceAll(twoPages, "300 400", "595 842")), 0o600)
	}
}

// A page that was not printed is said so in words, and no terminal is opened for
// it: there is no command that prints it.
func TestAPageNotPrinted(t *testing.T) {
	steps := []fake.Step{fake.Call("start_work", `{"title":"Stampa"}`), fake.Call("write_file", `{"path":"p.html","content":"<p>x</p>"}`),
		fake.Call("edit_pdf", `{"path":"p.pdf","from":[{"path":"p.html"}]}`), fake.Reply("no")}
	slow := func(context.Context, camera.Sheet) (camera.Printout, error) {
		return camera.Printout{}, errors.New(clierr.Usage, "there is too much in it")
	}
	appAPISetup(t, nil, "models: [openai:m]\n", steps, func(c *cli) { c.press = slow }, func(h *harness, _ *serve.Server, call appCall) {
		settled(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","conversation":"c-1","mode":"accept-edits","input":"stampa"}`, http.StatusCreated)))
		if told := lastTold(h); !strings.Contains(told, "p.html was not printed: there is too much in it.") || strings.Contains(told, "terminal is open") {
			t.Error(told)
		}
	})
}

// A page the agent wrote, with its style and its drawing in files beside it, is
// printed with them; corrected, it is printed again over the same PDF, and the
// chat shows both. What the PDF has not is told.
func TestAPageOfTheChatIsPrinted(t *testing.T) {
	pdfStarted(t)
	var given []string
	write := func(path, content string) fake.Step {
		return fake.Call("write_file", saidJSON(map[string]string{"path": path, "content": content}))
	}
	pdfOf := fake.Call("edit_pdf", `{"path":"listino.pdf","from":[{"path":"listino.html"}]}`)
	steps := []fake.Step{
		fake.Call("start_work", `{"title":"Listino"}`),
		write("stile/a.css", "h1{color:#0a4;background:url(b.svg)}"),
		write("stile/b.svg", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 9 9"/>`),
		write("listino.html", `<!doctype html><link rel="stylesheet" href="stile/a.css"><img src="stile/b.svg"><h1>Torta 24</h1>`),
		pdfOf,
		fake.Call("edit_file", `{"path":"listino.html","old_string":"Torta 24","new_string":"Torta 26"}`),
		pdfOf, fake.Reply("fatto"),
	}
	appAPISetup(t, nil, "models: [openai:m]\n", steps, func(c *cli) { c.press = pressOf(t, &given) }, func(h *harness, _ *serve.Server, call appCall) {
		settled(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","conversation":"c-1","mode":"accept-edits","input":"fai il pdf del listino"}`, http.StatusCreated)))
		told := lastTold(h)
		if len(given) != 2 || !strings.Contains(given[0], "color:#0a4") || strings.Count(given[0], "data:image/svg+xml") != 2 || !strings.Contains(given[1], "Torta 26") {
			t.Fatalf("%d printed: %q\n%s", len(given), given, told)
		}
		for _, w := range []string{"Created listino.pdf: 2 pages.", "Wrote listino.pdf: 2 pages.", "is not in the PDF: 3.", "not in the PDF: 1."} {
			if !strings.Contains(told, w) {
				t.Errorf("no %q in %s", w, told)
			}
		}
		if made, _ := filepath.Glob(filepath.Join(h.c.sharedFolder(), "*", "*.pdf")); len(made) != 1 {
			t.Error(made)
		}
		if !showsPDF(t, h.c) {
			t.Error("the PDF is not shown")
		}
	})
}

func showsPDF(t *testing.T, c *cli) bool {
	t.Helper()
	store, err := c.artifacts()
	if err != nil {
		t.Fatal(err)
	}
	all, err := store.List(t.Context(), "c-1")
	return err == nil && slices.ContainsFunc(all, func(a artifact.Artifact) bool { return a.Kind == artifact.PDF })
}

// The PDF of a page the user sent is a file of its own, not the page's copy: a
// change to the page then goes in a copy of the page.
func TestAPageSentAndPrintedIsNoCopy(t *testing.T) {
	pdfStarted(t)
	var given []string
	steps := []fake.Step{fake.Call("start_work", `{"title":"Stampa"}`), {}, {}, {}, fake.Reply("fatto")}
	appAPISetup(t, nil, "models: [openai:m]\n", steps, func(c *cli) { c.press = pressOf(t, &given) }, func(h *harness, _ *serve.Server, call appCall) {
		at := filepath.Join(h.c.uploads(), sentBatch, "p.html")
		writeTexts(t, h.c.uploads(), map[string]string{sentBatch + "/p.html": "<p>uno</p>"})
		steps[1] = fake.Call("edit_pdf", saidJSON(map[string]any{"path": "p.pdf", "from": []any{map[string]string{"path": at}}}))
		steps[2] = fake.Call("read_file", saidJSON(map[string]string{"path": at}))
		steps[3] = editStep(at, "uno", "due")
		sendFiles(t, call, "stampala", "p.html", false)
		if len(given) != 1 || textAt(t, at) != "<p>uno</p>" {
			t.Fatalf("%q %s", given, lastTold(h))
		}
		copies := sentCopiesIn(t, h.c)
		if len(copies) != 1 || filepath.Ext(copies[0].Path) != ".html" || textAt(t, copies[0].Path) != "<p>due</p>" {
			t.Errorf("%+v %s", copies, lastTold(h))
		}
	})
}

// printCall is edit_pdf of the page listino.html, into that PDF.
func printCall(path string, changes ...map[string]any) fake.Step {
	return fake.Call("edit_pdf", saidJSON(map[string]any{"path": path, "from": []any{map[string]string{"path": "listino.html"}}, "changes": changes}))
}

func readPDF(path string) fake.Step {
	return fake.Call("read_document", saidJSON(map[string]string{"path": path}))
}

// In a later request of the app opened again, the PDF says which page it was
// printed from, that page moved too, and is printed again in its place; one
// changed itself since is not.
func TestAPDFKnowsItsPage(t *testing.T) {
	pdfStarted(t)
	var given []string
	work := []fake.Step{fake.Call("start_work", `{"title":"Listino"}`), fake.Call("write_file", `{"path":"listino.html","content":"<p>uno</p>"}`),
		printCall("listino.pdf"), printCall("timbrato.pdf", map[string]any{"action": "watermark", "text": "BOZZA"}),
		fake.Call("organize_files", `{"changes":[{"do":"move","path":"listino.html","to":"pagine/listino.html"}]}`), fake.Reply("fatto"), {}, {}, {}, {}, fake.Reply("fatto")}
	appAPISetup(t, nil, "models: [openai:m]\n", work, func(c *cli) { c.press = pressOf(t, &given) }, func(h *harness, _ *serve.Server, call appCall) {
		ask := func(chat string) {
			settled(t, call, runID(must(t, call, "POST", "/v1/runs", saidJSON(map[string]any{"profile": "default", "conversation": chat, "mode": "accept-edits", "input": "correggi il listino"}), http.StatusCreated)))
		}
		ask("c-1")
		made, _ := filepath.Glob(filepath.Join(pathsec.Real(h.c.sharedFolder()), "*", "listino.pdf"))
		if len(made) != 1 {
			t.Fatal(made, lastTold(h))
		}
		dir := filepath.Dir(made[0])
		page := filepath.Join(dir, "pagine", "listino.html")
		again := func(name string) fake.Step {
			return fake.Call("edit_pdf", saidJSON(map[string]any{"path": filepath.Join(dir, name), "from": []any{map[string]string{"path": page}}}))
		}
		work[6], work[7] = readPDF(made[0]), again("listino.pdf")
		work[8], work[9] = readPDF(filepath.Join(dir, "timbrato.pdf")), again("timbrato.pdf")
		ask("c-1")
		told := lastTold(h)
		for _, w := range []string{"printed from the page", "pagine", "in path this same PDF", "Wrote listino.pdf", "was changed itself since", "from an earlier work"} {
			if !strings.Contains(filepath.ToSlash(told), w) {
				t.Errorf("no %q in %s", w, told)
			}
		}
		if data := textAt(t, made[0]); strings.Contains(data, "listino.html") || strings.Contains(data, filepath.Base(dir)) {
			t.Error("the PDF says where it comes from")
		}
	})
}

// A PDF made in tmp is a step of the agent's: the user is not shown it.
func TestAStepInTmpIsNotShown(t *testing.T) {
	pdfStarted(t)
	var given []string
	steps := []fake.Step{fake.Call("start_work", `{"title":"Prova"}`), fake.Call("write_file", `{"path":"listino.html","content":"<p>uno</p>"}`), printCall("tmp/full.pdf"), fake.Reply("fatto")}
	appAPISetup(t, nil, "models: [openai:m]\n", steps, func(c *cli) { c.press = pressOf(t, &given) }, func(h *harness, _ *serve.Server, call appCall) {
		settled(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","conversation":"c-1","mode":"accept-edits","input":"prova"}`, http.StatusCreated)))
		if told := lastTold(h); !strings.Contains(told, "Created tmp") || showsPDF(t, h.c) {
			t.Error("shown, or not made:", told)
		}
	})
}

// A stamp put by a worker that shows nothing is not lost to a new print: the PDF
// is known to be changed since.
func TestAWorkersStampIsNotPrintedOver(t *testing.T) {
	pdfStarted(t)
	var given []string
	work := []fake.Step{fake.Call("start_work", `{"title":"Listino"}`), fake.Call("write_file", `{"path":"listino.html","content":"<p>uno</p>"}`), printCall("listino.pdf"), fake.Reply("fatto")}
	appAPISetup(t, nil, "models: [openai:m]\n", work, func(c *cli) { c.press = pressOf(t, &given) }, func(h *harness, _ *serve.Server, call appCall) {
		settled(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","conversation":"c-1","mode":"accept-edits","input":"x"}`, http.StatusCreated)))
		made, _ := filepath.Glob(filepath.Join(pathsec.Real(h.c.sharedFolder()), "*", "listino.pdf"))
		if len(made) != 1 {
			t.Fatal(lastTold(h))
		}
		page, _ := h.c.printedFrom(t.Context(), made[0])
		if !h.c.printsAgain([]string{page}, made[0]) {
			t.Fatal("not printed again even before the stamp")
		}
		stamping := agent.NewTool("edit_pdf", "x", func(context.Context, struct {
			Path string `json:"path"`
		}) (agent.ToolOutput, error) {
			return agent.ToolOutput{Content: "ok"}, nil
		})
		in := saidJSON(map[string]any{"path": made[0], "from": []any{map[string]string{"path": made[0]}}, "changes": []any{map[string]string{"action": "watermark", "text": "VISTO"}}})
		h.c.workerAdds = map[string]bool{"timbri": false}
		ctx := delegate.WithCurrent(artifact.WithScope(t.Context(), "c-1"), delegate.Info{Task: 1, Worker: "timbri"})
		if _, err := (showingPDF{showing{Tool: stamping, c: h.c}}).Call(ctx, []byte(in)); err != nil {
			t.Fatal(err)
		}
		if h.c.printsAgain([]string{page}, made[0]) {
			t.Error("the stamp would be printed over")
		}
	})
}
