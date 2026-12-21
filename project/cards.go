// cards.go: a project's cards, a Markdown file each in its folder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package project

import (
	"cmp"
	"encoding/json"
	stderrors "errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
	"github.com/agilira/ringil-agent-sdk/internal/lockfile"
)

// Status is where a card is on the board: its kanban.
type Status string

// The statuses, in the board's order (09/12: three, "in review" confuses
// who is not technical).
const (
	Todo  Status = "todo"
	Doing Status = "doing"
	Done  Status = "done"
)

// Statuses are the statuses in the board's order.
var Statuses = []Status{Todo, Doing, Done}

// Bounds of the cards.
const (
	MaxCards     = 500
	maxCardFile  = 256 << 10
	maxCardTitle = 200
)

// Card is a piece of work: a file .ringil/cards/<slug>.md of the project's
// folder, its title, status and day in front, then Markdown that its agents
// and people write in turn, a section a session.
type Card struct {
	Slug   string `json:"slug"`
	Title  string `json:"title"`
	Status Status `json:"status"`
	// Created is the day it was made, as its file says it.
	Created string `json:"created,omitempty"`
	// Changed is when its file was last written.
	Changed time.Time `json:"changed"`
	// Text is the whole file: in a card read alone (ReadCard).
	Text string `json:"text,omitempty"`
	// Big: its file is over 256 KiB; Text is its start, and Ringil does
	// not change it.
	Big bool `json:"big,omitempty"`
}

// Session is what a session did on a card: its section, under a heading of
// its day, its agent and a link to it.
type Session struct {
	// Conversation is the session's: the section's key, its link.
	Conversation string
	// Who worked: the agent, or its model.
	Who string
	// Text is the section's body, written whole each time.
	Text string
	At   time.Time
}

var validConversation = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

// sessionHeading is a session's heading as Ringil writes it: the day, the
// agent, the link to the session (its conversation, submatch 1).
var sessionHeading = regexp.MustCompile(`^### \d{4}-\d{2}-\d{2} \d{2}:\d{2} · \[[^\]]*\]\(ringil://session/([A-Za-z0-9._:-]{1,128})\)$`)

// sessionLink is the link a session's heading ends with.
func sessionLink(conversation string) string {
	return "(ringil://session/" + conversation + ")"
}

// cardLocks: one change at a time to a folder's cards, in this process.
var cardLocks sync.Map // folder → *sync.Mutex

func lockCards(folder string) func() {
	m, _ := cardLocks.LoadOrStore(realFolder(folder), &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// realFolder is folder by its real path, one lock for its spellings.
func realFolder(folder string) string {
	if abs, err := filepath.Abs(folder); err == nil {
		folder = abs
	}
	if real, err := filepath.EvalSymlinks(folder); err == nil {
		return real
	}
	return filepath.Clean(folder)
}

// Cards are the cards in folder, in the board's order (status, then the
// day made, then the name); none when it has no cards. A file whose front
// is broken is still a card: "todo", its title from its heading or name.
func Cards(folder string) ([]Card, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, errors.Wrap(err, ErrStore, "cannot open the project's folder")
	}
	defer func() { _ = root.Close() }()
	entries, err := fs.ReadDir(root.FS(), CardsDir)
	if stderrors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.Wrap(err, ErrStore, "cannot list the cards")
	}
	var out []Card
	for _, e := range entries {
		slug, ok := cardName(e)
		if !ok || len(out) >= MaxCards {
			continue
		}
		if c, err := readCard(root, slug); err == nil {
			c.Text = ""
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return before(out[i], out[j]) })
	return out, nil
}

// cardName is the card's name of a file of the cards' folder: a regular
// file <slug>.md.
func cardName(e fs.DirEntry) (string, bool) {
	slug, ok := strings.CutSuffix(e.Name(), ".md")
	return slug, ok && e.Type().IsRegular() && validSlug.MatchString(slug)
}

// before: a goes before b on the board.
func before(a, b Card) bool {
	if a.Status != b.Status {
		return statusRank(a.Status) < statusRank(b.Status)
	}
	if a.Created != b.Created {
		return a.Created < b.Created
	}
	return a.Slug < b.Slug
}

func statusRank(s Status) int {
	for i, st := range Statuses {
		if st == s {
			return i
		}
	}
	return 0
}

