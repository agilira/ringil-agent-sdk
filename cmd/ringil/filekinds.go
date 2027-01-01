// filekinds.go: what a file is, told by what it holds
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// fileKind is what a file is, for the terminal (works.go); "" is code, or
// nothing known.
type fileKind string

const (
	kindPDF     fileKind = "PDFs"
	kindBook    fileKind = "workbooks"
	kindWord    fileKind = "Word files"
	kindSlides  fileKind = "presentations"
	kindImage   fileKind = "images"
	kindMedia   fileKind = "audio and video"
	kindArchive fileKind = "archives"
	kindPage    fileKind = "web pages"
	kindData    fileKind = "data files"
	kindText    fileKind = "texts"
)

// kindsByName are the kinds of files that hold no mark of their own, or whose
// mark is one of many files'.
var kindsByName = map[string]fileKind{
	".html": kindPage, ".htm": kindPage, ".xhtml": kindPage,
	".csv": kindData, ".tsv": kindData, ".json": kindData, ".jsonl": kindData, ".ndjson": kindData, ".xml": kindData, ".parquet": kindData,
	".md": kindText, ".txt": kindText, ".rtf": kindText, ".eml": kindText,
	".svg": kindImage, ".heic": kindImage, ".avif": kindImage, ".tif": kindImage, ".tiff": kindImage, ".psd": kindImage,
	".mp3": kindMedia, ".m4a": kindMedia, ".aac": kindMedia, ".flac": kindMedia, ".opus": kindMedia, ".mov": kindMedia, ".mkv": kindMedia, ".avi": kindMedia, ".wmv": kindMedia,
	".tar": kindArchive, ".xz": kindArchive, ".bz2": kindArchive, ".zst": kindArchive,
	".doc": kindWord, ".ppt": kindSlides, ".xls": kindBook,
	".pdf": kindPDF, ".xlsx": kindBook, ".xlsm": kindBook, ".ods": kindBook, ".docx": kindWord, ".odt": kindWord, ".pptx": kindSlides, ".odp": kindSlides,
}

// kindsByMark are those a file's first bytes tell.
var kindsByMark = []struct {
	mark string
	kind fileKind
}{
	{"Rar!\x1a\x07", kindArchive}, {"7z\xbc\xaf\x27\x1c", kindArchive}, {"\x1f\x8b", kindArchive}, {"BZh", kindArchive},
	{"\xfd7zXZ\x00", kindArchive}, {"\x28\xb5\x2f\xfd", kindArchive}, {"fLaC", kindMedia}, {"\x1aE\xdf\xa3", kindMedia},
}

// maxHead is how much of a file is read to know its kind: a PDF's mark may
// come after a kilobyte of something else.
const maxHead = 1024 + 5

// kindOfFile is what the file at path is: by what it holds, a name changed
// changes nothing, else by its name.
func kindOfFile(path string) fileKind {
	byName := kindsByName[strings.ToLower(filepath.Ext(path))]
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() { // a pipe would be waited on for ever
		return byName
	}
	f, err := os.Open(path) // #nosec G304 -- a file of the folders the agent is given, looked at and not shown
	if err != nil {
		return byName
	}
	defer func() { _ = f.Close() }()
	return kindOfOpened(path, f)
}

// kindOfRoot is kindOfFile confined to root, never following links outside it.
func kindOfRoot(root *os.Root, rel string) fileKind {
	byName := kindsByName[strings.ToLower(filepath.Ext(rel))]
	info, err := root.Lstat(rel)
	if err != nil || !info.Mode().IsRegular() {
		return byName
	}
	f, err := root.Open(rel)
	if err != nil {
		return byName
	}
	defer func() { _ = f.Close() }()
	return kindOfOpened(rel, f)
}

func kindOfOpened(name string, f *os.File) fileKind {
	byName := kindsByName[strings.ToLower(filepath.Ext(name))]
	head := make([]byte, maxHead)
	n, _ := io.ReadFull(f, head)
	kind := kindOfHead(head[:n], f)
	if kind == "" || (byName == kindText || byName == kindData) && isWords(kind, head[:n]) {
		return byName
	}
	return kind
}

