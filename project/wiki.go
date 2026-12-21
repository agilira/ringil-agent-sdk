// wiki.go: a project's wiki and first cards, as files in its folder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package project

import (
	"encoding/json"
	stderrors "errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/agilira/go-errors"
)

// The places of a project's own files in its folder: the wiki and the
// cards, under .ringil, kept in git with the person's files.
const (
	WikiDir  = ".ringil/wiki"
	CardsDir = ".ringil/cards"
	// WikiIndex is the wiki's index, in WikiDir: shown to every session.
	WikiIndex = "index.md"
	// AgentsFile is the project's instructions, at the top of its folder:
	// every agent reads it as a rule.
	AgentsFile = "AGENTS.md"
)

// Bounds of a draft: a small project's wiki, written by a cheap model.
const (
	maxDraftPages = 8
	maxDraftCards = 8
	maxDraftFile  = 32 << 10
)

// validSlug names a page or a card: its file's name without .md.
var validSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,59}$`)

// Draft is a project's first wiki, as a model wrote it: the pages (the
// index and the log among them, else Ringil writes them) and the first
// cards, each a page of Markdown from its # title. Never AGENTS.md: a
// model's held facts (the tone, "tu") that, read as a rule, won over what
// the project knew later (11/12); Ringil writes it, a map of the folder.
type Draft struct {
	Pages []DraftFile
	Cards []DraftFile
}

// DraftFile is a page or a card: its slug, and its Markdown.
type DraftFile struct {
	Name string
	Text string
}

// ParseDraft reads a model's answer, files one after another, each after
// a line "=== <path>": wiki/<slug>.md or cards/<slug>.md. AGENTS.md, a
// path of another kind, a slug not [a-z0-9-], a file named twice, past
// the bounds or empty is left out, as is text before the first; nothing
// left is an error.
func ParseDraft(answer string) (Draft, error) {
	var d Draft
	seen := map[string]bool{}
	for _, f := range splitFiles(answer) {
		dir, slug, ok := draftPath(f.Name)
		key := dir + "/" + slug
		if !ok || dir == "" || seen[key] || strings.TrimSpace(f.Text) == "" || len(f.Text) > maxDraftFile {
			continue
		}
		seen[key] = true
		d.add(dir, slug, f.Text)
	}
	if !d.hasPage() {
		return Draft{}, errors.New(ErrInput, "the answer has no wiki page")
	}
	return d, nil
}

// hasPage: d has a page of its own, besides an index and a log.
func (d *Draft) hasPage() bool {
	for _, p := range d.Pages {
		if p.Name != "index" && p.Name != "log" {
			return true
		}
	}
	return false
}

// add puts text, by its normalized dir and slug, where it goes in d.
func (d *Draft) add(dir, slug, text string) {
	switch {
	case dir == "wiki" && len(d.Pages) < maxDraftPages+2: // the index and the log besides
		d.Pages = append(d.Pages, DraftFile{Name: slug, Text: text})
	case dir == "cards" && len(d.Cards) < maxDraftCards:
		d.Cards = append(d.Cards, DraftFile{Name: slug, Text: text})
	}
}

// draftPath splits a file's path in a draft: "" for AGENTS.md, else wiki
// or cards and the slug. The folder's own spelling (.ringil/wiki/...) is
// taken, and a name in capitals, with _ or spaces, made a slug.
func draftPath(p string) (dir, slug string, ok bool) {
	p = strings.TrimPrefix(strings.TrimPrefix(p, "./"), ".ringil/")
	if strings.EqualFold(p, AgentsFile) {
		return "", "", true
	}
	dir, name, found := strings.Cut(p, "/")
	slug, ok = nameSlug(name)
	if !found || !ok || (dir != "wiki" && dir != "cards") {
		return "", "", false
	}
	return dir, slug, true
}

// nameSlug is a file's name made a slug: in lower case, its _ and spaces
// -, without .md; ok when it is one (a Markdown file, [a-z0-9-], no
// device's name).
func nameSlug(name string) (string, bool) {
	slug, md := strings.CutSuffix(strings.ToLower(name), ".md")
	slug = strings.NewReplacer("_", "-", " ", "-").Replace(slug)
	return slug, md && validSlug.MatchString(slug) && !reservedName(slug)
}

// reservedName: Windows keeps the name for a device (con, aux, nul, prn,
// com1-9, lpt1-9): a file cannot have it there.
func reservedName(slug string) bool {
	switch slug {
	case "con", "aux", "nul", "prn":
		return true
	}
	return len(slug) == 4 && (strings.HasPrefix(slug, "com") || strings.HasPrefix(slug, "lpt")) && slug[3] >= '1' && slug[3] <= '9'
}

// splitFiles cuts answer at its "=== <path>" lines: the path in Name,
// what follows in Text, trimmed.
func splitFiles(answer string) []DraftFile {
	var out []DraftFile
	var cur *DraftFile
	var body []string
	flush := func() {
		if cur != nil {
			cur.Text = strings.TrimSpace(strings.Join(body, "\n")) + "\n"
			out = append(out, *cur)
		}
	}
	for l := range strings.SplitSeq(strings.ReplaceAll(answer, "\r\n", "\n"), "\n") {
		if p, ok := strings.CutPrefix(strings.TrimSpace(l), "=== "); ok {
			flush()
			cur, body = &DraftFile{Name: strings.Trim(strings.TrimSpace(p), "`")}, nil
			continue
		}
		body = append(body, l)
	}
	flush()
	return out
}

// HasWiki says whether folder has a wiki: its index is there.
func HasWiki(folder string) bool {
	info, err := os.Stat(filepath.Join(folder, filepath.FromSlash(WikiDir), WikiIndex))
	return err == nil && info.Mode().IsRegular()
}

