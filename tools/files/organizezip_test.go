// organizezip_test.go: archives made and opened by organize_files
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOrganizeZip(t *testing.T) {
	dir, _, r := organizer(t, Config{}, map[string]string{"a.txt": "A", "b.txt": "B", "d/e/f.txt": "F", "d/.env": "K=1"})
	out := mustCall(t, r, "organize_files", do("zip", "a.txt", "out/tutto.zip", "zip", "d", "out/tutto.zip", "zip", "b.txt", "b.zip", "unzip", "out/tutto.zip", "aperto", "unzip", "b.zip", "d"))
	holds(t, dir, "a.txt", "b.txt", "b.zip", "d/", "d/.env", "d/e/", "d/e/f.txt", "d/b/", "d/b/b.txt", "out/", "out/tutto.zip", "aperto/", "aperto/a.txt", "aperto/d/", "aperto/d/e/", "aperto/d/e/f.txt")
	if text, _ := os.ReadFile(filepath.Join(dir, "aperto", "d", "e", "f.txt")); string(text) != "F" || !strings.Contains(out, "1 of the files are not in it") || !strings.Contains(out, "Opened out/tutto.zip in the folder aperto") {
		t.Errorf("%q, said %q", text, out)
	}
}

// What cannot be made or opened leaves the folder as it was.
func TestOrganizeZipRefused(t *testing.T) {
	dir, _, r := organizer(t, Config{}, map[string]string{"a.txt": "A", "d/a.txt": "A", "finto.zip": "no"})
	badZip(t, filepath.Join(dir, "chiuso.zip"), zip.FileHeader{Name: "x", Flags: 1})
	badZip(t, filepath.Join(dir, "enorme.zip"), zip.FileHeader{Name: "x", UncompressedSize64: maxUnzipped + 1})
	before := []string{"a.txt", "d/", "d/a.txt", "finto.zip", "chiuso.zip", "enorme.zip"}
	for _, bad := range []map[string]any{
		do("zip", "a.txt", "a.rar"), do("zip", "a.txt", "finto.zip"), do("zip", "a.txt", "n/x.zip", "zip", "d/a.txt", "n/x.zip"), do("zip", "a.txt", ""),
		do("unzip", "finto.zip", "x"), do("unzip", "enorme.zip", "n/x"), do("zip", "a.txt", "n/x.zip", "move", "a.txt", "d/a.txt"),
	} {
		failCall(t, r, "organize_files", bad, ErrInput)
	}
	if said := failCall(t, r, "organize_files", do("unzip", "chiuso.zip", "x"), ErrCannot); !strings.Contains(said, "chiuso.zip is closed with a password") {
		t.Errorf("said %q", said)
	}
	holds(t, dir, before...)
}

// An archive writes nothing outside its folder, nor links or rules.
func TestUnzipKeepsInside(t *testing.T) {
	dir, _, r := organizer(t, Config{}, nil)
	f, err := os.Create(filepath.Join(dir, "a.zip"))
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	link := zip.FileHeader{Name: "link"}
	link.SetMode(os.ModeSymlink | 0o777)
	for _, h := range []zip.FileHeader{{Name: "../fuori.txt"}, {Name: "/assoluto.txt"}, {Name: `..\w.txt`}, link, {Name: ".env"}, {Name: "__MACOSX/._a"}, {Name: "ok/a.txt"}} {
		w, err := z.CreateHeader(&h)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte("/etc/passwd"))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	out := mustCall(t, r, "organize_files", do("unzip", "a.zip", "x"))
	holds(t, dir, "a.zip", "x/", "x/ok/", "x/ok/a.txt")
	if !strings.Contains(out, "5 of the files are not in it") {
		t.Errorf("said %q", out)
	}
}

func badZip(t *testing.T, at string, all ...zip.FileHeader) {
	t.Helper()
	f, err := os.Create(at)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for _, h := range all {
		if _, err := z.CreateRaw(&h); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
}

// Old names keep their accents, two of the same name are told, an empty
// folder is kept (audit 31/12).
func TestZipNames(t *testing.T) {
	dir, _, r := organizer(t, Config{}, map[string]string{"d/a.txt": "A"})
	if err := os.Mkdir(filepath.Join(dir, "d", "vuota"), 0o750); err != nil {
		t.Fatal(err)
	}
	mustCall(t, r, "organize_files", do("zip", "d", "d.zip", "unzip", "d.zip", "x"))
	badZip(t, filepath.Join(dir, "vecchio.zip"), zip.FileHeader{Name: "Citt\x85.txt", NonUTF8: true}, zip.FileHeader{Name: "caff\x8a", NonUTF8: true}, zip.FileHeader{Name: "caff\x82", NonUTF8: true})
	badZip(t, filepath.Join(dir, "doppio.zip"), zip.FileHeader{Name: "a"}, zip.FileHeader{Name: "a"})
	mustCall(t, r, "organize_files", do("unzip", "vecchio.zip", "v"))
	if said := failCall(t, r, "organize_files", do("unzip", "doppio.zip", "y"), ErrInput); !strings.Contains(said, "two files named") {
		t.Errorf("said %q", said)
	}
	holds(t, dir, "d/", "d/a.txt", "d/vuota/", "d.zip", "x/", "x/d/", "x/d/a.txt", "x/d/vuota/", "vecchio.zip", "doppio.zip", "v/", "v/Città.txt", "v/caffè", "v/caffé")
}

// spoofed writes at path a zip whose entry says to hold one byte of many.
func spoofed(t *testing.T, path string) {
	t.Helper()
	payload := bytes.Repeat([]byte("A"), 20)
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	var compressed, whole bytes.Buffer
	fw, err := flate.NewWriter(&compressed, flate.DefaultCompression)
	must(err)
	_, err = fw.Write(payload)
	must(err)
	must(fw.Close())
	z := zip.NewWriter(&whole)
	w, err := z.CreateRaw(&zip.FileHeader{Name: "small.txt", Method: zip.Deflate, CRC32: crc32.ChecksumIEEE(payload), CompressedSize64: uint64(compressed.Len()), UncompressedSize64: 1})
	must(err)
	_, err = w.Write(compressed.Bytes())
	must(err)
	must(z.Close())
	must(os.WriteFile(path, whole.Bytes(), 0o600))
}

// A zip entry whose stream holds more than its header claims fails instead of
// writing a silently truncated file; "." is skipped.
func TestUnzipSpoofedSizeAndDot(t *testing.T) {
	dir, _, r := organizer(t, Config{}, nil)
	spoofed(t, filepath.Join(dir, "spoof.zip"))
	if said := failCall(t, r, "organize_files", do("unzip", "spoof.zip", "out"), ErrInput); !strings.Contains(said, "holds more than it says") && !strings.Contains(said, "is damaged") {
		t.Errorf("said %q", said)
	}
	holds(t, dir, "spoof.zip")

	badZip(t, filepath.Join(dir, "dot.zip"), zip.FileHeader{Name: "./"}, zip.FileHeader{Name: "ok.txt"})
	out := mustCall(t, r, "organize_files", do("unzip", "dot.zip", "dotout"))
	holds(t, dir, "spoof.zip", "dot.zip", "dotout/", "dotout/ok.txt")
	if !strings.Contains(out, "1 of the files are not in it") {
		t.Errorf("said %q", out)
	}
}
