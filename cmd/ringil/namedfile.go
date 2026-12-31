// namedfile.go: a file of the user's that they named, with where it is
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/pathsec"
)

const (
	// maxPlacesSaid and maxInPlace bound the words of a message looked at as
	// places, and the files of each.
	maxPlacesSaid = 200
	maxInPlace    = 2000
)

// namesTheirs: message names a file of the user's and the folder it is in, and
// it is there, out of where the chats work. Nothing is left to guess then: a
// judge took "volantino.pdf in Documents/prova-leggeri" for another chat's
// leaflet, and the user was asked which they meant (31/12). sure is so when the
// folder is written as a path; maybe, when a word is also a folder's name.
func (c *cli) namesTheirs(message string) (sure, maybe bool) {
	if c.home == nil {
		return false, false
	}
	home, err := c.home()
	if err != nil || home == "" {
		return false, false
	}
	shared := pathsec.Real(c.sharedFolder())
	words := strings.Fields(message)
	for _, w := range words[:min(len(words), maxPlacesSaid)] {
		word := strings.TrimRight(strings.Trim(w, "\"'`«»“”‘’()[]<>,;:!?"), ".")
		path := strings.ContainsAny(word, `/\`)
		for _, p := range placesOf(word, home) {
			if !namedAt(message, p, shared, path) {
				continue
			}
			if path {
				return true, true
			}
			maybe = true
		}
	}
	return false, maybe
}

// namedAt: at p, out of shared, is a folder with a file that message names, or,
// when it is written as a path, that file.
func namedAt(message, p, shared string, path bool) bool {
	if path && !there(p) {
		p = spacedName(message, p)
	}
	if p == "" {
		return false
	}
	real := pathsec.Real(p)
	st, err := os.Stat(real)
	if err != nil || dirs.Within(real, shared) {
		return false
	}
	return path && st.Mode().IsRegular() || st.IsDir() && namesOneIn(message, real)
}

// spacedName is what is there of a name with spaces, of which path has the first
// word; "" for none.
func spacedName(message, path string) string {
	message, first := strings.ToLower(message), strings.ToLower(filepath.Base(path))+" "
	for _, e := range inPlace(filepath.Dir(path)) {
		if name := strings.ToLower(e.Name()); strings.HasPrefix(name, first) && hasWhole(message, name) {
			return filepath.Join(filepath.Dir(path), e.Name())
		}
	}
	return ""
}

// placesOf are where a word may say: whole, from the home, or from one of the
// home's folders.
func placesOf(word, home string) []string {
	if word == "" || strings.Trim(word, "./\\~") == "" {
		return nil
	}
	if rest, ok := strings.CutPrefix(filepath.ToSlash(word), "~/"); ok {
		return []string{filepath.Join(home, rest)}
	}
	if filepath.IsAbs(word) {
		return []string{word}
	}
	if !filepath.IsLocal(word) {
		return nil
	}
	out := []string{filepath.Join(home, word)}
	for _, e := range inPlace(home) {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, filepath.Join(home, e.Name(), word))
		}
	}
	return out
}

// namesOneIn: message has the whole name of a file in dir.
func namesOneIn(message, dir string) bool {
	message = strings.ToLower(message)
	for _, e := range inPlace(dir) {
		if name := strings.ToLower(e.Name()); e.Type().IsRegular() && filepath.Ext(name) != "" && hasWhole(message, name) {
			return true
		}
	}
	return false
}

// hasWhole: name is in message as it is, not the end of a longer one.
func hasWhole(message, name string) bool {
	for from := 0; ; {
		i := strings.Index(message[from:], name)
		if i < 0 {
			return false
		}
		at := from + i
		if (at == 0 || strings.ContainsRune(" \t\n\"'`«“‘(/\\", lastRune(message[:at]))) && !wordGoesOn(message[at+len(name):]) {
			return true
		}
		from = at + len(name)
	}
}

func lastRune(s string) rune {
	r, _ := utf8.DecodeLastRuneInString(s)
	return r
}

func wordGoesOn(rest string) bool {
	r, _ := utf8.DecodeRuneInString(rest)
	return rest != "" && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

func inPlace(dir string) []os.DirEntry {
	f, err := os.Open(dir) // #nosec G304 -- names alone are looked at, of a folder the user said
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	list, _ := f.ReadDir(maxInPlace)
	return list
}
