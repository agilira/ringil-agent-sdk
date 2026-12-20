// document_test.go: a document written from the app, and its steps
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/revision"
)

type docServer struct {
	*artifactServer
	shelf *revision.Shelf
	doc   artifact.Artifact
}

// docAPI is a server keeping steps, with one document, Preventivo.md,
// in chat1.
func docAPI(t *testing.T) *docServer {
	t.Helper()
	shelf, err := revision.Open(filepath.Join(t.TempDir(), "revisions"))
	if err != nil {
		t.Fatal(err)
	}
	s := artifactAPIWith(t, false, func(cfg *Config) { cfg.Revisions = shelf })
	path := filepath.Join(s.dir, "Preventivo.md")
	doc := keepDoc(t, s.arts, path, "# Preventivo\n")
	return &docServer{artifactServer: s, shelf: shelf, doc: doc}
}

func keepDoc(t *testing.T, arts *artifact.Local, path, text string) artifact.Artifact {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(text))
	a, err := arts.Add(context.Background(), artifact.Artifact{
		Path: path, Title: "Preventivo", Kind: artifact.Markdown, MediaType: "text/markdown",
		Scope: "chat1", Size: int64(len(text)), SHA256: hex.EncodeToString(sum[:]),
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// version is the version GET content says the document is at.
func (d *docServer) version() string {
	d.t.Helper()
	req, _ := http.NewRequest("GET", d.url+"/v1/artifacts/"+d.doc.ID+"/content", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		d.t.Fatal(err)
	}
	_ = resp.Body.Close()
	v := resp.Header.Get("ETag")
	if v == "" {
		d.t.Fatal("no ETag on a document's content")
	}
	return v
}

func (d *docServer) put(text, version string) (int, string) {
	d.t.Helper()
	h := []string{"Content-Type", "text/markdown; charset=utf-8"}
	if version != "" {
		h = append(h, "If-Match", version)
	}
	return d.do("PUT", "/v1/artifacts/"+d.doc.ID+"/content", text, h...)
}

func (d *docServer) text() string {
	d.t.Helper()
	data, err := os.ReadFile(d.doc.Path)
	if err != nil {
		d.t.Fatal(err)
	}
	return string(data)
}

func TestTheAppSavesADocument(t *testing.T) {
	d := docAPI(t)
	code, body := d.put("# Preventivo\n\nGentile cliente…\n", d.version())
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	if d.text() != "# Preventivo\n\nGentile cliente…\n" {
		t.Fatalf("file %q", d.text())
	}
	var out struct {
		Version string `json:"version"`
	}
	if json.Unmarshal([]byte(body), &out) != nil || out.Version != d.version() {
		t.Fatalf("answered version %q, now %q", out.Version, d.version())
	}
	// written by the app, the document is as Ringil knows it: not "changed"
	got, _ := d.arts.Get(context.Background(), d.doc.ID)
	if artifact.StateOf(got) != artifact.Present {
		t.Fatalf("state %q after the app's save", artifact.StateOf(got))
	}
	steps, _, _ := d.shelf.Steps(revision.KeyOf(d.doc.Path))
	if len(steps) != 2 || steps[0].By != revision.Outside || steps[1].By != revision.Person {
		t.Fatalf("steps %+v", steps)
	}
}

func TestASaveKeepsTheDocumentKnownInEveryChat(t *testing.T) {
	d := docAPI(t)
	other := d.doc
	other.ID, other.Scope = "", "chat2"
	shown, err := d.arts.Add(context.Background(), other)
	if err != nil {
		t.Fatal(err)
	}
	d.put("# saved\n", d.version())
	got, _ := d.arts.Get(context.Background(), shown.ID)
	if artifact.StateOf(got) != artifact.Present {
		t.Fatalf("in the other chat: %q", artifact.StateOf(got))
	}
}

func TestASaveNeverOverwritesWhatTheAgentWroteMeanwhile(t *testing.T) {
	d := docAPI(t)
	read := d.version()
	// at once and of the same size, its time and inode the same as the
	// disk's tick allows (audit 16/12): the text tells them apart
	before, _ := os.Stat(d.doc.Path)
	if err := os.WriteFile(d.doc.Path, []byte("# Preventivo by Agent\n"[:before.Size()]), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(d.doc.Path, before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}
	agents := d.text()
	code, body := d.put("# my old copy\n", read)
	if code != http.StatusConflict || !strings.Contains(body, `"version"`) {
		t.Fatalf("%d %s", code, body)
	}
	if d.text() != agents {
		t.Fatalf("the agent's text was overwritten: %q", d.text())
	}
}

func TestASaveSaysWhichVersionItWrites(t *testing.T) {
	d := docAPI(t)
	if code, body := d.put("x", ""); code != http.StatusPreconditionRequired {
		t.Fatalf("no If-Match: %d %s", code, body)
	}
}

func TestASaveIsText(t *testing.T) {
	d := docAPI(t)
	if code, body := d.put("bad \xff text", d.version()); code != http.StatusBadRequest {
		t.Fatalf("not UTF-8: %d %s", code, body)
	}
	if code, _ := d.put(strings.Repeat("x", 17<<20), d.version()); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("too large: %d", code)
	}
	if d.text() != "# Preventivo\n" {
		t.Fatalf("file changed: %q", d.text())
	}
}

func TestOnlyADocumentsTextIsWritten(t *testing.T) {
	d := docAPI(t)
	page := filepath.Join(d.dir, "page.html")
	data, _ := os.ReadFile(page)
	sum := sha256.Sum256(data)
	a, err := d.arts.Add(context.Background(), artifact.Artifact{Path: page, Title: "Page", Kind: artifact.HTML, MediaType: "text/html",
		Scope: "chat1", Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])})
	if err != nil {
		t.Fatal(err)
	}
	code, _ := d.do("PUT", "/v1/artifacts/"+a.ID+"/content", "<p>x</p>", "If-Match", `"x"`)
	if code != http.StatusBadRequest {
		t.Fatalf("a page written: %d", code)
	}
}

