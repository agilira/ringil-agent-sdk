// system.go: the typefaces installed on this computer
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package fonts

import (
	"cmp"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/agilira/ringil-agent-sdk/docstyle"
	"sync"
	"time"
)

// maxFiles bounds the font files read in one scan: a computer with tens
// of thousands is listed in part, never held up.
const maxFiles = 20000

// fresh is how long a scan is kept: a font installed is listed soon,
// a picker opened again is not a scan again.
const fresh = time.Minute

var (
	systemMu   sync.Mutex
	systemAt   time.Time
	systemList []Family
)

// System is the typefaces installed on this computer, by name, read
// from its fonts' folders (the system's and the person's own): nothing
// run, the same on every system.
func System() []Family {
	systemMu.Lock()
	defer systemMu.Unlock()
	if systemList == nil || time.Since(systemAt) > fresh {
		home, _ := os.UserHomeDir()
		systemList = scan(folders(runtime.GOOS, home, os.Getenv))
		systemAt = time.Now()
	}
	return slices.Clone(systemList)
}

// folders are where goos keeps its fonts, the person's own with them:
// each written in goos's own way, whatever the system that asks (a
// test on Windows of Linux's folders, CI 18/12).
func folders(goos, home string, env func(string) string) []string {
	switch goos {
	case "windows":
		out := []string{cmp.Or(env("WINDIR"), `C:\Windows`) + `\Fonts`}
		if local := env("LOCALAPPDATA"); local != "" {
			out = append(out, local+`\Microsoft\Windows\Fonts`)
		}
		return out
	case "darwin":
		out := []string{"/System/Library/Fonts", "/Library/Fonts"}
		if home != "" {
			out = append(out, path.Join(home, "Library", "Fonts"))
		}
		return out
	}
	out := personalFolders(home, env)
	for _, d := range strings.Split(cmp.Or(env("XDG_DATA_DIRS"), "/usr/local/share:/usr/share"), ":") {
		if d != "" {
			out = append(out, path.Join(d, "fonts"))
		}
	}
	return out
}

// scan is the families of the font files under dirs, sorted by name.
func scan(dirs []string) []Family {
	sc := scanner{found: map[string]Family{}}
	for _, dir := range dirs {
		_ = filepath.WalkDir(dir, sc.visit)
	}
	out := make([]Family, 0, len(sc.found))
	for _, f := range sc.found {
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b Family) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

// scanner is a scan under way: the families found, the files read.
type scanner struct {
	found map[string]Family
	files int
}

// visit reads a font file's families; a folder not read is skipped,
// the rest listed.
func (sc *scanner) visit(path string, d fs.DirEntry, err error) error {
	if err != nil || d.IsDir() || !fontFile(path) {
		return nil //nolint:nilerr // a folder not read is skipped, the rest listed
	}
	if sc.files++; sc.files > maxFiles {
		return filepath.SkipAll
	}
	for _, f := range familiesIn(path) {
		// a family's monospaced face says it, whichever file comes first
		if old, ok := sc.found[f.Name]; !ok || (old.Kind == "" && f.Kind != "") {
			sc.found[f.Name] = f
		}
	}
	return nil
}

func fontFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ttf", ".otf", ".ttc", ".otc":
		return true
	}
	return false
}

// familiesIn is the families of a font file (a collection has several);
// none when it is not one (fontname.go).
func familiesIn(path string) []Family {
	file, err := openFont(path)
	if err != nil {
		return nil
	}
	defer func() { _ = file.Close() }()
	// a file, not a pipe or a device named .ttf (one would hold the scan)
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	var out []Family
	for _, n := range names(file) {
		name := strings.TrimSpace(n.family)
		if !listed(name) {
			continue
		}
		fam := Family{Name: name, Source: SourceSystem}
		if monoName(name, n.mono) {
			fam.Kind = KindMono
		}
		out = append(out, fam)
	}
	return out
}

// monoName: a family is monospaced as its font says (post's
// isFixedPitch), or as its name does when the font forgets to
// (FreeMono); an emoji font's fixed pitch is no code's.
func monoName(name string, fixed bool) bool {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "emoji"):
		return false
	case fixed:
		return true
	}
	for _, w := range []string{"mono", "code", "courier", "console", "terminal"} {
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}

// personalFolders are the person's own fonts' folders on Linux and the
// like; none against the working folder when home or XDG_DATA_HOME are
// not known.
func personalFolders(home string, env func(string) string) []string {
	var out []string
	data := env("XDG_DATA_HOME")
	if data == "" && home != "" {
		data = path.Join(home, ".local", "share")
	}
	if data != "" {
		out = append(out, path.Join(data, "fonts"))
	}
	if home != "" {
		out = append(out, path.Join(home, ".fonts"))
	}
	return out
}

// listed: a family a picker shows (the system's hidden ones start with
// a dot; others not valid for .style.json are skipped too).
func listed(name string) bool {
	return !strings.HasPrefix(name, ".") && docstyle.IsFamily(name)
}