// ReadCard is the card slug of folder, whole.
func ReadCard(folder, slug string) (Card, error) {
	if !validSlug.MatchString(slug) {
		return Card{}, errors.New(ErrNotFound, "no card "+slug)
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return Card{}, errors.Wrap(err, ErrStore, "cannot open the project's folder")
	}
	defer func() { _ = root.Close() }()
	return readCard(root, slug)
}

func readCard(root *os.Root, slug string) (Card, error) {
	f, err := root.OpenFile(cardPath(slug), os.O_RDONLY|lockfile.NoFollow, 0)
	if stderrors.Is(err, fs.ErrNotExist) {
		return Card{}, errors.New(ErrNotFound, "no card "+slug)
	}
	if err != nil {
		return Card{}, errors.Wrap(err, ErrStore, "cannot read card "+slug)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return Card{}, errors.New(ErrStore, "cannot read card "+slug)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxCardFile+1))
	if err != nil {
		return Card{}, errors.Wrap(err, ErrStore, "cannot read card "+slug)
	}
	big := len(data) > maxCardFile
	c := parseCard(slug, cut(string(data), maxCardFile))
	c.Changed, c.Big = info.ModTime().UTC(), big
	return c, nil
}

func cardPath(slug string) string { return path.Join(CardsDir, slug+".md") }

// parseCard reads a card's file, as tolerant as a person's hand needs:
// no front, a broken one, a status not known, are a "todo" card titled
// by its first heading, else its name.
func parseCard(slug, text string) Card {
	c := Card{Slug: slug, Status: Todo, Text: text}
	front, body, ok := splitFront(text)
	if ok {
		for l := range strings.SplitSeq(front, "\n") {
			c.take(l)
		}
	}
	if c.Title == "" {
		c.Title = titleOf(DraftFile{Name: slug, Text: body})
	}
	return c
}

// take reads a line of the front into c.
func (c *Card) take(l string) {
	key, value, ok := strings.Cut(l, ":")
	if !ok {
		return
	}
	value = unquote(strings.TrimSpace(value))
	switch strings.TrimSpace(key) {
	case "title":
		c.Title = cut(flat(value), maxCardTitle)
	case "status":
		if st := Status(strings.ToLower(value)); statusRank(st) > 0 || st == Todo {
			c.Status = st
		}
	case "created":
		c.Created = cut(flat(value), 32)
	}
}

// unquote is a YAML value without its double quotes, when it has them.
func unquote(v string) string {
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		var s string
		if json.Unmarshal([]byte(v), &s) == nil {
			return s
		}
		return v[1 : len(v)-1]
	}
	if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
		return strings.ReplaceAll(v[1:len(v)-1], "''", "'") // YAML: '' is '
	}
	return v
}

// splitFront cuts text's front ("---" lines around it) from its body; a
// byte order mark before it and \r\n endings are read as none.
func splitFront(text string) (front, body string, ok bool) {
	text = strings.ReplaceAll(strings.TrimPrefix(text, bom), "\r\n", "\n")
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return "", text, false
	}
	if rest == "---" || strings.HasPrefix(rest, "---\n") { // an empty front
		b, _ := strings.CutPrefix(rest, "---")
		return "", strings.TrimPrefix(b, "\n"), true
	}
	front, body, ok = strings.Cut(rest, "\n---\n")
	if !ok {
		if f, found := strings.CutSuffix(rest, "\n---"); found {
			return f, "", true
		}
		return "", text, false
	}
	return front, body, true
}

// bom is the byte order mark some editors start a file with.
const bom = "\ufeff"

// cut is s at most n bytes, whole runes.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// AddCard makes a card in folder: a "todo" of title, body under it, made
// today; its name from its title, one there taken making it -2, -3...
// A line of body that would read as a session's heading is kept as text.
func AddCard(folder, title, body string, now time.Time) (Card, error) {
	return addCard(folder, title, body, slugOf(title), MaxCards+1, now)
}