func TestADocumentThroughALinkIsNotWritten(t *testing.T) {
	d := docAPI(t)
	outside := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(d.doc.Path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, d.doc.Path); err != nil {
		t.Skip("no symlinks here")
	}
	code, _ := d.put("overwritten", `"x"`)
	if code != http.StatusNotFound {
		t.Fatalf("through a link: %d", code)
	}
	if data, _ := os.ReadFile(outside); string(data) != "secret" {
		t.Fatalf("the file the link leads to was written: %q", data)
	}
}

func TestBackUndoesTheAgentsTurn(t *testing.T) {
	d := docAPI(t)
	d.put("# Preventivo\n\nmy words\n", d.version())
	// the agent's turn: text and a style
	before, _ := revision.Read(d.doc.Path)
	after := revision.Files{"Preventivo.md": "# PREVENTIVO\n\nmy words, formatted\n", "Preventivo.style.json": `{"page":{"size":"A4"}}`}
	if err := revision.Apply(d.doc.Path, after); err != nil {
		t.Fatal(err)
	}
	if err := d.shelf.Record(revision.KeyOf(d.doc.Path), revision.Author{By: revision.Agent, Run: "run-1"}, before, after); err != nil {
		t.Fatal(err)
	}
	var step struct {
		Version string `json:"version"`
		At      int    `json:"at"`
		By      string `json:"by"`
	}
	d.json("POST", "/v1/artifacts/"+d.doc.ID+"/back", http.StatusOK, &step)
	if d.text() != "# Preventivo\n\nmy words\n" || step.By != revision.Person {
		t.Fatalf("back to %q, %+v", d.text(), step)
	}
	if _, err := os.Lstat(revision.StyleOf(d.doc.Path)); !os.IsNotExist(err) {
		t.Fatal("the agent's style stays after going back")
	}
	if step.Version != d.version() {
		t.Fatalf("version %q, file at %q", step.Version, d.version())
	}
	d.json("POST", "/v1/artifacts/"+d.doc.ID+"/forward", http.StatusOK, &step)
	if !strings.Contains(d.text(), "formatted") {
		t.Fatalf("forward to %q", d.text())
	}
	code, _ := d.do("POST", "/v1/artifacts/"+d.doc.ID+"/forward", "")
	if code != http.StatusConflict {
		t.Fatalf("forward past the last: %d", code)
	}
}