// WikiFolder is folder's wiki directory, made when missing: a directory
// of the folder, neither it nor .ringil a link (a repository's .ringil
// leading elsewhere would take the notes written there with it).
func WikiFolder(folder string) (string, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return "", errors.Wrap(err, ErrStore, "cannot open the project's folder")
	}
	defer func() { _ = root.Close() }()
	for _, dir := range []string{path.Dir(WikiDir), WikiDir} { // nothing made through a link
		if err := root.Mkdir(dir, 0o755); err != nil && !stderrors.Is(err, fs.ErrExist) { // #nosec G301 -- a folder of the person's own, made as their file manager makes one
			return "", errors.Wrap(err, ErrStore, "cannot make "+dir)
		}
		if info, err := root.Lstat(dir); err != nil || !info.IsDir() {
			return "", errors.New(ErrStore, dir+" of the project's folder is not a directory")
		}
	}
	return filepath.Join(folder, filepath.FromSlash(WikiDir)), nil
}

// WriteDraft writes d in folder, never over a file there: in a folder
// Ringil made (made), AGENTS.md when it has none (in any case), Ringil's
// map of it with no fact (AgentsMap); the pages, the index and the log
// when d has none (the pages' titles, a line for the day), and the cards,
// each with its title, "todo" and the day in front. It answers the files
// written, by their path in the folder. Everything stays in folder, a
// link that leads out of it included.
func WriteDraft(folder, name string, d Draft, made bool, now time.Time) ([]string, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, errors.Wrap(err, ErrStore, "cannot open the project's folder")
	}
	defer func() { _ = root.Close() }()
	w := &draftWriter{root: root}
	if made && !hasFile(folder, AgentsFile) {
		w.agentsMap(folder, name)
	}
	for _, c := range d.Cards {
		w.put(CardsDir+"/"+c.Name+".md", cardFile(c, now))
	}
	w.pages(name, d.Pages, now) // the index last: with it the wiki is there (HasWiki)
	return w.written, w.err
}

// draftWriter writes a draft's files in a folder, the first error kept.
type draftWriter struct {
	root    *os.Root
	written []string
	err     error
}

// pages writes the wiki's pages, then its log and, last, its index:
// the model's own, else one of the pages' titles.
func (w *draftWriter) pages(name string, pages []DraftFile, now time.Time) {
	var index *DraftFile
	hasLog := false
	var titles []DraftFile
	for i, p := range pages {
		switch p.Name {
		case "index":
			index = &pages[i]
			continue
		case "log":
			hasLog = true
		default:
			titles = append(titles, DraftFile{Name: p.Name, Text: titleOf(p)})
		}
		w.put(WikiDir+"/"+p.Name+".md", p.Text)
	}
	if !hasLog {
		w.put(WikiDir+"/log.md", "# Log\n\n- "+now.Format(time.DateOnly)+": "+flat(name)+"\n")
	}
	if index == nil {
		index = &DraftFile{Name: "index", Text: indexFile(name, titles)}
	}
	w.put(WikiDir+"/"+WikiIndex, index.Text)
}

// put writes text at rel, made new: a file there is left as it is. After
// an error nothing more is written: the index is not, the wiki is not
// there, and it is written again.
func (w *draftWriter) put(rel, text string) {
	if w.err != nil {
		return
	}
	if dir := path.Dir(rel); dir != "." {
		if err := w.root.MkdirAll(dir, 0o755); err != nil { // #nosec G301 -- a folder of the person's own, made as their file manager makes one
			w.err = errors.Wrap(err, ErrStore, "cannot make "+dir)
			return
		}
	}
	f, err := w.root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) // #nosec G302 -- a file of the person's own folder, made as their editor makes one
	if stderrors.Is(err, fs.ErrExist) {
		return
	}
	if err != nil {
		w.err = errors.Wrap(err, ErrStore, "cannot write "+rel)
		return
	}
	_, err = f.WriteString(text)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		w.err = errors.Wrap(err, ErrStore, "cannot write "+rel)
		return
	}
	w.written = append(w.written, rel)
}

// hasFile says whether folder has a file named name, in any case.
func hasFile(folder, name string) bool {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return true // unreadable: nothing is written over what may be there
	}
	for _, e := range entries {
		if strings.EqualFold(e.Name(), name) {
			return true
		}
	}
	return false
}

// titleOf is a page's first # title, else its slug.
func titleOf(f DraftFile) string {
	for l := range strings.SplitSeq(f.Text, "\n") {
		if t, ok := strings.CutPrefix(strings.TrimSpace(l), "# "); ok && strings.TrimSpace(t) != "" {
			return flat(t)
		}
	}
	return f.Name
}

// indexFile is the wiki's index: a line for each page.
func indexFile(name string, pages []DraftFile) string {
	var b strings.Builder
	b.WriteString("# ")
	b.WriteString(flat(name))
	b.WriteString("\n\n")
	for _, p := range pages {
		fmt.Fprintf(&b, "- [%s](%s.md)\n", p.Text, p.Name)
	}
	b.WriteString("- [Log](log.md)\n")
	return b.String()
}

// cardFile is a card's file: its title, status and day in front, then its
// Markdown, a # title first.
func cardFile(c DraftFile, now time.Time) string {
	title := titleOf(c)
	quoted, _ := json.Marshal(title) // a JSON string is a YAML one
	text := cardBody(c.Text)
	if !strings.HasPrefix(strings.TrimSpace(text), "# ") {
		text = "# " + title + "\n\n" + text
	}
	return "---\ntitle: " + string(quoted) + "\nstatus: todo\ncreated: " + now.Format(time.DateOnly) + "\n---\n" + text
}
