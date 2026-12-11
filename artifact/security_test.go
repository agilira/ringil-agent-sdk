// security_test.go: what the index takes, keeps and refuses
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/agilira/go-errors"
)

// An anchor is a clean absolute path, a scope of text and the file's
// digest: anything else is refused before the index is touched.
func TestSecurityRefusedAnchors(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	good := made(t, t.TempDir(), "a.md", "a", "chat")
	for name, a := range map[string]Artifact{
		"relative":   {Path: "a.md", Scope: "chat", SHA256: good.SHA256},
		"unclean":    {Path: good.Path + "/../a.md", Scope: "chat", SHA256: good.SHA256},
		"control":    {Path: good.Path + "\n", Scope: "chat", SHA256: good.SHA256},
		"no scope":   {Path: good.Path, SHA256: good.SHA256},
		"long scope": {Path: good.Path, Scope: strings.Repeat("s", maxScope+1), SHA256: good.SHA256},
		"no digest":  {Path: good.Path, Scope: "chat", SHA256: "x"},
		"negative":   {Path: good.Path, Scope: "chat", SHA256: good.SHA256, Size: -1},
	} {
		if _, err := s.Add(ctx, a); !errors.HasCode(err, ErrInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if all, _ := s.List(ctx, ""); len(all) != 0 {
		t.Fatalf("kept %d", len(all))
	}
}

// A damaged index is refused; an entry under another ID than its own is
// left out, the others kept.
func TestSecurityDamagedIndex(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	a, err := s.Add(ctx, made(t, t.TempDir(), "a.md", "a", "chat"))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(s.dir, indexFile)
	data, _ := os.ReadFile(p)
	for name, bad := range map[string]string{
		"not json": "{",
		"version":  strings.Replace(string(data), `"version":1`, `"version":2`, 1),
	} {
		if err := os.WriteFile(p, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := s.List(ctx, ""); !errors.HasCode(err, ErrDamaged) {
			t.Errorf("%s: %v", name, err)
		}
	}
	checkStolenIDLeftOut(t, s, p, data, a)
}

// checkStolenIDLeftOut: an entry under another ID is left out, the
// others kept.
func checkStolenIDLeftOut(t *testing.T, s *Local, p string, data []byte, a Artifact) {
	t.Helper()
	ctx := context.Background()
	expect(t, os.WriteFile(p, data, 0o600) == nil, "restore")
	b, _ := s.Add(ctx, made(t, t.TempDir(), "b.md", "b", "chat"))
	data, _ = os.ReadFile(p)
	expect(t, os.WriteFile(p, []byte(strings.Replace(string(data), a.ID, strings.Repeat("0", len(a.ID)), 1)), 0o600) == nil, "write")
	all, err := s.List(ctx, "")
	expect(t, err == nil && len(all) == 1 && all[0].ID == b.ID, "a stolen ID: %+v %v", all, err)
}

// The directory is the user's alone.
func TestSecurityPrivateDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permissions are ACLs there")
	}
	dir := filepath.Join(t.TempDir(), "shared")
	if err := os.Mkdir(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if _, err := NewLocal(dir); err == nil {
		t.Fatal("a directory others write accepted")
	}
	s, err := NewLocal(filepath.Join(t.TempDir(), "own"))
	if err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(s.dir); info.Mode().Perm() != 0o700 {
		t.Fatalf("mode %v", info.Mode())
	}
}

// A title is one line of text, bounded, whatever the model wrote.
func FuzzCleanTitle(f *testing.F) {
	for _, s := range []string{"Report", "a\nb\x1b[2J", strings.Repeat("é", 300), "\xff\xfe"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		got := cleanTitle(in)
		if len(got) > maxTitle || !utf8.ValidString(got) || strings.ContainsAny(got, "\n\r\x1b") {
			t.Fatalf("%q -> %q", in, got)
		}
	})
}

// Rename keeps a title one bounded line whatever is sent: control
// characters and a long title never reach the index as they came.
func TestRenameBounded(t *testing.T) {
	s, dir, ctx := newStore(t), t.TempDir(), context.Background()
	a, _ := s.Add(ctx, made(t, dir, "page.html", "<h1>Hi</h1>", "chat1"))
	got, err := s.Rename(ctx, a.ID, "x\x1b[2J\nsecond line"+strings.Repeat("é", 300))
	if err != nil || len(got.Title) > maxTitle || strings.ContainsAny(got.Title, "\n\r\x1b") || !utf8.ValidString(got.Title) {
		t.Fatalf("%q %v", got.Title, err)
	}
	if _, err := s.Rename(ctx, a.ID, "\x1b\n\r"); !errors.HasCode(err, ErrInput) {
		t.Fatalf("only control characters: %v", err)
	}
}

// KindOf answers for any name: a kind, and a language only for code.
func FuzzKindOf(f *testing.F) {
	for _, s := range []string{"a.md", "x.TSX", "", ".", "a.b.c.png"} {
		f.Add(s, "image/png")
	}
	f.Fuzz(func(t *testing.T, name, media string) {
		kind, lang := KindOf(name, media)
		if kind == "" || (lang != "") != (kind == Code) {
			t.Fatalf("%q %q -> %q %q", name, media, kind, lang)
		}
	})
}

// An email's page, whatever the email: valid UTF-8, within its bound
// whatever the input's size, and none of the email's text as markup when
// it has no HTML part; its head, valid UTF-8 on one line.
func FuzzEmailPage(f *testing.F) {
	f.Add(newsletter())
	f.Add([]byte("Subject: =?x-unknown?q?a?=\n\n<script>alert(1)</script>"))
	f.Add([]byte("Content-Type: multipart/related; boundary=b\n\n--b\nContent-Type: text/html\n\n<img src=cid:x>\n--b\nContent-Type: text/html\nContent-ID: <x>\n\n<script>\n--b--"))
	f.Add([]byte("\xff\xfe: \x00\n\n"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		const max = 1 << 16
		got := string(EmailPage(raw, max))
		if !utf8.ValidString(got) {
			t.Fatalf("not UTF-8: %q", got)
		}
		if len(got) > max+4096 {
			t.Fatalf("%d bytes from %d", len(got), len(raw))
		}
		if !strings.Contains(strings.ToLower(string(raw)), "text/html") && strings.Contains(got, "<script") {
			t.Fatalf("markup from a text body: %q", got)
		}
		head := EmailHeaders(raw)
		for _, v := range []string{head.Subject, head.From, head.To, head.Cc, head.Date, head.DateText} {
			if !utf8.ValidString(v) || strings.ContainsAny(v, "\r\n") || len(v) > maxEmailHeader+3 {
				t.Fatalf("head %q", v)
			}
		}
	})
}
