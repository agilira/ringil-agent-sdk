// known.go: what a project knows, its wiki's pages, told at every run
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package project

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"

	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
)

// Bounds of the pages read and told.
const (
	// maxKnown bounds the pages told whole at every run; the rest by
	// title, read when a session needs them.
	maxKnown = 32 << 10
	// logLines are the log's latest lines told: its history would grow
	// every run.
	logLines = 20
	maxPages = 200
	maxPage  = 256 << 10
	wikiLog  = "log.md"
)

// Page is a page of a project's wiki: its path in the wiki (with /), its
// title and its text.
type Page struct {
	Name  string
	Title string
	Text  string
	// sum is the hash of the file as read: a page changed since is not
	// written over (WriteUpdate).
	sum string
}

// Pages are the pages of folder's wiki, Markdown files: the index first,
// then the others by name, the log last; none when it has none. Hidden
// files, links and files past their bound are left out.
func Pages(folder string) []Page {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil
	}
	defer func() { _ = root.Close() }()
	var out []Page
	for _, name := range pageNames(root) {
		data, err := atomicfile.Read(root, path.Join(WikiDir, name), maxPage)
		if err != nil {
			continue
		}
		text := strings.ToValidUTF8(string(data), "")
		out = append(out, Page{Name: name, Title: titleOf(DraftFile{Name: strings.TrimSuffix(path.Base(name), ".md"), Text: text}), Text: text, sum: sumOf(data)})
	}
	return out
}

// sumOf is data's hash.
func sumOf(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// pageNames are the wiki's Markdown files in root, by their path in the
// wiki, in the pages' order.
func pageNames(root *os.Root) []string {
	var names []string
	_ = fs.WalkDir(root.FS(), WikiDir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil || len(names) >= maxPages:
			return fs.SkipAll
		case p != WikiDir && strings.HasPrefix(d.Name(), "."):
			return skip(d)
		case d.Type().IsRegular() && strings.HasSuffix(p, ".md"):
			names = append(names, strings.TrimPrefix(p, WikiDir+"/"))
		}
		return nil
	})
	sort.SliceStable(names, func(i, j int) bool {
		return pageRank(names[i]) < pageRank(names[j]) || pageRank(names[i]) == pageRank(names[j]) && names[i] < names[j]
	})
	return names
}

// pageRank orders the pages: the index, the others, the log.
func pageRank(name string) int {
	switch name {
	case WikiIndex:
		return 0
	case wikiLog:
		return 2
	}
	return 1
}

// skip leaves out d: its folder, or itself.
func skip(d fs.DirEntry) error {
	if d.IsDir() {
		return fs.SkipDir
	}
	return nil
}

// knownText writes pages, each by its title: whole while within
// maxKnown, the log by its latest lines; once one does not fit, it and
// the rest by name and title, read with the notes (their scope project
// reads the wiki, which the file tools do not show) when the work needs
// them.
func knownText(b *strings.Builder, pages []Page) {
	if len(pages) == 0 {
		b.WriteString("nothing yet\n")
		return
	}
	used := 0
	var rest []Page
	for _, p := range pages {
		text, name := strings.TrimSpace(p.Text), line(p.Title)
		if p.Name == wikiLog {
			text, name = lastLines(text, logLines), name+" (the latest lines)"
		}
		if len(rest) > 0 || used+len(text) > maxKnown {
			rest = append(rest, p)
			continue
		}
		used += len(text)
		b.WriteString("=== ")
		b.WriteString(name)
		b.WriteByte('\n')
		b.WriteString(indented(text))
		b.WriteByte('\n')
	}
	if len(rest) == 0 {
		return
	}
	b.WriteString("Not shown, too long (read one with the notes tool, /project/<name>, when the work needs it):\n")
	for _, p := range rest {
		b.WriteString("- ")
		b.WriteString(line(p.Name))
		b.WriteByte(' ')
		b.WriteString(quote(p.Title))
		b.WriteByte('\n')
	}
}

// lastLines are text's last n lines.
func lastLines(text string, n int) string {
	lines := strings.Split(text, "\n")
	if len(lines) <= n {
		return text
	}
	return strings.Join(lines[len(lines)-n:], "\n")
}
