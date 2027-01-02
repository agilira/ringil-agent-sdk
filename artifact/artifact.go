// artifact.go: the files an agent made for the user, and where they are
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package artifact keeps track of what agents make for the user — a
// document, a page, an image, a spreadsheet, an app — so that the user
// finds it in an app and an agent finds it again in another
// conversation. What the user asked for is a real file, written where
// they want it (the working folder, or the folder they named) by the
// agent's file tools under their rules; an artifact is an anchor to that
// file: its path, its title, the conversation it was made in (the scope,
// chosen by the host), its size and SHA-256 when it was added. Nothing is
// copied: the file is the user's and stays where it is; one moved or
// deleted is reported as missing, one changed since as changed.
//
// Its kind, from the file's name and media type, says how an app shows
// it: markdown, html (a page, in a sandboxed frame), svg, mermaid, image,
// pdf, code (with its language), text, email (an .eml, shown as the
// email it is: EmailPage), or file (anything else: opened with the
// computer's own program).
//
// The model works through Tools: add_artifact adds a file it made,
// list_artifacts finds the ones made before. The host gives the scope of
// a run with WithScope and learns of each one added with WithPublished:
// a server streams it to the app as it happens.
package artifact

import (
	"context"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agilira/go-errors"
)

// Error codes.
const (
	ErrInput    errors.ErrorCode = "ARTIFACT_INPUT"
	ErrNotFound errors.ErrorCode = "ARTIFACT_NOT_FOUND"
	ErrMissing  errors.ErrorCode = "ARTIFACT_MISSING"
	ErrIO       errors.ErrorCode = "ARTIFACT_IO"
	ErrDamaged  errors.ErrorCode = "ARTIFACT_DAMAGED"
)

// Kinds of artifact: how an app shows one.
const (
	Markdown = "markdown"
	HTML     = "html"
	SVG      = "svg"
	Mermaid  = "mermaid"
	Image    = "image"
	Video    = "video"
	Audio    = "audio"
	PDF      = "pdf"
	Code     = "code"
	Text     = "text"
	Email    = "email"
	// Office is a Word, Excel or PowerPoint file.
	Office = "office"
	File   = "file"
)

// Artifact is a file an agent made for the user.
type Artifact struct {
	// ID names it in the store: the same file added again in the same
	// scope keeps it.
	ID string `json:"id"`
	// Path is the file's real path, absolute.
	Path  string `json:"path"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
	// Language is a code file's, from its extension: go, python...
	Language  string `json:"language,omitempty"`
	MediaType string `json:"media_type"`
	// Scope is where it was made: a conversation, a project.
	Scope string `json:"scope"`
	// Size and SHA256 are the file's when it was last added.
	Size    int64     `json:"size"`
	SHA256  string    `json:"sha256"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
	// Opened is when a person last looked at it (Store.Opened): shown,
	// played, opened, downloaded; zero never (12/12).
	Opened time.Time `json:"opened,omitzero"`
	// By names who added it: the agent, a worker.
	By string `json:"by,omitempty"`
	// Call is the tool call that last added it (agent.ToolCallID), in its
	// chat: the chat shows it under that call, by this and not by what
	// the agent was told of it (14/12: a file named alone to the agent).
	Call string `json:"call,omitempty"`
	// Before are the paths it had before its work was moved (MoveWork),
	// the latest last: its chat's history names it by them (13/12).
	Before []string `json:"before,omitempty"`
	// Sent: a file the person sent with a message, opened beside the chat
	// as one made is (30/12). Got by its ID alone: List never has it, so it
	// is in no library (Antonio: only a copy the agent changes is).
	Sent bool `json:"sent,omitempty"`
	// CopyOf is the file sent it is the copy of, "" for none: the one the
	// agent changes, that takes its place beside the chat (30/12).
	CopyOf string `json:"copy_of,omitempty"`
	// PrintedFrom is the page a PDF was printed from, "" for none: corrected,
	// it is printed again in its place. Kept here and never in the PDF, which
	// goes to others. Reworked: the PDF was changed itself since, what a new
	// print would lose (1/1/2027).
	PrintedFrom string `json:"printed_from,omitempty"`
	Reworked    bool   `json:"reworked,omitempty"`
}

