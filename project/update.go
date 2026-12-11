// update.go: what a session changed of what a project knows, written by Ringil
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package project

import (
	stderrors "errors"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
	"github.com/agilira/ringil-agent-sdk/internal/lockfile"
)

// Bounds of the log: its tail is read and kept, never the whole history
// (a log too big to read is not reset).
const (
	logKept = 200
	logTail = 64 << 10
)

// Update is what a session changed of what its project knows, as the
// service model wrote it after the session: pages whole, and cards. The
// index and the log are Ringil's (WriteUpdate keeps them).
type Update struct {
	Pages []DraftFile
	Cards []CardUpdate
}

// CardUpdate is a card a session changed: one there by its slug, else a
// new one of Title; its status ("" as it is), and what the session did on
// it (an entry of its section).
type CardUpdate struct {
	Slug   string
	Title  string
	Status Status
	Text   string
}

// Empty: u changes nothing.
func (u Update) Empty() bool { return len(u.Pages) == 0 && len(u.Cards) == 0 }

// ParseUpdate reads a model's answer, files one after another, each after
// a line "=== <path>": a page whole, wiki/<slug>.md; a card, cards/<slug>.md,
// its lines "status: ..." and, for a new card, "title: ..." first, then
// what the session did on it. AGENTS.md, the index and the log are left
// out, as is what ParseDraft leaves out; an answer with nothing is an
// Update with nothing.
func ParseUpdate(answer string) Update {
	var u Update
	seen := map[string]bool{}
	for _, f := range splitFiles(answer) {
		dir, slug, ok := draftPath(f.Name)
		key := dir + "/" + slug
		if !ok || dir == "" || seen[key] || strings.TrimSpace(f.Text) == "" || len(f.Text) > maxDraftFile {
			continue
		}
		seen[key] = true
		u.add(dir, slug, f.Text)
	}
	return u
}

// add puts text, by its dir and slug, where it goes in u, within the
// bounds.
func (u *Update) add(dir, slug, text string) {
	switch {
	case dir == "wiki" && slug != "log" && slug != "index" && len(u.Pages) < maxDraftPages:
		u.Pages = append(u.Pages, DraftFile{Name: slug, Text: text})
	case dir == "cards" && len(u.Cards) < maxDraftCards:
		u.Cards = append(u.Cards, cardUpdate(slug, text))
	}
}

// cardUpdate reads a card's lines in an answer: its status and title
// first, the session's text after.
func cardUpdate(slug, text string) CardUpdate {
	c := CardUpdate{Slug: slug}
	lines := strings.Split(strings.TrimSpace(text), "\n")
	i := 0
	for ; i < len(lines); i++ {
		key, value, ok := strings.Cut(lines[i], ":")
		key = strings.ToLower(strings.TrimSpace(key))
		if !ok || key != "status" && key != "title" {
			break
		}
		if key == "title" {
			c.Title = flat(unquote(strings.TrimSpace(value)))
		} else if st := Status(strings.ToLower(strings.TrimSpace(value))); statusRank(st) > 0 || st == Todo {
			c.Status = st
		}
	}
	c.Text = strings.TrimSpace(strings.Join(lines[i:], "\n"))
	return c
}

// Known is what the model writing an Update is shown of a project, as it
// was read: a page or a card changed since is not written over.
type Known struct {
	// Pages are those shown whole, each it may write again under its
	// slug (Page.Name its file in the wiki).
	Pages []Page
	// Hidden are the pages shown by name only: past the bound, nested, a
	// name that is no slug; never written again.
	Hidden []Page
	// Cards are the cards not done and the latest done, whole; MoreDone
	// the cards done besides.
	Cards    []Card
	MoreDone int
	sums     map[string]string // a file's path in the folder → its hash when read
	slugs    map[string]string // a page's slug → its path; "" not to be written
}

