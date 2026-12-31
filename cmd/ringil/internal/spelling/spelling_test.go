// spelling_test.go: the spell checker's languages
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package spelling

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSpellLangsAreWhole(t *testing.T) {
	seen := map[string]bool{}
	for _, l := range spellLangs {
		if l.code == "" || l.en == "" || l.it == "" {
			t.Errorf("%+v: a code and both names", l)
		}
		if seen[l.code] {
			t.Errorf("%s twice", l.code)
		}
		seen[l.code] = true
	}
}

func TestSpellLangsPaths(t *testing.T) {
	for _, l := range spellLangs {
		if strings.HasPrefix(l.path, "/") || strings.Contains(l.path, "..") || strings.HasSuffix(l.path, ".dic") {
			t.Errorf("%s: path %q is not a path in the source, without its extension", l.code, l.path)
		}
	}
	for _, code := range []string{"it_IT", "en_US", "en_GB"} { // the app's languages
		if l, ok := spellLangOf(code); !ok || l.path == "" {
			t.Errorf("%s: not fetchable", code)
		}
	}
}

func TestDictSourceIsPinned(t *testing.T) {
	// LibreOffice's repository at a commit (40 hex digits), never a branch
	rest, ok := strings.CutPrefix(dictSource, "https://raw.githubusercontent.com/LibreOffice/dictionaries/")
	commit, slash := strings.CutSuffix(rest, "/")
	if !ok || !slash || len(commit) != 40 || strings.Trim(commit, "0123456789abcdef") != "" {
		t.Errorf("dictSource = %q", dictSource)
	}
}

func TestSpellLangOf(t *testing.T) {
	if l, ok := spellLangOf("fr_FR"); !ok || l.path != "fr_FR/dictionaries/fr" {
		t.Errorf("fr_FR = %+v, %v", l, ok)
	}
	if _, ok := spellLangOf("xx_XX"); ok {
		t.Error("an unknown code is found")
	}
}

func TestSpellDirs(t *testing.T) {
	home := filepath.Join("home", "a", ".config")
	got := spellDirs(home)
	if len(got) != 3 || got[2] != filepath.Join(home, "enchant", "hunspell") {
		t.Errorf("dirs = %v: the user's own last", got)
	}
	if got := spellDirs(""); len(got) != 2 {
		t.Errorf("no user folder: dirs = %v", got)
	}
}

func TestSpellInstalled(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(b, "it_IT.dic"), []byte("1\nciao\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !spellInstalled("it_IT", []string{a, b}) {
		t.Error("it_IT, in the second folder, is not found")
	}
	if spellInstalled("en_US", []string{a, b}) {
		t.Error("en_US is found without its .dic")
	}
	if spellInstalled("it_IT", nil) {
		t.Error("found with no folders")
	}
}

func TestSpellAuto(t *testing.T) {
	has := func(codes ...string) func(string) bool {
		return func(c string) bool {
			for _, x := range codes {
				if x == c {
					return true
				}
			}
			return false
		}
	}
	for _, c := range []struct {
		name, app, written string
		installed          func(string) bool
		first, second      string
	}{
		{"written leads", "en", "it", has("it_IT", "en_US"), "it_IT", "en_US"},
		{"same language once", "it", "it", has("it_IT", "en_US"), "it_IT", ""},
		{"nothing written yet", "en", "", has("it_IT", "en_US"), "en_US", ""},
		{"no dictionary for the written", "it", "en", has("it_IT"), "it_IT", ""},
		{"British when no American", "it", "en", has("it_IT", "en_GB"), "en_GB", "it_IT"},
		{"no dictionary at all", "it", "en", has(), "", ""},
		{"a language the app has not", "de", "", has("de_DE", "it_IT"), "", ""},
	} {
		first, second := spellAuto(c.app, c.written, c.installed)
		if first != c.first || second != c.second {
			t.Errorf("%s: got %q, %q; want %q, %q", c.name, first, second, c.first, c.second)
		}
	}
}

