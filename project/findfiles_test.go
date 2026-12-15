package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// folderWith makes a folder with the files given, by slash path.
func folderWith(t *testing.T, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range files {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func found(t *testing.T, dir, q string, limit int) string {
	t.Helper()
	got, err := FindFiles(dir, q, limit)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(got, ",")
}

// The files are found by their name, case and accents aside, as slash
// paths relative to the folder; folders themselves are not files.
func TestFindFilesByName(t *testing.T) {
	dir := folderWith(t, "README.md", "docs/Ricetta Caffè.md", "src/main.go", "src/caffe/notes.txt")
	if got := found(t, dir, "caffe", 10); got != "docs/Ricetta Caffè.md,src/caffe/notes.txt" {
		t.Fatalf("got %q", got)
	}
	if got := found(t, dir, "MAIN", 10); got != "src/main.go" {
		t.Fatalf("got %q", got)
	}
}

// A name that starts with the words comes first, then one that has them
// in its name, then one that has them only in its folders; a shorter
// path first among equals.
func TestFindFilesOrder(t *testing.T) {
	dir := folderWith(t, "logo/z.svg", "a/b/old-logo.png", "logo.png", "x/logo-dark.png")
	got := found(t, dir, "logo", 10)
	want := "logo.png,x/logo-dark.png,a/b/old-logo.png,logo/z.svg"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// Every word of the query is in the path; none given, the files nearest
// the top first.
func TestFindFilesWordsAndEmpty(t *testing.T) {
	dir := folderWith(t, "docs/menu natale.pdf", "docs/menu.pdf", "natale.txt", "a/b/c.txt")
	if got := found(t, dir, "menu natale", 10); got != "docs/menu natale.pdf" {
		t.Fatalf("got %q", got)
	}
	if got := found(t, dir, "", 2); got != "natale.txt,docs/menu.pdf" {
		t.Fatalf("got %q", got)
	}
}

// Hidden files and the folders of tools and builds are left out.
func TestFindFilesSkips(t *testing.T) {
	dir := folderWith(t, ".env", ".git/config", "node_modules/x/logo.js", "dist/logo.js",
		"vendor/logo.go", ".cache/logo.png", "src/logo.ts")
	if got := found(t, dir, "", 10); got != "src/logo.ts" {
		t.Fatalf("got %q", got)
	}
}

// At most limit are given.
func TestFindFilesLimit(t *testing.T) {
	dir := folderWith(t, "a1.txt", "a2.txt", "a3.txt")
	if got, _ := FindFiles(dir, "a", 2); len(got) != 2 {
		t.Fatalf("got %v", got)
	}
}

// A link out of the folder is never followed.
func TestFindFilesStaysInFolder(t *testing.T) {
	outside := folderWith(t, "secret/logo.png")
	dir := folderWith(t, "src/a.txt")
	if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(dir, "out")); err != nil {
		t.Skip("no symlinks here")
	}
	if got := found(t, dir, "logo", 10); got != "" {
		t.Fatalf("got %q", got)
	}
}

// A folder that is not there is an error.
func TestFindFilesNoFolder(t *testing.T) {
	if _, err := FindFiles(filepath.Join(t.TempDir(), "none"), "", 10); err == nil {
		t.Fatal("no error")
	}
}