// ReadKnown reads folder's pages and cards for the model: the pages of
// at most page bytes whole (one longer would not fit in its answer
// written again), as far as bound in all; the index and the log left out
// (Ringil's); the cards not done, and the latest done (doneShown).
func ReadKnown(folder string, bound, page int) Known {
	k := Known{sums: map[string]string{}, slugs: map[string]string{}}
	used := 0
	for _, p := range Pages(folder) {
		if p.Name == WikiIndex || p.Name == wikiLog {
			continue
		}
		used += k.addPage(p, min(page, bound-used))
	}
	cards, _ := Cards(folder)
	shown, more := latest(cardsOf(cards, Done), Done, doneShown)
	k.MoreDone = more
	for _, c := range append(notDone(cards), shown...) {
		if whole, err := ReadCard(folder, c.Slug); err == nil {
			k.Cards = append(k.Cards, whole)
			k.sums[cardPath(c.Slug)] = sumOf([]byte(whole.Text))
		}
	}
	return k
}

// notDone are the cards not done.
func notDone(cards []Card) []Card {
	var out []Card
	for _, c := range cards {
		if c.Status != Done {
			out = append(out, c)
		}
	}
	return out
}

// addPage takes p, shown whole when it is written under its slug, within
// room; it answers the room taken. A page whose slug another has too
// (Price_List.md, price-list.md, sub/price-list.md) is written by none.
func (k *Known) addPage(p Page, room int) int {
	slug, ok := nameSlug(path.Base(p.Name))
	_, twice := k.slugs[slug]
	if !ok || twice || strings.Contains(p.Name, "/") || len(p.Text) > room {
		k.Hidden = append(k.Hidden, Page{Name: p.Name, Title: p.Title})
		k.slugs[slug] = ""
		return 0
	}
	rel := WikiDir + "/" + p.Name
	k.Pages = append(k.Pages, p)
	k.slugs[slug] = rel
	k.sums[rel] = p.sum
	return len(p.Text)
}

// Slug is page p's slug: what the model writes it under.
func (p Page) Slug() string {
	slug, _ := nameSlug(path.Base(p.Name))
	return slug
}

// WriteUpdate writes u in folder, by the session by (its conversation,
// who worked, when; its Text is each card's), as k showed the project: a
// page shown whole and unchanged since is written whole, under its own
// file; a new one made (never where a page is, nor near one: the same
// slug) and linked in the index; a card made, moved (when unchanged
// since) and given the run's entry; a dated line in the log naming what
// changed. It answers the files written and those left as they are (a
// change refused), by their path in the folder, those written before an
// error too. In a folder Ringil made (made), AGENTS.md, while it is the
// map Ringil wrote, is made again (an empty u too: the session may have
// made files). Everything stays in folder, through no link.
func WriteUpdate(folder, name string, made bool, u Update, by Session, k Known) (written, kept []string, err error) {
	if _, err := WikiFolder(folder); err != nil {
		return nil, nil, err
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, nil, errors.Wrap(err, ErrStore, "cannot open the project's folder")
	}
	defer func() { _ = root.Close() }()
	w := &updateWriter{root: root, folder: folder, by: by, k: k}
	if !u.Empty() {
		w.update(name, u)
	}
	if made && w.err == nil {
		w.written = append(w.written, refreshMap(root, folder, name)...)
	}
	slices.Sort(w.written)
	return slices.Compact(w.written), w.kept, w.err
}

// update writes u's pages, links the new ones, its cards and the log.
func (w *updateWriter) update(name string, u Update) {
	var fresh []DraftFile
	for _, p := range u.Pages {
		fresh = append(fresh, w.page(p)...)
	}
	w.link(name, fresh)
	for _, c := range u.Cards {
		w.card(c)
	}
	w.log()
}

// updateWriter writes an update's files in a folder, the first error
// kept: after it nothing more is written.
type updateWriter struct {
	root    *os.Root
	folder  string
	by      Session
	k       Known
	written []string
	kept    []string // a change refused: changed since, not shown whole
	titles  []string // what changed, for the log
	err     error
}

