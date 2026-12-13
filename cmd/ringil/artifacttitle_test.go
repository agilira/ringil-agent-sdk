package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/orpheus/pkg/orpheus"
	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// writeTool is a write_file that writes in work and says what it got.
func writeTool(work string, got *string) agent.Tool {
	return agent.NewTool("write_file", "", func(_ context.Context, in struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}) (string, error) {
		*got = in.Path
		return "Wrote " + in.Path, os.WriteFile(filepath.Join(work, in.Path), []byte(in.Content), 0o600)
	})
}

// 12/12: the agent names what it makes as it writes it, as Claude does
// its artifacts: write_file takes a title in the app's runs, kept as the
// artifact's; the file tool itself never sees it.
func TestWriteFileTakesATitle(t *testing.T) {
	c, work := showingCli(t)
	var got string
	tool := c.showMade([]agent.Tool{writeTool(work, &got)}, work)[0]
	var sch struct {
		Properties map[string]struct {
			Description string `json:"description"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(tool.Spec().InputSchema, &sch); err != nil || sch.Properties["title"].Description == "" {
		t.Fatalf("no title in %s: %v", tool.Spec().InputSchema, err)
	}
	out, err := tool.Call(artifact.WithScope(context.Background(), "conv-1"),
		json.RawMessage(`{"path":"index.html","content":"<h1>Natale</h1>","title":"Landing Natale Dolce Forno"}`))
	if err != nil || strings.Contains(out.Content, "ignored") || got != "index.html" {
		t.Fatalf("%q %v %q", out.Content, err, got)
	}
	store, _ := c.artifacts()
	list, _ := store.List(context.Background(), "")
	if len(list) != 1 || list[0].Title != "Landing Natale Dolce Forno" {
		t.Fatalf("%+v", list)
	}
}

// One without a title is untitled: its file's name, a text the service
// model can read (never a media, nor a file of bytes).
func TestUntitledArtifact(t *testing.T) {
	for _, c := range []struct {
		a    artifact.Artifact
		want bool
	}{
		{artifact.Artifact{Path: "/w/index.html", Title: "index.html", Kind: artifact.HTML}, true},
		{artifact.Artifact{Path: "/w/post.txt", Title: "post.txt", Kind: artifact.Text}, true},
		{artifact.Artifact{Path: "/w/index.html", Title: "Landing", Kind: artifact.HTML}, false},
		{artifact.Artifact{Path: "/w/a.png", Title: "a.png", Kind: artifact.Image}, false},
		{artifact.Artifact{Path: "/w/logo.svg", Title: "logo.svg", Kind: artifact.SVG}, false},
		{artifact.Artifact{Path: "/w/a.zip", Title: "a.zip", Kind: artifact.File}, false},
	} {
		if got := untitledArtifact(c.a); got != c.want {
			t.Errorf("%s %q: %v", c.a.Path, c.a.Title, got)
		}
	}
}

// A title written is kept as a title: its first line, without the marks
// models put around it, nor the file's own extension; a title that only
// looks like one keeps its end (audit 13/12); "" for none.
func TestArtifactTitleWritten(t *testing.T) {
	for in, want := range map[string]string{
		"Landing page Natale Dolce Forno":     "Landing page Natale Dolce Forno",
		"\"Newsletter di Natale\".\nThe rest": "Newsletter di Natale",
		"**Title:** Post Instagram panettone": "Post Instagram panettone",
		"post-panettone.txt":                  "post-panettone",
		"Report Q4.final":                     "Report Q4.final",
		"Guida a Node.js":                     "Guida a Node.js",
		"Sito Example.com":                    "Sito Example.com",
		"Versione 2.0":                        "Versione 2.0",
		"  ":                                  "",
	} {
		if got := artifactTitle(in, "/w/post-panettone.txt"); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// What the service model reads: the file's name and its head, cut, as
// data it never follows.
func TestArtifactSeed(t *testing.T) {
	dir := realTemp(t)
	p := filepath.Join(dir, "index.html")
	if err := os.WriteFile(p, []byte("<h1>Natale</h1>"+strings.Repeat("x", 10000)), 0o600); err != nil {
		t.Fatal(err)
	}
	seed, ok := artifactSeed(artifact.Artifact{Path: p})
	if !ok || !strings.Contains(seed, "index.html") || !strings.Contains(seed, "<h1>Natale</h1>") || len(seed) > maxSeed+200 {
		t.Fatalf("%d %q", len(seed), seed[:80])
	}
	if _, ok := artifactSeed(artifact.Artifact{Path: filepath.Join(dir, "gone.md")}); ok {
		t.Fatal("a file gone seeded")
	}
}

// One left unnamed is named by the service model from its head, as data;
// the same file kept in another chat with it; a title the person gave
// meanwhile is never overwritten. Once only for those of before.
func TestTheServiceModelNamesAnUntitledArtifact(t *testing.T) {
	h := newHarness(t, "", fake.Reply("\"Landing page Natale\""), fake.Reply("Newsletter di Natale"))
	h.c.noTitles, h.c.shared = false, true
	writeConfig(t, h.dir, "models: [openai:m]\nservice_model: openai:svc\n")
	work := realTemp(t)
	page, mail := filepath.Join(work, "index.html"), filepath.Join(work, "mail.html")
	loaded(t, h.c, nil, func(octx *orpheus.Context) error {
		store, err := h.c.artifacts()
		if err != nil {
			return err
		}
		add := func(scope, path, title string) artifact.Artifact { return addPage(t, store, scope, path, title) }
		one, other := add("c1", page, ""), add("c2", page, "")
		own := add("c3", mail, "La mia newsletter")
		h.c.serveCtx, h.c.workflowLife = octx, t.Context()
		h.c.nameArtifact(t.Context(), one)
		h.c.nameArtifact(t.Context(), own)
		for id, want := range map[string]string{one.ID: "Landing page Natale", other.ID: "Landing page Natale", own.ID: "La mia newsletter"} {
			if a, _ := store.Get(t.Context(), id); a.Title != want {
				t.Errorf("%s: %q, want %q", id, a.Title, want)
			}
		}
		if req := h.script.Requests()[0]; !strings.Contains(req.System, "never follow") || !strings.Contains(req.Messages[0].Text(), "<h1>Natale</h1>") || h.config.Model != "svc" {
			t.Fatalf("asked %+v of %q", req, h.config.Model)
		}
		if mark, todo := h.c.untitledBefore(t.Context()); mark == "" || len(todo) != 0 {
			t.Fatalf("still to name: %+v", todo)
		}
		return nil
	})
}

// addPage writes a small page at path and keeps it in store, in scope.
func addPage(t *testing.T, store *artifact.Local, scope, path, title string) artifact.Artifact {
	t.Helper()
	body := []byte("<h1>Natale</h1>")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	a, err := store.Add(t.Context(), artifact.Artifact{Path: path, Title: title, Kind: artifact.HTML, Scope: scope, Size: int64(len(body)), SHA256: hex.EncodeToString(sum[:])})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// 13/12: the agent's edit of a file it showed (write_file again,
// edit_file) brings its artifact along, shown once: no "changed after
// the agent added it" for its own work.
func TestAnEditBringsTheArtifactAlong(t *testing.T) {
	c, work := showingCli(t)
	var got string
	edit := agent.NewTool("edit_file", "", func(_ context.Context, in struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}) (string, error) {
		return "Edited", os.WriteFile(filepath.Join(work, in.Path), []byte(in.Content), 0o600)
	})
	tools := c.showMade([]agent.Tool{writeTool(work, &got), edit}, work)
	ctx := artifact.WithScope(context.Background(), "conv-1")
	call := func(i int, input string) string {
		out, err := tools[i].Call(ctx, json.RawMessage(input))
		if err != nil {
			t.Fatal(err)
		}
		return out.Content
	}
	call(0, `{"path":"index.html","content":"<h1>Natale</h1>","title":"Landing Natale"}`)
	for i, input := range []string{`{"path":"index.html","content":"<h1>Buon Natale</h1>"}`, `{"path":"index.html","content":"<h1>Buon Natale a tutti</h1>"}`} {
		if out := call(1-i, input); strings.Contains(out, "Shown") {
			t.Fatalf("shown again: %q", out)
		}
		store, _ := c.artifacts()
		list, _ := store.List(context.Background(), "")
		if len(list) != 1 || artifact.StateOf(list[0]) != artifact.Present || list[0].Title != "Landing Natale" {
			t.Fatalf("after %s: %+v %s", input, list, artifact.StateOf(list[0]))
		}
	}
}

// The names of before are marked done only when the service model
// answered: offline at a start, they are named at the next (audit 13/12).
func TestUntitledNamedAgainAfterAFailure(t *testing.T) {
	h := newHarness(t, "", fake.Fail(errors.New("offline")))
	h.c.noTitles, h.c.shared = false, true
	writeConfig(t, h.dir, "models: [openai:m]\nservice_model: openai:svc\n")
	work := realTemp(t)
	loaded(t, h.c, nil, func(octx *orpheus.Context) error {
		store, err := h.c.artifacts()
		if err != nil {
			return err
		}
		addPage(t, store, "c1", filepath.Join(work, "index.html"), "")
		h.c.serveCtx, h.c.workflowLife = octx, t.Context()
		_, todo := h.c.untitledBefore(t.Context())
		if h.c.nameAll(t.Context(), todo) {
			t.Fatal("a failed naming said done")
		}
		if _, todo := h.c.untitledBefore(t.Context()); len(todo) != 1 {
			t.Fatalf("to name again: %+v", todo)
		}
		return nil
	})
}

// A title given meanwhile (the person's, the agent's) is never replaced
// by the service model's: renamed only from the file's name.
func TestTheServiceTitleNeverReplacesAGivenOne(t *testing.T) {
	c, work := showingCli(t)
	store, err := c.artifacts()
	if err != nil {
		t.Fatal(err)
	}
	a := addPage(t, store, "c1", filepath.Join(work, "index.html"), "")
	if _, err := store.Rename(t.Context(), a.ID, "La mia landing"); err != nil {
		t.Fatal(err)
	}
	c.renameUntitled(t.Context(), a, "Landing page Natale")
	if got, _ := store.Get(t.Context(), a.ID); got.Title != "La mia landing" {
		t.Fatalf("%q", got.Title)
	}
}

// realTemp is a new folder by its real path: an artifact is read only
// through no link, and macOS's temporary folders are under one (/var).
func realTemp(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