// dictServer serves a language's files as source does, counting requests.
func dictServer(t *testing.T, files map[string]string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		b, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(b))
	}))
	t.Cleanup(s.Close)
	return s, &n
}

func TestFetchDict(t *testing.T) {
	s, _ := dictServer(t, map[string]string{
		"/fr_FR/dictionaries/fr.aff": "SET UTF-8\n",
		"/fr_FR/dictionaries/fr.dic": "1\nbonjour\n",
	})
	dir := filepath.Join(t.TempDir(), "enchant", "hunspell")
	l, _ := spellLangOf("fr_FR")
	if err := fetchDict(context.Background(), s.URL+"/", l, dir); err != nil {
		t.Fatal(err)
	}
	for ext, want := range map[string]string{".aff": "SET UTF-8\n", ".dic": "1\nbonjour\n"} {
		b, err := os.ReadFile(filepath.Join(dir, "fr_FR"+ext))
		if err != nil || string(b) != want {
			t.Errorf("fr_FR%s = %q, %v", ext, b, err)
		}
	}
	if !spellInstalled("fr_FR", []string{dir}) {
		t.Error("fetched, not installed")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".*.part")); len(left) > 0 {
		t.Errorf("left aside: %v", left)
	}
}

func TestFetchDictBothOrNeither(t *testing.T) {
	l, _ := spellLangOf("fr_FR")
	for name, files := range map[string]map[string]string{
		"no .dic":    {"/fr_FR/dictionaries/fr.aff": "SET UTF-8\n"},
		"no .aff":    {"/fr_FR/dictionaries/fr.dic": "1\nbonjour\n"},
		"empty .dic": {"/fr_FR/dictionaries/fr.aff": "SET UTF-8\n", "/fr_FR/dictionaries/fr.dic": " \n"},
	} {
		s, _ := dictServer(t, files)
		dir := t.TempDir()
		if err := fetchDict(context.Background(), s.URL+"/", l, dir); err == nil {
			t.Errorf("%s: no error", name)
		}
		if left, _ := os.ReadDir(dir); len(left) > 0 {
			t.Errorf("%s: files left: %v", name, left)
		}
	}
}

func TestFetchDictOnlyTheSystems(t *testing.T) {
	s, n := dictServer(t, nil)
	l, _ := spellLangOf("it_CH")
	if err := fetchDict(context.Background(), s.URL+"/", l, t.TempDir()); err == nil {
		t.Error("a language only the system has is fetched")
	}
	if n.Load() != 0 {
		t.Errorf("%d requests for it", n.Load())
	}
}

func TestFetchDictCancelled(t *testing.T) {
	s, _ := dictServer(t, map[string]string{ // whole: only the context can stop it
		"/fr_FR/dictionaries/fr.aff": "SET UTF-8\n",
		"/fr_FR/dictionaries/fr.dic": "1\nbonjour\n",
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	l, _ := spellLangOf("fr_FR")
	if err := fetchDict(ctx, s.URL+"/", l, t.TempDir()); err == nil {
		t.Error("fetched with its context ended")
	}
}

func TestFetchDictTooLarge(t *testing.T) {
	was := dictLimit
	dictLimit = 8
	t.Cleanup(func() { dictLimit = was })
	s, _ := dictServer(t, map[string]string{
		"/fr_FR/dictionaries/fr.aff": "SET UTF-8\n", // 10 bytes
		"/fr_FR/dictionaries/fr.dic": "1\nbon\n",
	})
	l, _ := spellLangOf("fr_FR")
	dir := t.TempDir()
	err := fetchDict(context.Background(), s.URL+"/", l, dir)
	if err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("err = %v", err)
	}
	if left, _ := os.ReadDir(dir); len(left) > 0 {
		t.Errorf("files left: %v", left)
	}
}