// page writes p whole: over the page of its slug when shown whole and
// unchanged since, else as a new page; it answers p when it is new.
func (w *updateWriter) page(p DraftFile) []DraftFile {
	rel, known := w.k.slugs[p.Name]
	if !known {
		rel = WikiDir + "/" + p.Name + ".md"
		if _, err := w.root.Lstat(rel); !stderrors.Is(err, fs.ErrNotExist) {
			w.keep(rel) // made since
			return nil
		}
	} else if rel == "" || !w.same(rel) {
		w.keep(WikiDir + "/" + p.Name + ".md")
		return nil
	}
	w.put(rel, p.Text)
	w.titles = append(w.titles, titleOf(p))
	if known {
		return nil
	}
	return []DraftFile{{Name: p.Name, Text: titleOf(p)}}
}

// same: the file at rel is as it was read.
func (w *updateWriter) same(rel string) bool {
	data, err := atomicfile.Read(w.root, rel, maxPage)
	return err == nil && sumOf(data) == w.k.sums[rel]
}

// refused keeps rel as it is when err says it takes no change (too big,
// read only, too many cards, made since); any other error stops.
func (w *updateWriter) refused(rel string, err error) {
	if errors.HasCode(err, ErrInput) {
		w.keep(rel)
		return
	}
	w.err = err
}

// keep notes rel left as it is.
func (w *updateWriter) keep(rel string) { w.kept = append(w.kept, rel) }

// link adds to the index a line for each page not linked there; the index
// made when there is none. One that cannot be read is left as it is.
func (w *updateWriter) link(name string, pages []DraftFile) {
	if len(pages) == 0 || w.err != nil {
		return
	}
	rel := WikiDir + "/" + WikiIndex
	data, err := atomicfile.Read(w.root, rel, maxPage)
	switch {
	case stderrors.Is(err, fs.ErrNotExist):
		w.put(rel, indexFile(name, pages))
		return
	case err != nil:
		w.keep(rel)
		return
	}
	index := strings.TrimRight(string(data), "\n") + "\n"
	for _, p := range pages {
		if !strings.Contains(index, "("+p.Name+".md)") {
			index += "- [" + p.Text + "](" + p.Name + ".md)\n"
		}
	}
	w.put(rel, index)
}

// card makes the card c names when it is not there, moves it, and adds the
// run's entry to it.
func (w *updateWriter) card(c CardUpdate) {
	if w.err != nil {
		return
	}
	card, made, ok := w.cardFor(c)
	if !ok {
		return
	}
	moved := w.moves(card, c, made)
	if !made && !moved && c.Text == "" {
		return // nothing of it changes
	}
	card, err := w.change(card, c, moved)
	if err != nil {
		w.refused(cardPath(c.Slug), err)
		return
	}
	w.written = append(w.written, cardPath(card.Slug))
	w.titles = append(w.titles, card.Title)
}

// moves: c moves card, as read when it was shown (one made now, as it
// is); a card changed since keeps its status as it is now.
func (w *updateWriter) moves(card Card, c CardUpdate, made bool) bool {
	if c.Status == "" || c.Status == card.Status {
		return false
	}
	if !made && sumOf([]byte(card.Text)) != w.k.sums[cardPath(card.Slug)] {
		w.keep(cardPath(card.Slug))
		return false
	}
	return true
}

// cardFor is the card c names, made (made true) when it is not there and
// was not when read: of its title, else its slug's words, under its slug
// alone (never a near twice). ok false: none to change.
func (w *updateWriter) cardFor(c CardUpdate) (card Card, made, ok bool) {
	card, err := ReadCard(w.folder, c.Slug)
	if err == nil {
		return card, false, true
	}
	_, was := w.k.sums[cardPath(c.Slug)]
	if !errors.HasCode(err, ErrNotFound) || was {
		w.keep(cardPath(c.Slug)) // unreadable, or taken off since
		return Card{}, false, false
	}
	title := c.Title
	if title == "" {
		title = strings.ReplaceAll(c.Slug, "-", " ")
	}
	if card, err = addCard(w.folder, title, "", c.Slug, 1, w.by.At); err != nil {
		w.refused(cardPath(c.Slug), err)
		return Card{}, false, false
	}
	return card, true, true
}

