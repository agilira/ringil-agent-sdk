package revision

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestTheStyleIsBesideItsDocument(t *testing.T) {
	if got := StyleOf("/w/Preventivo.md"); got != "/w/Preventivo.style.json" {
		t.Fatalf("style of a document: %q", got)
	}
}

func TestTheFilesOfADocument(t *testing.T) {
	for path, want := range map[string]string{
		"/w/Preventivo.md":         "/w/Preventivo.md",
		"/w/Note.markdown":         "/w/Note.markdown",
		"/w/Preventivo.style.json": "/w/Preventivo.md",
		"/w/page.html":             "",
		"/w/data.json":             "",
	} {
		if got := DocumentOf(path); got != want {
			t.Errorf("DocumentOf(%q) = %q, want %q", path, got, want)
		}
	}
	if KeyOf("/w/a.md") == KeyOf("/w/b.md") || KeyOf("/w/a.md") != KeyOf("/w/./a.md") || !validID(KeyOf("/w/a.md")) {
		t.Fatal("keys")
	}
}

func TestReadTakesTheTextAndItsStyle(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "Preventivo.md")
	write(t, md, "# Preventivo")
	got, err := Read(md)
	if err != nil || len(got) != 1 || got["Preventivo.md"] != "# Preventivo" {
		t.Fatalf("without a style: %v, %v", got, err)
	}
	write(t, StyleOf(md), `{"page":{"size":"A4"}}`)
	got, err = Read(md)
	if err != nil || got["Preventivo.style.json"] != `{"page":{"size":"A4"}}` {
		t.Fatalf("with a style: %v, %v", got, err)
	}
}

func TestApplyWritesAStepBackStyleIncluded(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "Preventivo.md")
	write(t, md, "new text")
	write(t, StyleOf(md), "{}")
	// the step had no style: going back to it takes the style away
	if err := Apply(md, Files{"Preventivo.md": "old text"}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(md); string(data) != "old text" {
		t.Fatalf("text %q", data)
	}
	if _, err := os.Lstat(StyleOf(md)); !os.IsNotExist(err) {
		t.Fatalf("the style stays: %v", err)
	}
	// and forward again brings it back
	if err := Apply(md, Files{"Preventivo.md": "new text", "Preventivo.style.json": "{}"}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(StyleOf(md)); string(data) != "{}" {
		t.Fatalf("style %q", data)
	}
}

func TestApplyWritesOnlyTheDocumentsFiles(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "Preventivo.md")
	write(t, md, "x")
	for _, name := range []string{"../evil.md", "other.md", "sub/Preventivo.md"} {
		if err := Apply(md, Files{"Preventivo.md": "x", name: "y"}); err == nil {
			t.Fatalf("%q written", name)
		}
	}
}

func TestApplyNeverTakesTheTextAway(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "Preventivo.md")
	write(t, md, "x")
	if err := Apply(md, Files{"Preventivo.style.json": "{}"}); err == nil {
		t.Fatal("a step without the text applied")
	}
	if _, err := os.Lstat(md); err != nil {
		t.Fatalf("the text is gone: %v", err)
	}
}

func TestApplyKeepsTheFilesMode(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "Preventivo.md")
	write(t, md, "x")
	if err := os.Chmod(md, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Apply(md, Files{"Preventivo.md": "y"}); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(md); runtime.GOOS != "windows" && info.Mode().Perm() != 0o644 { // Windows keeps no such mode
		t.Fatalf("mode %v", info.Mode().Perm())
	}
}

func TestHoldLetsOneWriterAtATime(t *testing.T) {
	s := shelf(t)
	release := s.Hold("doc")
	got := make(chan bool)
	go func() {
		r := s.Hold("doc")
		got <- true
		r()
	}()
	select {
	case <-got:
		t.Fatal("a second writer got in")
	case <-time.After(50 * time.Millisecond):
	}
	other := s.Hold("other") // another document is not held
	other()
	release()
	<-got
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheStepsFollowAFolderMoved(t *testing.T) {
	s := shelf(t)
	from, to := t.TempDir(), filepath.Join(t.TempDir(), "moved")
	if err := os.MkdirAll(filepath.Join(from, "parte"), 0o700); err != nil {
		t.Fatal(err)
	}
	a, b := filepath.Join(from, "Preventivo.md"), filepath.Join(from, "parte", "Note.md")
	for _, p := range []string{a, b} {
		write(t, p, "x")
		if err := s.Record(KeyOf(p), Author{By: Person}, nil, Files{filepath.Base(p): "x"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	if err := s.MoveFolder(from, to); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"Preventivo.md", filepath.Join("parte", "Note.md")} {
		if steps, _, _ := s.Steps(KeyOf(filepath.Join(to, rel))); len(steps) != 1 {
			t.Errorf("%s: %d steps after the move", rel, len(steps))
		}
		if steps, _, _ := s.Steps(KeyOf(filepath.Join(from, rel))); len(steps) != 0 {
			t.Errorf("%s: steps left at the old place", rel)
		}
	}
}

// One document whose steps cannot follow does not stop the others.
func TestAMoveThatFailsLeavesTheOthersGoing(t *testing.T) {
	s := shelf(t)
	from, to := t.TempDir(), filepath.Join(t.TempDir(), "moved")
	a, b := filepath.Join(from, "a.md"), filepath.Join(from, "b.md")
	for _, p := range []string{a, b} {
		write(t, p, "x")
		if err := s.Record(KeyOf(p), Author{By: Person}, nil, Files{filepath.Base(p): "x"}); err != nil {
			t.Fatal(err)
		}
	}
	// a stale book where a's steps go
	if err := s.Record(KeyOf(filepath.Join(to, "a.md")), Author{By: Person}, nil, Files{"a.md": "old"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	if err := s.MoveFolder(from, to); err != nil {
		t.Fatal(err)
	}
	if steps, _, _ := s.Steps(KeyOf(filepath.Join(to, "b.md"))); len(steps) != 1 {
		t.Fatalf("b's steps did not follow: %d", len(steps))
	}
}

func TestDocumentOfMarkdownAndUppercaseExtensions(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "notes.markdown")
	upper := filepath.Join(dir, "NOTES.MD")
	write(t, md, "x")
	write(t, upper, "y")
	if got := DocumentOf(StyleOf(md)); got != md {
		t.Fatalf("markdown sibling: got %q, want %q", got, md)
	}
	if got := DocumentOf(StyleOf(upper)); got != upper {
		t.Fatalf("uppercase sibling: got %q, want %q", got, upper)
	}
	missing := filepath.Join(dir, "fresh.style.json")
	if got := DocumentOf(missing); got != filepath.Join(dir, "fresh.md") {
		t.Fatalf("fallback: got %q", got)
	}
}

// T2 #22: a document's style is told by its name, StyleOf's: never a
// tab of its own, counted, nor a file of the work alone.
func TestIsStyle(t *testing.T) {
	for _, md := range []string{"/w/doc.md", "/w/Senza titolo.md", "/w/NOTES.MD", "/w/a.markdown"} {
		if !IsStyle(StyleOf(md)) {
			t.Errorf("%s's style not one", md)
		}
	}
	for _, p := range []string{"/w/doc.md", "/w/style.json", "/w/doc.json", "/w/.style.json", "/w/style.css", "/w/doc.style.json/x.md"} {
		if IsStyle(p) {
			t.Errorf("%s a style", p)
		}
	}
}
