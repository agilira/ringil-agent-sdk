package main

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/internal/pdfengine"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

const twoPages = "%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R 4 0 R]/Count 2>>endobj\n" +
	"3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 300 400]>>endobj\n4 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 300 400]>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF"

// pdfStarted has the PDF engine there before a run is waited for: checked for
// races, its first start takes more than half a minute (31/12).
func pdfStarted(t *testing.T) {
	t.Helper()
	if _, err := pdfengine.Start(); err != nil {
		t.Fatal(err)
	}
}

// pdfStep turns a page of the PDF at from, into path.
func pdfStep(from, path string) fake.Step {
	return fake.Call("edit_pdf", saidJSON(map[string]any{"path": path, "from": []any{map[string]string{"path": from}},
		"changes": []map[string]any{{"action": "rotate", "pages": "1", "turn": 90}}}))
}

type besideCase struct {
	path  func(root, docs string) string
	start bool   // a work is begun first
	want  string // in the user's folder; "" for in Ringil's
	shut  bool   // the user's folder takes no file
}

// A PDF made from one the user has is put next to it, whatever path the agent
// gives in Ringil's folder, and no empty work is left (31/12).
func TestAPDFGoesBesideTheUsers(t *testing.T) {
	pdfStarted(t)
	for name, x := range map[string]besideCase{
		"its name alone":           {path: func(_, _ string) string { return "girato.pdf" }, want: "girato.pdf"},
		"its name, a work begun":   {path: func(_, _ string) string { return "girato.pdf" }, start: true, want: "girato.pdf"},
		"loose in Ringil's folder": {path: func(root, _ string) string { return filepath.Join(root, "girato.pdf") }, want: "girato.pdf"},
		"in a work by its path":    {path: func(root, _ string) string { return filepath.Join(root, "girato", "girato.pdf") }, start: true, want: "girato.pdf"},
		"out of where it starts":   {path: func(_, _ string) string { return "../girato.pdf" }, start: true, want: "girato.pdf"},
		"in a folder of its own":   {path: func(_, _ string) string { return "parti/uno.pdf" }, want: filepath.Join("parti", "uno.pdf")},
		"where the user said":      {path: func(_, docs string) string { return filepath.Join(docs, "altrove", "girato.pdf") }, want: filepath.Join("altrove", "girato.pdf")},
		"its own name":             {path: func(_, _ string) string { return "m.pdf" }, want: "m-2.pdf"},
		"from the home":            {path: func(_, _ string) string { return "~/altrove/girato.pdf" }, want: filepath.Join("altrove", "girato.pdf")},
		"no file is taken there":   {path: func(_, _ string) string { return "girato.pdf" }, start: true, shut: true},
	} {
		t.Run(name, func(t *testing.T) {
			if x.shut && (runtime.GOOS == "windows" || os.Geteuid() == 0) {
				t.Skip("no folder is shut to it")
			}
			x.run(t)
		})
	}
}

func (x besideCase) run(t *testing.T) {
	steps := []fake.Step{{}, {}, fake.Reply("fatto")}
	docs := pathsec.Real(t.TempDir())
	appAPISetup(t, nil, "models: [openai:m]\n", steps, func(c *cli) { c.home = func() (string, error) { return docs, nil } }, func(h *harness, _ *serve.Server, call appCall) {
		away := t.TempDir() // the tests' folders are not of a moment
		for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
			t.Setenv(v, away)
		}
		root := pathsec.Real(h.c.sharedFolder())
		at := filepath.Join(docs, "m.pdf")
		writeTexts(t, docs, map[string]string{"m.pdf": twoPages + "\n% edit_pdf\n"})
		steps[0], steps[1] = readStep(at), pdfStep(at, x.path(root, docs))
		if x.start {
			steps[0] = fake.Call("start_work", `{"title":"Girato"}`)
		}
		if x.shut {
			if err := os.Chmod(docs, 0o500); err != nil { // #nosec G302 -- a folder
				t.Fatal(err)
			}
			defer func() { _ = os.Chmod(docs, 0o700) }() // #nosec G302 -- a folder
		}
		settled(t, call, runID(must(t, call, "POST", "/v1/runs", saidJSON(map[string]any{"profile": "default", "conversation": "c-1", "mode": "accept-edits", "input": "gira " + at}), http.StatusCreated)))
		x.check(t, root, docs, at, lastTold(h))
	})
}

