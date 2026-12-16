package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/revision"
)

// writer is a file tool named name that writes text to path.
func writer(name, text string) agent.Tool {
	return agent.NewTool(name, "", func(_ context.Context, in struct {
		Path string `json:"path"`
	}) (string, error) {
		return "written", os.WriteFile(in.Path, []byte(text), 0o600)
	})
}

func agentWrites(t *testing.T, c *cli, work, tool, path, text string) {
	t.Helper()
	wrapped := c.showMade([]agent.Tool{writer(tool, text)}, work)[0]
	input, _ := json.Marshal(map[string]string{"path": path})
	if _, err := wrapped.Call(artifact.WithScope(context.Background(), "conv-1"), input); err != nil {
		t.Fatal(err)
	}
}

func docSteps(t *testing.T, c *cli, doc string) []revision.Step {
	t.Helper()
	shelf, err := c.revisions()
	if err != nil {
		t.Fatal(err)
	}
	steps, _, err := shelf.Steps(revision.KeyOf(doc))
	if err != nil {
		t.Fatal(err)
	}
	return steps
}

// The agent's edits of a document, its text and its style, are a step
// of its turn, the document as it was before kept.
func TestTheAgentsEditsOfADocumentAreAStep(t *testing.T) {
	c, work := showingCli(t)
	work, _ = filepath.EvalSymlinks(work)
	doc := filepath.Join(work, "Preventivo.md")
	if err := os.WriteFile(doc, []byte("# draft"), 0o600); err != nil {
		t.Fatal(err)
	}
	agentWrites(t, c, work, "edit_file", doc, "# Preventivo")
	agentWrites(t, c, work, "write_file", revision.StyleOf(doc), `{"page":{"size":"A4"}}`)
	steps := docSteps(t, c, doc)
	if len(steps) != 2 || steps[0].By != revision.Outside || steps[0].Files["Preventivo.md"] != "# draft" {
		t.Fatalf("steps %+v", steps)
	}
	last := steps[1]
	if last.By != revision.Agent || last.Files["Preventivo.md"] != "# Preventivo" || last.Files["Preventivo.style.json"] == "" {
		t.Fatalf("the agent's step %+v", last)
	}
}

// A file that is no document has no steps; a document made new starts
// with the agent's step.
func TestOnlyDocumentsHaveSteps(t *testing.T) {
	c, work := showingCli(t)
	work, _ = filepath.EvalSymlinks(work)
	page := filepath.Join(work, "page.html")
	agentWrites(t, c, work, "write_file", page, "<h1>x</h1>")
	if steps := docSteps(t, c, page); len(steps) != 0 {
		t.Fatalf("a page has steps: %+v", steps)
	}
	doc := filepath.Join(work, "Nuovo.md")
	agentWrites(t, c, work, "write_file", doc, "# Nuovo")
	if steps := docSteps(t, c, doc); len(steps) != 1 || steps[0].By != revision.Agent {
		t.Fatalf("a new document: %+v", steps)
	}
}

// The app's server and the agent share one shelf, so that their writes
// take turns.
func TestOneShelfForTheProcess(t *testing.T) {
	c, _ := showingCli(t)
	a, err := c.revisions()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := c.revisions()
	if a != b {
		t.Fatal("two shelves")
	}
}

// A style the agent writes wrong is said to it at once, each value by
// its place, so that it mends it in its turn.
func TestAWrongStyleIsSaidToTheAgent(t *testing.T) {
	c, work := showingCli(t)
	work, _ = filepath.EvalSymlinks(work)
	doc := filepath.Join(work, "Menu.md")
	if err := os.WriteFile(doc, []byte("# Menu"), 0o600); err != nil {
		t.Fatal(err)
	}
	wrapped := c.showMade([]agent.Tool{writer("write_file", `{"colors":{"text":"#dddddd"},"page":{"size":"A3"}}`)}, work)[0]
	input, _ := json.Marshal(map[string]string{"path": revision.StyleOf(doc)})
	out, err := wrapped.Call(artifact.WithScope(context.Background(), "conv-1"), input)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"colors.text", "page.size"} {
		if !strings.Contains(out.Content, want) {
			t.Errorf("not said: %s in %q", want, out.Content)
		}
	}
	good := c.showMade([]agent.Tool{writer("write_file", `{"page":{"size":"A5"}}`)}, work)[0]
	out, _ = good.Call(artifact.WithScope(context.Background(), "conv-1"), input)
	if strings.Contains(out.Content, "style") {
		t.Errorf("a good style said wrong: %q", out.Content)
	}
}

// A run and the server share the shelf: the run's writes wait for the
// app's save (audit 16/12: forRun opened one of its own).
func TestARunSharesTheServersShelf(t *testing.T) {
	c, _ := showingCli(t)
	data := t.TempDir()
	c.dataDir = func() (string, error) { return data, nil }
	a, err := c.revisions()
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.forRun().revisions()
	if err != nil || a != b {
		t.Fatal("a run has a shelf of its own")
	}
}