// isWords: head, taken for a file of that kind, is a text that begins as one
// does: a comment as a page does, BMW as a picture.
func isWords(kind fileKind, head []byte) bool {
	return kind == kindPage || kind == kindImage && bytes.HasPrefix(head, []byte("BM")) && !bytes.ContainsRune(head, 0)
}

// kindOfHead is the kind told by head, the first bytes of f.
func kindOfHead(head []byte, f *os.File) fileKind {
	switch {
	case bytes.HasPrefix(head, []byte("PK\x03\x04")): // archives come first: a PDF may be the first thing in them
		return kindOfZip(f)
	case isTar(head):
		return kindArchive
	case bytes.Contains(head, []byte("%PDF-")):
		return kindPDF
	case isStill(head):
		return kindImage
	}
	for _, m := range kindsByMark {
		if bytes.HasPrefix(head, []byte(m.mark)) {
			return m.kind
		}
	}
	return kindOfMIME(http.DetectContentType(head))
}

// isStill: head is of a picture kept as a film is (HEIC, AVIF).
func isStill(head []byte) bool {
	return len(head) > 12 && string(head[4:8]) == "ftyp" && slices.Contains([]string{"heic", "heix", "mif1", "avif"}, string(head[8:12]))
}

func isTar(head []byte) bool { return len(head) > 262 && string(head[257:262]) == "ustar" }

func kindOfMIME(mime string) fileKind {
	switch group, _, _ := strings.Cut(mime, "/"); {
	case group == "image":
		return kindImage
	case group == "audio" || group == "video" || mime == "application/ogg":
		return kindMedia
	case strings.HasPrefix(mime, "text/html"):
		return kindPage
	}
	return ""
}

// plainTableRoot: the workbook rel of root was first made after since, and has no
// charts nor pictures. One opened and saved again, or copied, keeps the day it
// was made. A link is none.
func plainTableRoot(root *os.Root, rel string, since time.Time) bool {
	info, err := root.Lstat(rel)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := root.Open(rel)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	z, err := zip.NewReader(f, info.Size())
	if err != nil {
		return false
	}
	return plainTableZip(z, since)
}

func plainTableZip(z *zip.Reader, since time.Time) bool {
	if slices.ContainsFunc(z.File, func(f *zip.File) bool {
		return strings.HasPrefix(f.Name, "xl/charts/") || strings.HasPrefix(f.Name, "xl/media/")
	}) {
		return false
	}
	f, err := z.Open("docProps/core.xml")
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	var about struct {
		Created time.Time `xml:"created"`
	}
	err = xml.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&about)
	return err == nil && !about.Created.Before(since.Truncate(time.Second))
}

// kindOfZip tells a workbook, a document and a presentation, which are
// archives, from an archive.
func kindOfZip(f *os.File) fileKind {
	info, err := f.Stat()
	if err != nil {
		return kindArchive
	}
	z, err := zip.NewReader(f, info.Size())
	if err != nil {
		return kindArchive
	}
	for _, e := range z.File {
		switch {
		case strings.HasPrefix(e.Name, "xl/"):
			return kindBook
		case strings.HasPrefix(e.Name, "word/"):
			return kindWord
		case strings.HasPrefix(e.Name, "ppt/"):
			return kindSlides
		case e.Name == "mimetype":
			return kindOfOpenDocument(e)
		}
	}
	return kindArchive
}

func kindOfOpenDocument(e *zip.File) fileKind {
	r, err := e.Open()
	if err != nil {
		return kindArchive
	}
	defer func() { _ = r.Close() }()
	said, _ := io.ReadAll(io.LimitReader(r, 100))
	switch mime := string(said); {
	case strings.Contains(mime, "opendocument.spreadsheet"):
		return kindBook
	case strings.Contains(mime, "opendocument.text"):
		return kindWord
	case strings.Contains(mime, "opendocument.presentation"):
		return kindSlides
	}
	return kindArchive
}

// fileStamp is a file as it was when it was looked at.
type fileStamp struct {
	at   time.Time
	size int64
}

func leftAs(info os.FileInfo) fileStamp { return fileStamp{info.ModTime(), info.Size()} }