func (x besideCase) check(t *testing.T, root, docs, at, told string) {
	made, _ := filepath.Glob(filepath.Join(root, "*", "*.pdf"))
	works, _ := filepath.Glob(filepath.Join(root, "girato*"))
	if x.want == "" {
		if len(made) != 1 || !strings.Contains(told, "not in the folder of the user's PDF") {
			t.Errorf("%v: %s", made, told)
		}
		return
	}
	if !there(filepath.Join(docs, x.want)) || len(made) != 0 || len(works) != 0 || textAt(t, at) != twoPages+"\n% edit_pdf\n" || there(filepath.Join(docs, "~")) {
		t.Errorf("made %v, works %v: %s", made, works, told)
	}
}

// Corrected, or made anew, a PDF of the run is the same file: no trail of
// copies is left, and the user's own is not touched.
func TestAPDFCorrectedIsTheSameFile(t *testing.T) {
	pdfStarted(t)
	const marked = twoPages + "\n% edit_pdf\n"
	for name, x := range map[string]struct {
		calls [][2]string // from, path; a name alone in from is as the agent gives it
		want  []string
	}{
		"corrected":              {[][2]string{{"D/v.pdf", "x.pdf"}, {"D/x.pdf", "x.pdf"}, {"D/x.pdf", "x.pdf"}}, []string{"v.pdf", "x.pdf"}},
		"corrected by its name":  {[][2]string{{"D/v.pdf", "x.pdf"}, {"x.pdf", "x.pdf"}}, []string{"v.pdf", "x.pdf"}},
		"two of one name":        {[][2]string{{"D/v.pdf", "R/uno/doc.pdf"}, {"D/w.pdf", "R/due/doc.pdf"}, {"D/w.pdf", "R/due/doc.pdf"}}, []string{"doc-2.pdf", "doc.pdf", "v.pdf", "w.pdf"}},
		"made anew after a step": {[][2]string{{"D/v.pdf", "x.pdf"}, {"D/x.pdf", "finale.pdf"}, {"D/v.pdf", "finale.pdf"}}, []string{"finale.pdf", "v.pdf", "x.pdf"}},
		"made anew":              {[][2]string{{"D/v.pdf", "v.pdf"}, {"D/v.pdf", "v.pdf"}, {"D/v.pdf", "v.pdf"}}, []string{"v-2.pdf", "v.pdf"}},
		"its new name corrected": {[][2]string{{"D/v.pdf", "v.pdf"}, {"D/v-2.pdf", "v-2.pdf"}, {"D/v-2.pdf", "v.pdf"}}, []string{"v-2.pdf", "v.pdf"}},
	} {
		t.Run(name, func(t *testing.T) {
			docs := pathsec.Real(t.TempDir())
			steps := make([]fake.Step, len(x.calls)+1)
			for i, c := range x.calls {
				steps[i] = pdfStep(strings.Replace(c[0], "D/", docs+string(filepath.Separator), 1), c[1])
			}
			steps[len(x.calls)] = fake.Reply("fatto")
			appAPISetup(t, nil, "models: [openai:m]\n", steps, func(c *cli) { c.home = func() (string, error) { return docs, nil } }, func(h *harness, _ *serve.Server, call appCall) {
				away := t.TempDir()
				for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
					t.Setenv(v, away)
				}
				writeTexts(t, docs, map[string]string{"v.pdf": marked})
				if strings.HasPrefix(x.calls[0][1], "R/") {
					writeTexts(t, docs, map[string]string{"w.pdf": marked})
					for i, c := range x.calls {
						steps[i] = pdfStep(filepath.Join(docs, c[0][2:]), filepath.Join(pathsec.Real(h.c.sharedFolder()), c[1][2:]))
					}
				}
				settled(t, call, runID(must(t, call, "POST", "/v1/runs", saidJSON(map[string]any{"profile": "default", "conversation": "c-1", "mode": "accept-edits", "input": "gira v.pdf"}), http.StatusCreated)))
				var got []string
				all, _ := filepath.Glob(filepath.Join(docs, "*.pdf"))
				for _, p := range all {
					got = append(got, filepath.Base(p))
				}
				if !slices.Equal(got, x.want) || textAt(t, filepath.Join(docs, "v.pdf")) != marked {
					t.Errorf("%v: %s", got, lastTold(h))
				}
			})
		})
	}
}