// addCard is AddCard named slug, or with -2, -3... up to tries names.
func addCard(folder, title, body, slug string, tries int, now time.Time) (Card, error) {
	title = flat(title)
	if title == "" || !text(title, maxCardTitle) || !cardText(body) {
		return Card{}, errors.New(ErrInput, "a card has a title of 1-200 bytes and a text of at most 64 KiB")
	}
	unlock := lockCards(folder)
	defer unlock()
	have, err := Cards(folder)
	if err != nil {
		return Card{}, err
	}
	if len(have) >= MaxCards {
		return Card{}, errors.New(ErrInput, "a project holds at most 500 cards")
	}
	c := Card{Title: title, Status: Todo, Created: now.Format(time.DateOnly), Changed: now.UTC()}
	md := "# " + title + "\n"
	if t := strings.TrimSpace(body); t != "" {
		md += "\n" + cardBody(t) + "\n"
	}
	c.Text = frontOf(c) + md
	c.Slug, err = createCard(folder, slug, c.Text, tries)
	return c, err
}

// cardBody is text as a card's: each line that reads as a session's
// heading made plain text, in code too (no text but Ringil's own heads a
// session's section, so none takes another's), and a block of code it
// leaves open closed (the sections after it are not shown as code).
func cardBody(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if sessionHeading.MatchString(strings.TrimRight(l, "\r")) {
			lines[i] = "\\" + l
		}
	}
	return strings.Join(closed(lines), "\n")
}

// outsideCode says of each line whether it is outside a fenced block of
// code (its fences are inside). A fence never closed opens no block: the
// sections after it are not taken for code (Ringil closes its own).
func outsideCode(lines []string) []bool {
	plain := map[int]bool{}
	for {
		out, open := fences(lines, plain)
		if open < 0 {
			return out
		}
		plain[open] = true
	}
}

// fences says of each line whether it is outside code, the lines in plain
// read as text; and the line of a fence left open, -1 if none.
func fences(lines []string, plain map[int]bool) ([]bool, int) {
	out := make([]bool, len(lines))
	fence, at := "", -1
	for i, l := range lines {
		mark, canClose := "", false
		if !plain[i] {
			mark, canClose = fenceOf(l)
		}
		switch {
		case mark != "" && fence == "":
			fence, at = mark, i
		case canClose && closes(mark, fence):
			fence = ""
		case fence == "":
			out[i] = true
		}
	}
	if fence == "" {
		at = -1
	}
	return out, at
}

// closed is lines with the block of code they leave open closed.
func closed(lines []string) []string {
	if _, at := fences(lines, nil); at >= 0 {
		mark, _ := fenceOf(lines[at])
		return append(lines, mark)
	}
	return lines
}

// closes: mark closes a block opened with fence.
func closes(mark, fence string) bool {
	return fence != "" && strings.HasPrefix(mark, fence[:1]) && len(mark) >= len(fence)
}

// fenceOf is the fence ("```", "~~~~"...) a line opens or closes a block
// of code with, "" if none, and whether it may close one (no info string).
func fenceOf(l string) (mark string, canClose bool) {
	t := strings.TrimLeft(l, " ")
	if len(l)-len(t) > 3 || len(t) < 3 || (t[0] != '`' && t[0] != '~') {
		return "", false
	}
	rest := strings.TrimLeft(t, t[:1])
	n := len(t) - len(rest)
	if n < 3 || (t[0] == '`' && strings.ContainsRune(rest, '`')) {
		return "", false
	}
	return t[:n], strings.Trim(rest, " \t\r") == ""
}

// cardText: s is a card's text, within its bound.
func cardText(s string) bool { return text(s, 64<<10) }

// slugOf is a card's name from its title: its letters and digits, a -
// between words.
func slugOf(title string) string {
	slug := strings.Trim(words(foldAccents(title), 50), "-")
	if slug == "" || reservedName(slug) {
		slug = "card-" + slug
	}
	return strings.Trim(slug, "-")
}

// words are s's letters and digits in lower case, a - between words, at
// most max bytes.
func words(s string, max int) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case b.Len() >= max:
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	return b.String()
}

// foldAccents is s with the accented Latin letters plain (città, città).
func foldAccents(s string) string {
	return strings.NewReplacer(
		"à", "a", "á", "a", "â", "a", "ä", "a", "ã", "a", "å", "a",
		"è", "e", "é", "e", "ê", "e", "ë", "e",
		"ì", "i", "í", "i", "î", "i", "ï", "i",
		"ò", "o", "ó", "o", "ô", "o", "ö", "o", "õ", "o",
		"ù", "u", "ú", "u", "û", "u", "ü", "u",
		"ç", "c", "ñ", "n", "ß", "ss",
		"À", "a", "Á", "a", "È", "e", "É", "e", "Ì", "i", "Ò", "o", "Ó", "o", "Ù", "u", "Ç", "c", "Ñ", "n",
	).Replace(s)
}