func TestBackKeepsAChangeMadeElsewhere(t *testing.T) {
	// the file edited in another program, then Back: that edit is a step,
	// Forward brings it back
	d := docAPI(t)
	d.put("# mine\n", d.version())
	if err := os.WriteFile(d.doc.Path, []byte("# edited elsewhere\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d.json("POST", "/v1/artifacts/"+d.doc.ID+"/back", http.StatusOK, nil)
	if d.text() != "# mine\n" {
		t.Fatalf("back to %q", d.text())
	}
	d.json("POST", "/v1/artifacts/"+d.doc.ID+"/forward", http.StatusOK, nil)
	if d.text() != "# edited elsewhere\n" {
		t.Fatalf("forward to %q", d.text())
	}
}

func TestTheStepsListed(t *testing.T) {
	d := docAPI(t)
	d.put("# one\n", d.version())
	var out struct {
		At    int `json:"at"`
		Steps []struct {
			By string    `json:"by"`
			At time.Time `json:"at"`
		} `json:"steps"`
		Back    bool `json:"back"`
		Forward bool `json:"forward"`
	}
	d.json("GET", "/v1/artifacts/"+d.doc.ID+"/steps", http.StatusOK, &out)
	if out.At != 1 || len(out.Steps) != 2 || out.Steps[1].By != revision.Person || out.Steps[1].At.IsZero() {
		t.Fatalf("%+v", out)
	}
	// the bar's Undo and Redo: a step back that changes it, none ahead
	if !out.Back || out.Forward {
		t.Fatalf("back %v forward %v", out.Back, out.Forward)
	}
}

// A run says what is open beside its chat (OpenOf), checked: an artifact
// this server keeps and there, of any kind, its Canvas and its tabs; no
// run is told one that is not.
func TestARunKnowsWhatIsOpen(t *testing.T) {
	arts, err := artifact.NewLocal(filepath.Join(t.TempDir(), "artifacts"))
	if err != nil {
		t.Fatal(err)
	}
	dir := realTemp(t)
	doc := keepDoc(t, arts, filepath.Join(dir, "Preventivo.md"), "# Preventivo\n")
	page := keepDoc(t, arts, filepath.Join(dir, "page.md"), "x")
	if err := os.Rename(page.Path, filepath.Join(dir, "page.html")); err != nil { // no longer there
		t.Fatal(err)
	}
	var seen []Open
	p := Profile{Name: "default", New: func(ctx context.Context) (Instance, error) {
		seen = append(seen, OpenOf(ctx))
		a, err := agent.New(agent.Config{Provider: fake.New(fake.Reply("ok"))})
		return Instance{Agent: a}, err
	}}
	a := newAPI(t, Config{Profiles: []Profile{p}, Artifacts: arts})
	a.runBody(`{"profile":"default","open":{"artifact":"`+doc.ID+`","canvas":true,"tabs":["`+page.ID+`"]},"input":"format it"}`, http.StatusCreated)
	if want := []Open{{Artifact: doc.ID, Canvas: true, Tabs: []string{page.ID}}}; !reflect.DeepEqual(seen, want) {
		t.Fatalf("seen %+v, want %+v", seen, want)
	}
	many := strings.Repeat(`"x",`, maxOpenTabs) + `"x"`
	for _, bad := range []string{
		`{"artifact":"no-such-artifact"}`,
		`{"artifact":"` + page.ID + `"}`,
		`{"canvas":true}`,
		`{"tabs":["` + doc.ID + `"]}`,
		`{"artifact":"` + doc.ID + `","tabs":[` + many + `]}`,
	} {
		if code, out := a.do("POST", "/v1/runs", `{"profile":"default","open":`+bad+`,"input":"x"}`); code != http.StatusBadRequest {
			t.Fatalf("open %s: %d %s", bad, code, out)
		}
	}
	// Regression: an open tab from another scope is rejected.
	otherPath := filepath.Join(dir, "Other.md")
	if err := os.WriteFile(otherPath, []byte("# Other\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("# Other\n"))
	other, err := arts.Add(context.Background(), artifact.Artifact{
		Path: otherPath, Title: "Other", Kind: artifact.Markdown, MediaType: "text/markdown",
		Scope: "chat2", Size: int64(len("# Other\n")), SHA256: hex.EncodeToString(sum[:]),
	})
	if err != nil {
		t.Fatal(err)
	}
	if code, out := a.do("POST", "/v1/runs", `{"profile":"default","open":{"artifact":"`+doc.ID+`","tabs":["`+other.ID+`"]},"input":"x"}`); code != http.StatusBadRequest {
		t.Fatalf("cross-scope tab accepted: %d %s", code, out)
	}
	samePath := filepath.Join(dir, "Same.md")
	same := keepDoc(t, arts, samePath, "# Same\n")
	a.runBody(`{"profile":"default","open":{"artifact":"`+doc.ID+`","tabs":["`+same.ID+`"]},"input":"x"}`, http.StatusCreated)
}

func TestDeleteDocumentForgetsItsSteps(t *testing.T) {
	d := docAPI(t)
	d.put("# updated\n", d.version())
	if steps, _, err := d.shelf.Steps(revision.KeyOf(d.doc.Path)); err != nil || len(steps) != 2 {
		t.Fatalf("before delete: len=%d err=%v", len(steps), err)
	}
	d.json("DELETE", "/v1/artifacts/"+d.doc.ID, http.StatusNoContent, nil)
	if steps, _, err := d.shelf.Steps(revision.KeyOf(d.doc.Path)); err != nil || len(steps) != 0 {
		t.Fatalf("after delete: len=%d err=%v", len(steps), err)
	}
}