// What is Ringil's, or of a moment, is not a folder of the user's.
func TestTheirs(t *testing.T) {
	root, docs, away := pathsec.Real(t.TempDir()), pathsec.Real(t.TempDir()), pathsec.Real(t.TempDir())
	for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(v, away)
	}
	c := &cli{shop: newWorkshop(root), links: []string{filepath.Join(docs, "legata")}}
	c.configDir, c.dataDir = func() (string, error) { return filepath.Join(docs, "config"), nil }, func() (string, error) { return filepath.Join(docs, "data"), nil }
	for at, theirs := range map[string]bool{
		filepath.Join(docs, "a.pdf"): true, filepath.Join(docs, "legata", "a.pdf"): false,
		filepath.Join(root, "volantino", "a.pdf"): false, filepath.Join(away, "a.pdf"): false,
	} {
		writeTexts(t, filepath.Dir(at), map[string]string{"a.pdf": twoPages})
		in := saidJSON(map[string]any{"path": "b.pdf", "from": []any{map[string]string{"path": at}}})
		if _, dir := c.theirs([]byte(in)); (dir != "") != theirs || theirs && dir != docs {
			t.Errorf("%s: %q", at, dir)
		}
	}
	c.inboxRoot = filepath.Join(docs, "inbox")
	for _, at := range []string{"inbox/tg-1", "config/ringil/x", "data/inbox"} {
		writeTexts(t, filepath.Join(docs, at), map[string]string{"a.pdf": twoPages})
		if _, dir := c.theirs([]byte(saidJSON(map[string]any{"path": "b.pdf", "from": []any{map[string]string{"path": filepath.Join(docs, at, "a.pdf")}}}))); dir != "" {
			t.Error(at, dir)
		}
	}
	c.shop.project = true // a project says where its files go
	if _, dir := c.theirs([]byte(saidJSON(map[string]any{"path": "b.pdf", "from": []any{map[string]string{"path": filepath.Join(docs, "a.pdf")}}}))); dir != "" {
		t.Error("in a project", dir)
	}
}

func TestToTheirsNilHomeAndNotOver(t *testing.T) {
	root, docs, away := pathsec.Real(t.TempDir()), pathsec.Real(t.TempDir()), pathsec.Real(t.TempDir())
	for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(v, away)
	}
	c := &cli{shop: newWorkshop(root)}
	c.configDir = func() (string, error) { return filepath.Join(docs, "config"), nil }
	c.dataDir = func() (string, error) { return filepath.Join(docs, "data"), nil }
	writeTexts(t, docs, map[string]string{"v.pdf": twoPages, "a.pdf": twoPages, "report.pdf": twoPages})
	v, a, report := filepath.Join(docs, "v.pdf"), filepath.Join(docs, "a.pdf"), filepath.Join(docs, "report.pdf")

	// nil c.home with ~/ path must not panic
	inHome := []byte(saidJSON(map[string]any{"path": "~/altrove/girato.pdf", "from": []any{map[string]string{"path": v}}}))
	if got := c.toTheirs(t.Context(), inHome); len(got) == 0 {
		t.Fatal("empty output from toTheirs")
	}

	// colliding with an unrelated existing file picks a free name instead of overwriting it
	inReport := []byte(saidJSON(map[string]any{"path": "report.pdf", "from": []any{map[string]string{"path": v}}}))
	if got := c.notOver(inReport, report); got != filepath.Join(docs, "report-2.pdf") {
		t.Errorf("existing unrelated file: got %q, want %q", got, filepath.Join(docs, "report-2.pdf"))
	}

	// merging [v-2.pdf, a.pdf] into path v.pdf must pick v-3.pdf instead of overwriting v-2.pdf
	v2 := filepath.Join(docs, "v-2.pdf")
	inFirst := []byte(saidJSON(map[string]any{"path": "v.pdf", "from": []any{map[string]string{"path": v}}}))
	if got := c.notOver(inFirst, v); got != v2 {
		t.Fatalf("first rename: got %q, want %q", got, v2)
	}
	writeTexts(t, docs, map[string]string{"v-2.pdf": twoPages})
	inMerge := []byte(saidJSON(map[string]any{"path": "v.pdf", "from": []any{map[string]string{"path": v2}, map[string]string{"path": a}}}))
	if got := c.notOver(inMerge, v); got != filepath.Join(docs, "v-3.pdf") {
		t.Errorf("merge onto v-2.pdf: got %q, want %q", got, filepath.Join(docs, "v-3.pdf"))
	}
}
