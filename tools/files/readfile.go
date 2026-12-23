// readfile.go: a whole file, for a host's tools
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"context"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
)

// Content is a whole file ReadFile read.
type Content struct {
	Data      []byte
	MediaType string
	// Path is where the file really is: absolute, links resolved.
	Path string
}

// ReadFile implements Workspace.
func (w *workspace) ReadFile(ctx context.Context, p string, max int64) (Content, error) {
	if max <= 0 {
		return Content{}, agent.ToolError(ErrInput, "The size bound must be positive.")
	}
	abs, err := w.resolve(ctx, p)
	if err != nil {
		return Content{}, err
	}
	o, err := w.open(abs)
	if err != nil {
		return Content{}, err
	}
	defer func() { _ = o.close() }()
	switch {
	case o.info.IsDir():
		return Content{}, agent.ToolError(ErrInput, "That is a directory, not a file.")
	case o.info.Size() > max:
		return Content{}, agent.ToolError(ErrInput, "The file is larger than "+formatLimit(max)+".")
	}
	data, err := io.ReadAll(io.LimitReader(o.f, max+1))
	if err != nil {
		return Content{}, statError(err)
	}
	if int64(len(data)) > max {
		return Content{}, agent.ToolError(ErrInput, "The file grew past "+formatLimit(max)+" while it was read.")
	}
	return Content{Data: data, MediaType: mediaTypeFor(o.real, p, data), Path: o.real}, nil
}

// FileInfo is what Stat says of a file.
type FileInfo struct {
	// Path is where the file really is: absolute, links resolved.
	Path string
	Size int64
}

// Stat implements Workspace.
func (w *workspace) Stat(ctx context.Context, p string) (FileInfo, error) {
	abs, err := w.resolve(ctx, p)
	if err != nil {
		return FileInfo{}, err
	}
	o, err := w.open(abs)
	if err != nil {
		return FileInfo{}, err
	}
	size, dir := o.info.Size(), o.info.IsDir()
	if err := o.close(); err != nil {
		return FileInfo{}, err
	}
	if dir {
		return FileInfo{}, agent.ToolError(ErrInput, "That is a directory, not a file.")
	}
	return FileInfo{Path: o.real, Size: size}, nil
}

func formatLimit(n int64) string {
	if n >= 1<<20 && n%(1<<20) == 0 {
		return strconv.FormatInt(n>>20, 10) + " MiB"
	}
	return strconv.FormatInt(n, 10) + " bytes"
}

func mediaTypeFor(real, req string, data []byte) string {
	if filepath.Ext(real) != "" {
		return mediaType(real, data)
	}
	return mediaType(req, data)
}

// ownTypes are what the system's table may not know.
var ownTypes = map[string]string{
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".odt":  "application/vnd.oasis.opendocument.text",
	".ods":  "application/vnd.oasis.opendocument.spreadsheet",
	".odp":  "application/vnd.oasis.opendocument.presentation",
	".csv":  "text/csv",
	".md":   "text/markdown",
	".json": "application/json",
	".zip":  "application/zip",
}

// mediaType is a file's type by its extension, else by its first bytes.
func mediaType(name string, data []byte) string {
	ext := strings.ToLower(filepath.Ext(name))
	if t, ok := ownTypes[ext]; ok {
		return t
	}
	if t := mime.TypeByExtension(ext); t != "" {
		if media, _, err := mime.ParseMediaType(t); err == nil {
			return media
		}
	}
	media, _, _ := mime.ParseMediaType(http.DetectContentType(data))
	return media
}