// change moves card to c's status, and adds c's text as the run's entry
// on it.
func (w *updateWriter) change(card Card, c CardUpdate, moved bool) (Card, error) {
	var err error
	if moved {
		if card, err = SetStatus(w.folder, card.Slug, c.Status); err != nil {
			return card, err
		}
	}
	if c.Text == "" {
		return card, nil
	}
	s := w.by
	s.Text = c.Text
	return AppendSession(w.folder, card.Slug, s)
}

// log writes, when something changed, a line of the day naming it, the
// log kept to its latest logKept lines; one that cannot be read is left
// as it is.
func (w *updateWriter) log() {
	if w.err != nil || len(w.titles) == 0 {
		return
	}
	rel := WikiDir + "/" + wikiLog
	text, err := readTail(w.root, rel, logTail)
	switch {
	case stderrors.Is(err, fs.ErrNotExist):
		text = "# Log\n"
	case err != nil:
		w.keep(rel)
		return
	}
	line := "- " + w.by.At.Format(time.DateOnly) + ": " + strings.Join(w.titles, ", ")
	w.put(rel, rotated(text, line))
}

// rotated is the log text with line added: its heading, then its latest
// logKept lines.
func rotated(text, line string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	head := "# Log"
	if len(lines) > 0 && strings.HasPrefix(lines[0], "# ") {
		head, lines = lines[0], lines[1:]
	}
	lines = append(lines, line)
	if len(lines) > logKept {
		lines = lines[len(lines)-logKept:]
	}
	return head + "\n" + strings.Join(lines, "\n") + "\n"
}

// readTail is the end of the file at rel, at most n bytes, from a line's
// start: a file of any size, never a link nor anything but a file.
func readTail(root *os.Root, rel string, n int64) (string, error) {
	if info, err := root.Lstat(rel); err != nil || !info.Mode().IsRegular() {
		return "", cmpErr(err, errors.New(ErrStore, rel+" is not a file"))
	}
	f, err := root.OpenFile(rel, os.O_RDONLY|lockfile.NoFollow, 0)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", cmpErr(err, errors.New(ErrStore, rel+" is not a file"))
	}
	from := max(0, info.Size()-n)
	data, err := io.ReadAll(io.NewSectionReader(f, from, n))
	text := string(data)
	if from > 0 {
		_, text, _ = strings.Cut(text, "\n") // a line cut in two
		text = headOf(f) + text
	}
	return text, err
}

// headOf is the file's heading line, # first, "" when it has none.
func headOf(f *os.File) string {
	buf := make([]byte, 512)
	n, _ := f.ReadAt(buf, 0)
	head, _, _ := strings.Cut(string(buf[:n]), "\n")
	if !strings.HasPrefix(head, "# ") {
		return ""
	}
	return head + "\n"
}

// cmpErr is err, else other.
func cmpErr(err, other error) error {
	if err != nil {
		return err
	}
	return other
}

// put writes text whole at rel, in the mode of the file there (0644 for
// a new one, readable as the person's files); one made read only is
// left as it is, an error.
func (w *updateWriter) put(rel, text string) {
	if w.err != nil {
		return
	}
	mode := os.FileMode(0o644)
	if info, err := w.root.Lstat(rel); err == nil {
		if !info.Mode().IsRegular() {
			w.err = errors.New(ErrStore, rel+" is not a file")
			return
		}
		mode = info.Mode().Perm()
	}
	if mode&0o200 == 0 {
		w.err = errors.New(ErrInput, rel+" is read only")
		return
	}
	if err := atomicfile.WriteMode(w.root, rel, []byte(text), mode); err != nil {
		w.err = errors.Wrap(err, ErrStore, "cannot write "+rel)
		return
	}
	w.written = append(w.written, rel)
}
