// agentsmap.go: AGENTS.md as Ringil writes it, a map of the folder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package project

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

const (
	// maxMap bounds the entries of AGENTS.md's map.
	maxMap = 50
	// mapSum is the sum of the last AGENTS.md Ringil wrote: one whose
	// sum differs is the person's (written, or changed since), never
	// written over.
	mapSum = ".ringil/agents.sha"
)

// unlisted are the names a map never gives: what the file tools hide
// (keys, credentials) and the people's own settings and rules.
var unlisted = append(append([]string{"ringil.yaml"}, files.DefaultExclude...), files.DefaultProtected...)

// AgentsMap is the AGENTS.md Ringil writes in a project's folder: its
// name and a map of what is at its top, the folders with /; no prose, no
// fact, in no language (what the project knows is in its wiki, which an
// AGENTS.md read as a rule would contradict once out of date). Hidden
// names and those the file tools hide are left out.
func AgentsMap(folder, name string) string {
	var b strings.Builder
	b.WriteString("# ")
	b.WriteString(flat(name))
	b.WriteByte('\n')
	entries, _ := os.ReadDir(folder)
	n := 0
	for _, e := range entries {
		if n == maxMap || !listed(folder, e.Name()) {
			continue
		}
		if n == 0 {
			b.WriteString("\n")
		}
		mark := ""
		if e.IsDir() {
			mark = "/"
		}
		b.WriteString("- ")
		b.WriteString(flat(e.Name()))
		b.WriteString(mark)
		b.WriteByte('\n')
		n++
	}
	return b.String()
}

// listed: name, at folder's top, goes in its map.
func listed(folder, name string) bool {
	return !strings.HasPrefix(name, ".") && !strings.EqualFold(name, AgentsFile) && !files.Excluded(filepath.Join(folder, name), unlisted)
}

// agentsMap writes AGENTS.md as folder's map, never over one there, and
// keeps its sum.
func (w *draftWriter) agentsMap(folder, name string) {
	text := AgentsMap(folder, name)
	n := len(w.written)
	w.put(AgentsFile, text)
	if w.err != nil || len(w.written) == n {
		return
	}
	if keepSum(w.root, text) {
		w.written = append(w.written, mapSum)
	}
}

// refreshMap makes AGENTS.md in folder again when it is still the map
// Ringil wrote last (its sum kept), checked again right before writing,
// and the map changed; it answers the files written. Anything else (the
// person's, changed since, unreadable, read only) is left as it is: the
// map is no work of anyone's to fail.
func refreshMap(root *os.Root, folder, name string) []string {
	if !isOurMap(root) {
		return nil
	}
	text := AgentsMap(folder, name)
	if data, err := atomicfile.Read(root, AgentsFile, maxDraftFile); err != nil || string(data) == text || !isOurMap(root) {
		return nil
	}
	if err := atomicfile.WriteMode(root, AgentsFile, []byte(text), 0o644); err != nil {
		return nil
	}
	if !keepSum(root, text) {
		return []string{AgentsFile}
	}
	return []string{AgentsFile, mapSum}
}

// OwnMap: folder's AGENTS.md is the map Ringil wrote, not changed since.
func OwnMap(folder string) bool {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return false
	}
	defer func() { _ = root.Close() }()
	return isOurMap(root)
}

// isOurMap: AGENTS.md is a writable file whose sum is the one kept.
func isOurMap(root *os.Root) bool {
	info, err := root.Lstat(AgentsFile)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o200 == 0 {
		return false
	}
	data, err := atomicfile.Read(root, AgentsFile, maxDraftFile)
	if err != nil {
		return false
	}
	sum, err := atomicfile.Read(root, mapSum, 128)
	return err == nil && strings.TrimSpace(string(sum)) == sumOf(data)
}

// keepSum keeps text's sum as the map's.
func keepSum(root *os.Root, text string) bool {
	if err := root.MkdirAll(filepath.Dir(mapSum), 0o755); err != nil { // #nosec G301 -- a folder of the person's own, made as their file manager makes one
		return false
	}
	return atomicfile.WriteMode(root, mapSum, []byte(sumOf([]byte(text))+"\n"), 0o644) == nil
}