// Store keeps the artifacts.
type Store interface {
	// Add keeps a, by its scope and path: added again, it replaces the
	// one before (its ID and Created stay). It returns what it kept.
	Add(ctx context.Context, a Artifact) (Artifact, error)
	// List returns the artifacts of scope, every scope's for "", the
	// latest updated first; never one Sent.
	List(ctx context.Context, scope string) ([]Artifact, error)
	// Get returns the artifact id names.
	Get(ctx context.Context, id string) (Artifact, error)
	// Remove forgets one artifact; its file stays.
	Remove(ctx context.Context, id string) error
	// Rename gives one artifact a new title (its file keeps its name),
	// and returns it renamed.
	Rename(ctx context.Context, id, title string) (Artifact, error)
	// Edited says the file of the artifact id names was edited: now of
	// size bytes, sha256 its digest; the rest of it stays.
	Edited(ctx context.Context, id string, size int64, sha256 string) (Artifact, error)
	// Printed says that the PDF at path, in every scope, was printed from the
	// page at from ("" for none), and whether it was changed itself since.
	Printed(ctx context.Context, path, from string, reworked bool) error
	// Opened says a person looked at the artifact id names now, and
	// returns it: its Opened, nothing else changed.
	Opened(ctx context.Context, id string) (Artifact, error)
	// RemoveScope forgets every artifact of scope (a conversation gone);
	// their files stay.
	RemoveScope(ctx context.Context, scope string) error
	// Works are the works: the folders an agent started one in
	// (StartWork) and writes its files in, one artifact of them (13/12),
	// any other folder none (14/12, Antonio: a project's folder of
	// reports is not one work); and the sets of files kept together
	// (Gather).
	Works(ctx context.Context) (Works, error)
	// StartWork says dir, an absolute folder, is a new work's, of title.
	StartWork(ctx context.Context, dir, title string) error
	// Gather keeps the files at paths, artifacts of no folder's work, as
	// one work (18/12, Antonio: a workspace's CV and its letter): the set
	// one of them is in, they added to it; else a new set of title.
	// Files of two sets, or of a folder's work, are refused.
	Gather(ctx context.Context, title string, paths ...string) (Work, error)
	// RenameWork gives the work id (Work.ID) a title.
	RenameWork(ctx context.Context, id, title string) error
	// ForgetWork says the work id is no more, its files deleted (audit
	// 18/12: a folder's title kept while the folder stayed, a file
	// written there later was the deleted work's again).
	ForgetWork(ctx context.Context, id string) error
	// AddBeside adds a, a written file, to the work of the artifact
	// anchor, at once (T2: the «+» of a tab): in its folder's, a in that
	// folder; in its set, a last; of none, the two a new set of anchor's
	// title. Refused whole, nothing added, when it cannot join.
	AddBeside(ctx context.Context, a Artifact, anchor string) (Artifact, error)
	// MoveFile says the file at from is now at to (renamed: Antonio
	// 18/12, a title changed renames the file): every chat's artifact of
	// it, each its new ID, titled title ("" keeps theirs); its set's path
	// follows. It returns each new ID by its old one; to listed already
	// is refused.
	MoveFile(ctx context.Context, from, to, title string) (map[string]string, error)
	// MoveFiles says files, and the folders of works, went from each path
	// to another (moved), at once, by other hands than the app's: every
	// chat's artifact follows, its title kept; one written over by another
	// its chat shows is that one's. It returns each new ID by its old one.
	MoveFiles(ctx context.Context, moved map[string]string) (map[string]string, error)
	// OrderWork orders the work id's files (T3: tabs dragged): paths,
	// files of it the index has, each once, first in that order (Works'
	// Order says it); ErrInput for any other.
	OrderWork(ctx context.Context, id string, paths []string) error
	// MoveWork says the work in folder from is now in folder to (its
	// files moved there): every artifact in from, or under it, is at its
	// place under to (its ID, its place's, a new one); the work's title
	// goes with it. It returns each moved artifact's new ID by its old
	// one (a gallery's item saved from it follows it).
	MoveWork(ctx context.Context, from, to string) (map[string]string, error)
	// DetailsOf returns what a person said of the work of the artifact
	// id (T3b: its description, its context's files).
	DetailsOf(ctx context.Context, id string) (Details, error)
	// SetDetails gives the work of the artifact id its details, whole:
	// description, the context's files kept (by ID, in that order), then
	// add; all or nothing.
	SetDetails(ctx context.Context, id, description string, keep []string, add []NewContext) (Details, error)
	// ContextText returns the text kept of the context's file id.
	ContextText(id string) (string, error)
	// ContextPath is where the text of the context's file id is kept, for
	// an agent to read it (20/12: the context never in its prompt).
	ContextPath(id string) (string, error)
	// ContextCopy is where the copy of the context's file id is kept: a
	// picture's, for an agent to look at it.
	ContextCopy(id string) (string, error)
}

// kinds are the kinds known by extension.
var kinds = map[string]string{
	".md": Markdown, ".markdown": Markdown,
	".html": HTML, ".htm": HTML,
	".svg": SVG,
	".mmd": Mermaid, ".mermaid": Mermaid,
	".pdf": PDF,
	".txt": Text, ".log": Text, ".csv": Text, ".tsv": Text,
	".eml":  Email,
	".docx": Office, ".docm": Office, ".xlsx": Office, ".xlsm": Office, ".pptx": Office, ".pptm": Office,
}

