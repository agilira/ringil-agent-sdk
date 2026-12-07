// artifact_assets.go: a page's pictures, from its own folder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"encoding/base64"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// Bounds of the files a page takes in: each file, and what they add to the
// page in all (a file named twice counts twice: the page grows each time).
const (
	maxAsset  = 16 << 20
	maxAssets = 48 << 20
)

// mediaTypes are the files a page takes in, by extension: a fixed table,
// the same on every system (the system's own lacks some on Windows).
var mediaTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	".avif": "image/avif", ".svg": "image/svg+xml", ".ico": "image/x-icon", ".bmp": "image/bmp",
	".mp4": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime", ".m4v": "video/mp4",
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".ogg": "audio/ogg", ".m4a": "audio/mp4", ".aac": "audio/aac", ".flac": "audio/flac",
	".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf",
}

// assetRefs are where a page names a file: an element's src or poster, and
// CSS's url(), in quotes or not. Each part keeps its own quote.
var assetRefs = regexp.MustCompile(`(?i)(\b(?:src|poster)\s*=\s*)(?:(")([^"]*)"|(')([^']*)')|(url\(\s*)(?:(")([^"]*)"|(')([^']*)'|()([^)'"\s]+))(\s*\))`)

// withAssets is a page (an HTML artifact's ?view) with the images, videos,
// sounds and fonts it names from its own folder in it, as data: URLs: the
// page loads nothing from anywhere (pageCSP), and a page made with its
// pictures beside it shows them (07/12). Anything else is as it is.
func (s *Server) withAssets(a artifact.Artifact, data []byte, q url.Values) []byte {
	if a.Kind != artifact.HTML || !q.Has("view") || q.Has("download") {
		return data
	}
	return inlineAssets(data, filepath.Dir(a.Path))
}

// inlineAssets puts in page the files it names in dir, through a Root: a
// name that leaves the folder (.., a link) is not read.
func inlineAssets(page []byte, dir string) []byte {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return page
	}
	defer func() { _ = root.Close() }()
	in := inliner{root: root, made: map[string]string{}}
	return assetRefs.ReplaceAllFunc(page, in.replace)
}

// inliner reads a page's files, each once, within maxAssets in all.
type inliner struct {
	root  *os.Root
	made  map[string]string // a name's data: URL, "" for one not taken
	spent int
}

// replace is a reference with its file in it, in the reference's own
// quote (a ' inside an attribute's " stays a ', an unquoted url() stays
// unquoted: a data: URL holds no quote, bracket or space); the reference
// as it was when the file is not taken, or would make the page too big.
func (in *inliner) replace(m []byte) []byte {
	sub := assetRefs.FindSubmatchIndex(m)
	part := func(i int) string {
		if sub[2*i] < 0 {
			return ""
		}
		return string(m[sub[2*i]:sub[2*i+1]])
	}
	before, quote, ref, after := part(1), part(2)+part(4), part(3)+part(5), ""
	if before == "" {
		before, quote, ref, after = part(6), part(7)+part(9)+part(11), part(8)+part(10)+part(12), part(13)
	}
	data := in.dataURL(ref)
	if data == "" || in.spent+len(data) > maxAssets {
		return m
	}
	in.spent += len(data)
	return []byte(before + quote + data + quote + after)
}

// dataURL is ref's file as a data: URL, "" when it is not one of the
// folder's media files.
func (in *inliner) dataURL(ref string) string {
	name, ok := localName(ref)
	if !ok {
		return ""
	}
	if made, seen := in.made[name]; seen {
		return made
	}
	in.made[name] = ""
	kind, ok := mediaTypes[strings.ToLower(path.Ext(name))]
	if !ok {
		return ""
	}
	data, ok := in.read(name)
	if !ok {
		return ""
	}
	in.made[name] = "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data)
	return in.made[name]
}

// read is name's bytes, a regular file within the bound: looked at before
// it is opened (opening a FIFO would wait for a writer forever), and the
// same file once open.
func (in *inliner) read(name string) ([]byte, bool) {
	before, err := in.root.Lstat(name)
	if err != nil || !before.Mode().IsRegular() || before.Size() > maxAsset {
		return nil, false
	}
	f, err := in.root.Open(name)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	if now, err := f.Stat(); err != nil || !os.SameFile(before, now) {
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(f, maxAsset+1))
	if err != nil || len(data) > maxAsset {
		return nil, false
	}
	return data, true
}

// localName is a page's reference to a file of its folder, as a name in
// it: not an address (a scheme, //, /), nor a place in the page (#).
func localName(ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if i := strings.IndexAny(ref, "?#"); i >= 0 {
		ref = ref[:i]
	}
	if ref == "" || strings.HasPrefix(ref, "/") || strings.ContainsAny(ref, `:\`) {
		return "", false
	}
	name, err := url.PathUnescape(ref)
	if err != nil {
		return "", false
	}
	return within(path.Clean(name))
}

// within: a clean name stays in the folder (none above it, none from the
// root, as a %2F decoded would make it).
func within(name string) (string, bool) {
	out := name == "." || name == ".." || strings.HasPrefix(name, "../") || strings.HasPrefix(name, "/")
	return name, !out
}