// createCard writes text as a new card of folder: named slug, or slug-2,
// -3... the first no file has, of tries names, made exclusively so a card
// written at the same time (the wiki's) is never written over. It answers
// the name.
func createCard(folder, slug, text string, tries int) (string, error) {
	root, err := cardsRoot(folder)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	for i := 1; i <= tries; i++ {
		try := slug
		if i > 1 {
			try = slug + "-" + strconv.Itoa(i)
		}
		f, err := root.OpenFile(cardPath(try), os.O_WRONLY|os.O_CREATE|os.O_EXCL|lockfile.NoFollow, 0o644) // #nosec G302 -- a file of the person's own folder, made as their editor makes one
		if stderrors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", errors.Wrap(err, ErrStore, "cannot write card "+try)
		}
		_, err = f.WriteString(text)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return "", errors.Wrap(err, ErrStore, "cannot write card "+try)
		}
		return try, nil
	}
	return "", errors.New(ErrInput, "no free name for card "+slug)
}

// cardsRoot is folder opened, its cards' folder made.
func cardsRoot(folder string) (*os.Root, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, errors.Wrap(err, ErrStore, "cannot open the project's folder")
	}
	if err := root.MkdirAll(CardsDir, 0o755); err != nil { // #nosec G301 -- a folder of the person's own, made as their file manager makes one
		_ = root.Close()
		return nil, errors.Wrap(err, ErrStore, "cannot make "+CardsDir)
	}
	return root, nil
}

// frontOf is a card's front: its title, status and day.
func frontOf(c Card) string {
	quoted, _ := json.Marshal(c.Title) // a JSON string is a YAML one
	front := "---\ntitle: " + string(quoted) + "\nstatus: " + string(c.Status) + "\n"
	if c.Created != "" {
		front += "created: " + c.Created + "\n"
	}
	return front + "---\n"
}

// SetStatus moves the card slug of folder to status: the status line of
// its front changes, the rest of the file as it is (its other keys, its
// line endings); a front missing or broken is made.
func SetStatus(folder, slug string, status Status) (Card, error) {
	if statusRank(status) == 0 && status != Todo {
		return Card{}, errors.New(ErrInput, "a card's status is todo, doing or done")
	}
	return changeCard(folder, slug, func(c Card) string {
		c.Status = status
		return withStatus(c)
	})
}

// withStatus is c's text with c.Status in its front.
func withStatus(c Card) string {
	text := strings.TrimPrefix(c.Text, bom)
	mark := c.Text[:len(c.Text)-len(text)]
	lines := strings.SplitAfter(text, "\n")
	end := frontEnd(lines)
	if end < 0 {
		return mark + frontOf(c) + text
	}
	status, found := "status: "+string(c.Status), false
	for i := 1; i < end; i++ { // each: the last is the one read
		if key, _, ok := strings.Cut(lines[i], ":"); ok && strings.TrimSpace(key) == "status" {
			lines[i], found = status+lineEnd(lines[i]), true
		}
	}
	if !found {
		lines = slices.Insert(lines, end, status+lineEnd(lines[0]))
	}
	return mark + strings.Join(lines, "")
}

// frontEnd is the line that closes the front lines open, -1 if none.
func frontEnd(lines []string) int {
	if len(lines) == 0 || strings.TrimRight(lines[0], "\r\n") != "---" {
		return -1
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], "\r\n") == "---" {
			return i
		}
	}
	return -1
}