// languages are the code files known by extension, with their language.
var languages = map[string]string{
	".go": "go", ".py": "python", ".js": "javascript", ".mjs": "javascript",
	".ts": "typescript", ".tsx": "tsx", ".jsx": "jsx", ".java": "java",
	".c": "c", ".h": "c", ".cpp": "cpp", ".cc": "cpp", ".hpp": "cpp",
	".cs": "csharp", ".rs": "rust", ".rb": "ruby", ".php": "php",
	".swift": "swift", ".kt": "kotlin", ".sh": "bash", ".bash": "bash",
	".sql": "sql", ".json": "json", ".yaml": "yaml", ".yml": "yaml",
	".toml": "toml", ".xml": "xml", ".css": "css", ".lua": "lua",
	".r": "r", ".dart": "dart", ".scala": "scala", ".ps1": "powershell",
}

// inline are the media types a browser shows as themselves: the images
// it draws, the video and audio it plays, and PDF.
var inline = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true,
	"image/avif": true, "image/bmp": true, "image/x-icon": true, "image/vnd.microsoft.icon": true,
	"video/mp4": true, "video/webm": true, "video/ogg": true,
	"audio/mpeg": true, "audio/wav": true, "audio/wave": true, "audio/x-wav": true, "audio/ogg": true,
	"audio/mp4": true, "audio/aac": true, "audio/flac": true, "audio/x-flac": true, "audio/webm": true,
	// Windows' registry names some its own way
	"audio/x-m4a": true, "audio/mp3": true, "audio/x-aac": true,
	"application/pdf": true,
}

// Inline says whether a browser shows a file of this media type as
// itself: an image it draws, a video or a sound it plays, or a PDF.
func Inline(mediaType string) bool { return inline[mediaType] }

// KindOf is how an app shows a file of this name and media type, and its
// language when it is code.
func KindOf(name, mediaType string) (kind, language string) {
	ext := strings.ToLower(filepath.Ext(name))
	if k, ok := kinds[ext]; ok {
		return k, ""
	}
	if l, ok := languages[ext]; ok {
		return Code, l
	}
	if mediaType == "message/rfc822" {
		return Email, ""
	}
	family, _, _ := strings.Cut(mediaType, "/")
	if k, ok := byFamily[family]; ok && inline[mediaType] {
		return k, ""
	}
	if family == "text" {
		return Text, ""
	}
	return File, ""
}

// byFamily are the kinds of the media types a browser shows, by family.
var byFamily = map[string]string{"image": Image, "video": Video, "audio": Audio}

// Played says whether kind is a video or a sound: an app plays it, and
// asks it in ranges to seek.
func Played(kind string) bool { return kind == Video || kind == Audio }

// Textual says whether kind is read as text (an app shows its content;
// an email's is its source, its page is EmailPage's).
func Textual(kind string) bool {
	switch kind {
	case Markdown, HTML, SVG, Mermaid, Code, Text, Email:
		return true
	}
	return false
}

// maxTitle bounds a title, in bytes.
const maxTitle = 200

// cleanTitle is one line of at most maxTitle bytes, without control
// characters.
func cleanTitle(t string) string {
	t = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(t, ""))
	t = strings.TrimSpace(t)
	if len(t) <= maxTitle {
		return t
	}
	cut := maxTitle
	for cut > 0 && !utf8.RuneStart(t[cut]) {
		cut--
	}
	return strings.TrimSpace(t[:cut])
}

type (
	scopeKey     struct{}
	publishedKey struct{}
)

// WithScope makes scope the scope of the artifacts the tools add under
// ctx, over Access.Scope: a server gives each run its conversation's,
// workers included. "" means none: a run without a conversation adds no
// artifacts.
func WithScope(ctx context.Context, scope string) context.Context {
	return context.WithValue(ctx, scopeKey{}, scope)
}

// ScopeOf is the scope WithScope gave ctx, and whether it gave one.
func ScopeOf(ctx context.Context) (string, bool) {
	s, ok := ctx.Value(scopeKey{}).(string)
	return s, ok
}

// WithPublished has fn called with each artifact the tools under ctx add:
// a server streams it to the app. fn must not block.
func WithPublished(ctx context.Context, fn func(Artifact)) context.Context {
	return context.WithValue(ctx, publishedKey{}, fn)
}

func published(ctx context.Context, a Artifact) {
	if fn, ok := ctx.Value(publishedKey{}).(func(Artifact)); ok && fn != nil {
		fn(a)
	}
}
