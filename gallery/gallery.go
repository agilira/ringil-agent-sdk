// gallery.go: a person's media, the made and the sent
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package gallery keeps a person's media (11/12): every image, video and
// sound an agent made (a host keeps each as it is made, 15/12) and those
// the person sent to it, to find and use again; the person saves those
// they choose (Item.Saved), a bookmark that brings them first. An
// artifact is an anchor to a file where the agent wrote it, which goes
// with its chat; an item of the gallery is a copy of its own, in the
// gallery's private directory, so it outlives the chat and the folder it
// was made in. Each has a title, tags and a description to find it by,
// and its shape (width, height, length) read from the file when saved,
// so an app lays the gallery out before the media load.
//
// The same content saved twice is one item: its ID comes from the
// content's SHA-256.
package gallery

import (
	"context"
	"io"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// Error codes.
const (
	ErrInput    errors.ErrorCode = "GALLERY_INPUT"
	ErrNotFound errors.ErrorCode = "GALLERY_NOT_FOUND"
	ErrIO       errors.ErrorCode = "GALLERY_IO"
	ErrDamaged  errors.ErrorCode = "GALLERY_DAMAGED"
)

// Item is a media kept in the gallery.
type Item struct {
	// ID names it: from its content, the same content saved again has
	// the same.
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Tags        []string `json:"tags"`
	Description string   `json:"description,omitzero"`
	// Kind is the artifact's: image, svg, video or audio.
	Kind      string `json:"kind"`
	MediaType string `json:"media_type"`
	// Name is the file's name when it was saved: its download's.
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	artifact.Shape
	// From is the artifact it was saved from, and Scope that artifact's
	// (its conversation): where it was made, while they are there.
	From  string `json:"from,omitzero"`
	Scope string `json:"scope,omitzero"`
	// Poster says a video has its frame kept (SetPoster): the grid
	// shows it as a picture, not as a player.
	Poster bool `json:"poster,omitzero"`
	// Projects are those it is linked to, as many as a person wants: the
	// item stays one, each project's gallery shows it (12/12).
	Projects []string `json:"projects,omitzero"`
	// Color is a person's mark for it, one of Colors (a project's own),
	// to know it at a glance: a sound's cover, a row's icon.
	Color   string    `json:"color,omitzero"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
	// Opened is when a person last looked at it (Store.Opened), zero
	// never (12/12).
	Opened time.Time `json:"opened,omitzero"`
	// Saved is when the person bookmarked it, zero not (15/12, Antonio:
	// every media made is in the gallery; the bookmarked come first).
	Saved time.Time `json:"saved,omitzero"`
}

// Meta is what a person writes of an item; nil keeps what it has.
type Meta struct {
	Title       *string   `json:"title"`
	Tags        *[]string `json:"tags"`
	Description *string   `json:"description"`
	Projects    *[]string `json:"projects"`
	// Color: one of Colors, "" (or "default") none.
	Color *string `json:"color"`
	// Saved bookmarks it (true) or not (false): a choice of the person's,
	// not a change of the item (its Updated stays).
	Saved *bool `json:"saved"`
}

// Colors are those an item can have: a project icon's, by name.
var Colors = []string{"red", "orange", "amber", "green", "teal", "blue", "violet", "pink"}

// InProject says whether it is linked to the project id names.
func InProject(it Item, id string) bool {
	return slices.Contains(it.Projects, id)
}

// Store keeps the gallery.
type Store interface {
	// Save copies a's file into the gallery, with m. The same content
	// saved before is the item it is, unchanged: added says which.
	Save(ctx context.Context, a artifact.Artifact, m Meta) (item Item, added bool, err error)
	// Add keeps a file sent from the computer, of name (its last part
	// kept, its type read from its extension: a media the app shows),
	// its content body, with m; as Save, the same content is the item it
	// is (12/12).
	Add(ctx context.Context, name string, body io.Reader, m Meta) (item Item, added bool, err error)
	// List is every item, the latest saved first.
	List(ctx context.Context) ([]Item, error)
	// Get is the item id names.
	Get(ctx context.Context, id string) (Item, error)
	// Update writes m over the item's, and returns it.
	Update(ctx context.Context, id string, m Meta) (Item, error)
	// RemoveMany deletes those of ids there are, at once, and returns
	// those it deleted (one not there is not); an error stops it, those
	// deleted before it said.
	RemoveMany(ctx context.Context, ids []string) ([]string, error)
	// Unlink takes those of ids there are out of project, at once, and
	// returns those it took out (one not in it is not): they stay in the
	// gallery and their other projects.
	Unlink(ctx context.Context, ids []string, project string) ([]string, error)
	// Repoint takes the items saved from an artifact to its new ID (its
	// work moved: an artifact's ID is its place's), by the old one; the
	// others stay, and none is said changed.
	Repoint(ctx context.Context, ids map[string]string) error
	// Opened says a person looked at the item id names now (shown,
	// played, opened, downloaded), and returns it.
	Opened(ctx context.Context, id string) (Item, error)
	// Remove deletes the item and its copy, for good: the artifact it
	// came from, if still there, stays.
	Remove(ctx context.Context, id string) error
	// Open opens the item's copy to be read; the caller closes it.
	Open(it Item) (*os.File, error)
	// Thumb opens the small copy of the item's picture, for the grid,
	// with its media type; false where it has none (not a picture read
	// here, or one already small): the grid shows the item's own file.
	// The caller closes it. ctx ended, a copy not made yet is waited for
	// no more.
	Thumb(ctx context.Context, it Item) (*os.File, string, bool, error)
	// Sized opens the item's picture at a size (Sizes; sized.go), in its
	// own format or as a WebP, and says its media type; false where the
	// item's own file is the one. The caller closes it.
	Sized(ctx context.Context, it Item, size string, webp bool) (*os.File, string, bool, error)
	// SetPoster keeps a JPEG frame of the video id names as its small
	// copy (its Thumb), and returns the item. One kept stays.
	SetPoster(ctx context.Context, id string, jpeg []byte) (Item, error)
	// Path is the item's copy, absolute: to open it with the computer's
	// program or show its folder.
	Path(it Item) string
}

// Kept says whether an artifact of kind can be kept: a media.
func Kept(kind string) bool {
	switch kind {
	case artifact.Image, artifact.SVG, artifact.Video, artifact.Audio:
		return true
	}
	return false
}

// Bounds of what a person writes.
const (
	maxTitle       = 200
	maxTag         = 50
	maxTags        = 20
	maxDescription = 2000
	maxProjects    = 100
	maxProjectID   = 200
)

// apply writes m over it, cleaned; a title left empty, a colour not one
// of Colors are refused.
func apply(it *Item, m Meta) error {
	if err := applyWords(it, m); err != nil {
		return err
	}
	if m.Projects != nil {
		it.Projects = cleanProjects(*m.Projects)
	}
	if m.Color != nil {
		c := *m.Color
		if c == "default" {
			c = ""
		}
		if c != "" && !slices.Contains(Colors, c) {
			return refuse("color is one of " + strings.Join(Colors, ", "))
		}
		it.Color = c
	}
	return nil
}

// cleanProjects are the project ids given, each once, at most maxProjects;
// none is nil (an item of no project says none).
func cleanProjects(ids []string) []string {
	var out []string
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || len(id) > maxProjectID || len(out) == maxProjects || slices.Contains(out, id) {
			continue
		}
		out = append(out, id)
	}
	return out
}

// applyWords writes m's words over it's.
func applyWords(it *Item, m Meta) error {
	if m.Title != nil {
		t := oneLine(*m.Title, maxTitle)
		if t == "" {
			return refuse("a title is needed")
		}
		it.Title = t
	}
	if m.Tags != nil {
		it.Tags = cleanTags(*m.Tags)
	}
	if m.Description != nil {
		it.Description = cleanText(*m.Description, maxDescription)
	}
	return nil
}

// cleanTags are tags of one line each, the same one once (case aside),
// at most maxTags.
func cleanTags(tags []string) []string {
	out := []string{}
	for _, t := range tags {
		t = oneLine(t, maxTag)
		if t == "" || len(out) == maxTags || hasTag(out, t) {
			continue
		}
		out = append(out, t)
	}
	return out
}

func hasTag(tags []string, t string) bool {
	for _, x := range tags {
		if strings.EqualFold(x, t) {
			return true
		}
	}
	return false
}

// refuse is an ErrInput of why, said to the person as a sentence: the
// app shows it as it is (audit 12/12: "The run failed." said nothing).
func refuse(why string) error {
	r, n := utf8.DecodeRuneInString(why)
	return errors.New(ErrInput, why).WithUserMessage(string(unicode.ToUpper(r)) + why[n:] + ".")
}

// oneLine is s on one line, its spaces one, at most max bytes.
func oneLine(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	return cut(strings.Join(strings.Fields(s), " "), max)
}

// cleanText is s without control characters but its lines, at most max
// bytes.
func cleanText(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || !unicode.IsControl(r) {
			return r
		}
		return -1
	}, strings.ToValidUTF8(strings.ReplaceAll(s, "\r\n", "\n"), ""))
	return cut(strings.TrimSpace(s), max)
}

// cut is s at most max bytes, never in a character.
func cut(s string, max int) string {
	if len(s) <= max {
		return s
	}
	at := max
	for at > 0 && !utf8.RuneStart(s[at]) {
		at--
	}
	return strings.TrimSpace(s[:at])
}

// Matches says whether it holds every word of q in its title, tags,
// description or file's name, case aside.
func Matches(it Item, q string) bool {
	hay := strings.ToLower(strings.Join(append([]string{it.Title, it.Description, it.Name}, it.Tags...), "\n"))
	for w := range strings.FieldsSeq(strings.ToLower(q)) {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}