// lineEnd is l's line ending, "\n" when it has none.
func lineEnd(l string) string {
	if strings.HasSuffix(l, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

// AppendSession adds what a run of a session did to the card slug of
// folder: an entry under its time at the end of the session's section
// (the one with its link), else a new section at the end, its heading the
// day, the agent and the link. What the section holds stays: each run
// adds, none rewrites (11/12: a chat's second message erased its first's).
func AppendSession(folder, slug string, s Session) (Card, error) {
	if !validConversation.MatchString(s.Conversation) {
		return Card{}, errors.New(ErrInput, "a session is named by its conversation")
	}
	if !cardText(s.Text) || strings.TrimSpace(s.Text) == "" {
		return Card{}, errors.New(ErrInput, "a session's entry is a text of 1 byte to 64 KiB")
	}
	return changeCard(folder, slug, func(c Card) string {
		next := withSession(c.Text, s)
		if strings.Contains(c.Text, "\r\n") { // a card of Windows' lines keeps them
			next = strings.ReplaceAll(next, "\n", "\r\n")
		}
		return next
	})
}

// withSession is text with s's entry in it: at the end of the section
// after the heading Ringil wrote with its link, up to the next heading of
// a section (# to ###) outside code, under a #### of its time; else a new
// section. Its body's own headings are made ####, and a block of code it
// leaves open is closed, so its section ends where it ends.
func withSession(text string, s Session) string {
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")
	body := sessionBody(s.Text)
	out := outsideCode(lines)
	for i, l := range lines {
		if m := sessionHeading.FindStringSubmatch(l); m != nil && out[i] && m[1] == s.Conversation {
			end := sectionEnd(lines, out, i+1)
			kept := strings.TrimRight(strings.Join(lines[:end], "\n"), "\n")
			entry := "\n\n#### " + s.At.Format("2006-01-02 15:04") + "\n" + strings.Join(body, "\n") + "\n"
			rest := strings.Join(lines[end:], "\n")
			if rest != "" {
				rest = "\n" + rest + "\n"
			}
			return kept + entry + rest
		}
	}
	who := strings.NewReplacer("[", "", "]", "", "(", "", ")", "").Replace(flat(s.Who))
	heading := "### " + s.At.Format("2006-01-02 15:04") + " · [" + cmp.Or(who, "session") + "]" + sessionLink(s.Conversation)
	return strings.Join(lines, "\n") + "\n\n" + heading + "\n" + strings.Join(body, "\n") + "\n"
}

// sessionBody is a session's text as its section's lines: its headings
// (outside code) under its own, its block of code closed.
func sessionBody(text string) []string {
	lines := strings.Split(cardBody(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))), "\n")
	for i, out := range outsideCode(lines) {
		if out && sectionHead(lines[i]) {
			lines[i] = "#### " + strings.TrimLeft(lines[i], "# ")
		}
	}
	return lines
}

// sectionHead: l is a heading of a section, # to ###.
func sectionHead(l string) bool {
	return strings.HasPrefix(l, "# ") || strings.HasPrefix(l, "## ") || strings.HasPrefix(l, "### ")
}

// sectionEnd is the line where a section from i ends: the next heading
// of its level or higher outside code, or the end.
func sectionEnd(lines []string, out []bool, i int) int {
	for ; i < len(lines); i++ {
		if out[i] && sectionHead(lines[i]) {
			return i
		}
	}
	return len(lines)
}

// changeCard writes the card slug of folder as change makes it from the
// card read, under the folder's lock.
func changeCard(folder, slug string, change func(Card) string) (Card, error) {
	unlock := lockCards(folder)
	defer unlock()
	c, err := ReadCard(folder, slug)
	if err != nil {
		return Card{}, err
	}
	if c.Big {
		return Card{}, errors.New(ErrInput, "card "+slug+" is over 256 KiB: Ringil does not change it")
	}
	next := change(c)
	if len(next) > maxCardFile {
		return Card{}, errors.New(ErrInput, "a card's file is at most 256 KiB")
	}
	if err := writeCard(folder, slug, next); err != nil {
		return Card{}, err
	}
	return ReadCard(folder, slug)
}

// writeCard writes text whole as the card slug of folder, in its mode.
func writeCard(folder, slug, text string) error {
	root, err := cardsRoot(folder)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	mode := os.FileMode(0o644)
	if info, err := root.Lstat(cardPath(slug)); err == nil {
		mode = info.Mode().Perm()
	}
	if mode&0o200 == 0 { // made read only: as on Windows, where it cannot be replaced
		return errors.New(ErrInput, "card "+slug+" is read only")
	}
	if err := atomicfile.WriteMode(root, cardPath(slug), []byte(text), mode); err != nil {
		return errors.Wrap(err, ErrStore, "cannot write card "+slug)
	}
	return nil
}
