package project

import (
	"cmp"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// The walk of a folder for its files is bounded: so many entries looked
// at, so many folders deep, whatever the folder holds.
const (
	findMaxSeen  = 20000
	findMaxDepth = 12
)

// findSkipped are the folders of tools and builds, never searched.
var findSkipped = map[string]bool{
	"node_modules": true, "dist": true, "vendor": true, "build": true,
	"target": true, "__pycache__": true, "third_party": true,
}

// FindFiles is up to limit files of folder whose path has every word of
// q, case and accents aside, by their slash path there: a name that
// starts with the words first, then one that has them, then one that has
// them only in its folders; a shorter path first among equals. With no
// words, the files nearest the top. Hidden files and folders and those of
// tools and builds are left out; links are never followed, so the walk
// stays in folder.
func FindFiles(folder, q string, limit int) ([]string, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	w := &fileWalk{words: strings.Fields(foldName(q))}
	if err := fs.WalkDir(root.FS(), ".", w.visit); err != nil {
		return nil, err
	}
	slices.SortStableFunc(w.hits, func(a, b fileHit) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(len(a.path), len(b.path)), strings.Compare(a.path, b.path))
	})
	out := make([]string, 0, min(limit, len(w.hits)))
	for _, h := range w.hits[:min(limit, len(w.hits))] {
		out = append(out, h.path)
	}
	return out, nil
}

// fileHit is a file found, with its rank: lower first.
type fileHit struct {
	path string
	rank int
}

// fileWalk gathers the files FindFiles answers.
type fileWalk struct {
	words []string
	seen  int
	hits  []fileHit
}

// visit takes p in, or leaves it (or its folder) out.
func (w *fileWalk) visit(p string, d fs.DirEntry, err error) error {
	w.seen++
	switch {
	case err != nil && p == ".":
		return err
	case err != nil:
		return nil
	case w.seen > findMaxSeen:
		return fs.SkipAll
	case p == ".":
		return nil
	}
	return w.entry(p, d)
}

// entry is visit's for an entry of the folder read well.
func (w *fileWalk) entry(p string, d fs.DirEntry) error {
	switch {
	case strings.HasPrefix(d.Name(), ".") || (d.IsDir() && findSkipped[d.Name()]):
		return skipEntry(d)
	case d.IsDir() && strings.Count(p, "/") >= findMaxDepth-1:
		return fs.SkipDir
	case d.Type().IsRegular():
		if rank, ok := w.match(p); ok {
			w.hits = append(w.hits, fileHit{p, rank})
		}
	}
	return nil
}

// match is whether p has every word, and its rank: 0 its name starts
// with the first word, 1 its name has them all, 2 only its path has them;
// with no words, how deep it is.
func (w *fileWalk) match(p string) (int, bool) {
	if len(w.words) == 0 {
		return strings.Count(p, "/"), true
	}
	name := foldName(path.Base(p))
	switch {
	case !containsAll(foldName(p), w.words):
		return 0, false
	case strings.HasPrefix(name, w.words[0]) && containsAll(name, w.words):
		return 0, true
	case containsAll(name, w.words):
		return 1, true
	}
	return 2, true
}

// containsAll: s has every word.
func containsAll(s string, words []string) bool {
	for _, word := range words {
		if !strings.Contains(s, word) {
			return false
		}
	}
	return true
}

// skipEntry leaves out d: its folder, or itself.
func skipEntry(d fs.DirEntry) error {
	if d.IsDir() {
		return fs.SkipDir
	}
	return nil
}

// foldName is s lower case, its accents off (Caffè, caffe).
func foldName(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s
	}
	return strings.ToLower(out)
}
