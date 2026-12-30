// previews.go: a card's picture of each page, made once for each version
//
// The Artifacts page opened every page whole to draw its card, scripts
// off: 11 MB and 3 seconds for twenty cards, and a page made by its
// script showed empty (28/12). The host's browser draws each once
// (Config.Draw), its first window is kept as a small WebP, and drawn
// again only when the page, or a file it takes in, changed: in the
// background, one at a time, while no agent works. Until then its card
// keeps the picture before.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/draw"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agilira/go-errors"
	"github.com/gen2brain/webp"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
	"github.com/agilira/ringil-agent-sdk/internal/picture"
	"github.com/agilira/ringil-agent-sdk/revision"
)

const (
	// previewWidth is a card's picture's width: twice a card's, for sharp
	// screens; previewHeight its height at most.
	previewWidth   = 640
	previewHeight  = 480
	previewQuality = 82
	// previewWay names the way they are made: changed with it, all are
	// made again.
	previewWay = "2" // 2: a form with what is written in it (30/12)
	// previewsAfter is how long after the start the first are made: the
	// app opens first.
	previewsAfter = 10 * time.Second
	// previewTries bounds how many times a file that is not drawn is
	// tried: it may be the page, or the browser that did not open.
	previewTries = 3
)

// previews are the cards' pictures kept in dir, each named by its file's
// path and what the file was: <key>.<stamp>.webp.
type previews struct {
	dir    string
	wake   chan struct{}
	making chan struct{} // one at a time
	once   sync.Once
	mu     sync.Mutex
	kept   map[string]string // by key, the stamp of the one kept
	failed map[string]int    // by file name, how many times it was not drawn
}

// startPreviews has the cards' pictures made, with a Config.Draw.
func (s *Server) startPreviews() {
	if s.cfg.Draw == nil || s.cfg.Previews == "" || s.cfg.Artifacts == nil {
		return
	}
	s.previews = newPreviews(s.cfg.Previews)
	s.wg.Add(1)
	go s.runPreviews(s.ctx, previewsAfter)
}

func newPreviews(dir string) *previews {
	return &previews{dir: dir, wake: make(chan struct{}, 1), making: make(chan struct{}, 1), kept: map[string]string{}, failed: map[string]int{}}
}

var previewName = regexp.MustCompile(`^([0-9a-f]{24})\.([0-9a-f]{24})\.webp$`)

func shortHash(of string) string {
	sum := sha256.Sum256([]byte(of))
	return hex.EncodeToString(sum[:12])
}

func previewKey(a artifact.Artifact) string { return shortHash(a.Path) }

func previewFile(key, stamp string) string { return key + "." + stamp + ".webp" }

// load reads, once, which are kept.
func (p *previews) load() {
	p.once.Do(func() {
		entries, err := os.ReadDir(p.dir)
		if err != nil {
			return // none yet
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		for _, e := range entries {
			if m := previewName.FindStringSubmatch(e.Name()); m != nil && e.Type().IsRegular() {
				p.found(m[1], m[2])
			}
		}
	})
}

// found is a picture there at the start: of two of one file (the app ended
// before the older was removed) the latest is kept.
func (p *previews) found(key, stamp string) {
	if was, ok := p.kept[key]; ok {
		if p.made(key, was).After(p.made(key, stamp)) {
			was, stamp = stamp, was
		}
		_ = os.Remove(filepath.Join(p.dir, previewFile(key, was)))
	}
	p.kept[key] = stamp
}

// made is when the picture was made, zero when it is not there.
func (p *previews) made(key, stamp string) time.Time {
	info, err := os.Stat(filepath.Join(p.dir, previewFile(key, stamp))) // #nosec G703 -- two digests, in hexadecimal
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// of is the stamp of the picture kept for key, "" none, and whether
// another is to be made for the file at stamp.
func (p *previews) of(key, stamp string) (kept string, due bool) {
	p.load()
	p.mu.Lock()
	defer p.mu.Unlock()
	if kept = p.kept[key]; kept != "" && p.made(key, kept).IsZero() { // the folder was emptied
		delete(p.kept, key)
		kept = ""
	}
	return kept, stamp != "" && kept != stamp && p.failed[previewFile(key, stamp)] < previewTries
}

// keep writes the picture of key at stamp, and removes the one before.
func (p *previews) keep(key, stamp string, data []byte) error {
	if err := os.MkdirAll(p.dir, 0o700); err != nil {
		return errors.Wrap(err, ErrConfig, "cannot keep the preview")
	}
	root, err := os.OpenRoot(p.dir)
	if err != nil {
		return errors.Wrap(err, ErrConfig, "cannot keep the preview")
	}
	defer func() { _ = root.Close() }()
	if err := atomicfile.Write(root, previewFile(key, stamp), data); err != nil {
		return errors.Wrap(err, ErrConfig, "cannot keep the preview")
	}
	p.mu.Lock()
	before := p.kept[key]
	p.kept[key] = stamp
	delete(p.failed, previewFile(key, stamp))
	p.mu.Unlock()
	if before != "" && before != stamp {
		_ = root.Remove(previewFile(key, before))
	}
	return nil
}

func (p *previews) fail(key, stamp string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failed[previewFile(key, stamp)]++
}

// all are the pictures kept now.
func (p *previews) all() map[string]string {
	p.load()
	p.mu.Lock()
	defer p.mu.Unlock()
	return maps.Clone(p.kept)
}

// sweep removes those of before, kept when the list was read, of files not
// listed: one made since is of a file made since.
func (p *previews) sweep(before map[string]string, listed map[string]bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for key, stamp := range before {
		if !listed[key] && p.kept[key] == stamp && os.Remove(filepath.Join(p.dir, previewFile(key, stamp))) == nil {
			delete(p.kept, key)
		}
	}
	p.pruneFailed(listed)
}

func (p *previews) pruneFailed(listed map[string]bool) {
	for name := range p.failed {
		if key, _, ok := strings.Cut(name, "."); ok && !listed[key] {
			delete(p.failed, name)
		}
	}
}

// again has the background look for what changed.
func (p *previews) again() {
	if p == nil {
		return
	}
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// previewed: a's card has a picture, drawn by the host.
func (s *Server) previewed(a artifact.Artifact) bool {
	return s.previews != nil && (Draws(a.Kind) || reads(a.Kind) || a.Kind == artifact.PDF) &&
		(!isOffice(a) || s.office.folder() != "") // drawn once the library is there
}

// previewStamp is what a's picture is made of: the file and those it
// takes in, as they are now; "" for a file gone.
func (s *Server) previewStamp(a artifact.Artifact, workDir string) string {
	stamp, _ := s.fileStamp(a, workDir)
	if stamp == "" {
		return ""
	}
	if a.Kind == artifact.Markdown { // its style is a file of its own
		style := a
		style.Path = revision.StyleOf(a.Path)
		stamp += "\n" + artifact.VersionOf(style)
	}
	return shortHash(previewWay + "\n" + stamp)
}

// readPreview says in a which picture its card has, and whether the app
// is to ask for another: with one before, never while an agent works, who
// may need the browser.
func (s *Server) readPreview(a *Artifact) {
	if !s.previewed(a.Artifact) {
		return
	}
	stamp := s.previewStamp(a.Artifact, workFolder(a.Work))
	if stamp == "" {
		return
	}
	a.Preview, a.PreviewDue = s.previews.of(previewKey(a.Artifact), stamp)
	if a.Preview != "" && s.working() {
		a.PreviewDue = false
	}
}

// makePreview is the stamp of a's picture as the file is now, drawn when
// it is not kept yet.
func (s *Server) makePreview(ctx context.Context, a artifact.Artifact, workDir string) (string, error) {
	select {
	case s.previews.making <- struct{}{}:
		defer func() { <-s.previews.making }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	key, stamp := previewKey(a), s.previewStamp(a, workDir) // read now: another may have made it meanwhile
	if stamp == "" {
		return "", fail(ErrNotFound, "the file is no longer there")
	}
	kept, due := s.previews.of(key, stamp)
	if kept == stamp {
		return stamp, nil
	}
	if !due {
		return "", fail(ErrInput, "the file cannot be drawn")
	}
	data, err := s.drawPreview(ctx, a, workDir)
	if err != nil {
		if ctx.Err() == nil {
			s.previews.fail(key, stamp)
		}
		return "", err
	}
	return stamp, s.previews.keep(key, stamp, data)
}

// drawPreview is a's first window, small, as a WebP.
func (s *Server) drawPreview(ctx context.Context, a artifact.Artifact, workDir string) ([]byte, error) {
	limit := int64(maxShown)
	if isOffice(a) {
		limit = MaxOffice
	}
	data, _, err := artifact.Read(a, limit)
	if err != nil {
		return nil, err
	}
	if reads(a.Kind) && len(bytes.TrimSpace(data)) == 0 {
		return nil, fail(ErrInput, "the file is empty")
	}
	img, err := s.cfg.Draw(ctx, ToDraw{Kind: a.Kind, Language: a.Language, Path: a.Path, Data: data, Root: cmp.Or(workDir, filepath.Dir(a.Path))})
	if err != nil {
		return nil, err
	}
	if (reads(a.Kind) || isOffice(a)) && Blank(img) { // the reader failed on it
		return nil, fail(ErrInput, "the file draws nothing")
	}
	return cardPicture(img)
}

// Blank says a file drew nothing: img is empty or all of one colour.
func Blank(img image.Image) bool {
	if img == nil || img.Bounds().Empty() {
		return true
	}
	b := img.Bounds()
	r, g, bl, a := img.At(b.Min.X, b.Min.Y).RGBA()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if r2, g2, bl2, a2 := img.At(x, y).RGBA(); r2 != r || g2 != g || bl2 != bl || a2 != a {
				return false
			}
		}
	}
	return true
}

// cardPicture is the top of img, as wide as it is, at a card's size.
func cardPicture(img image.Image) ([]byte, error) {
	b := img.Bounds()
	if b.Empty() {
		return nil, fail(ErrInput, "the file draws nothing")
	}
	top := image.NewNRGBA(image.Rect(0, 0, b.Dx(), min(b.Dy(), max(1, b.Dx()*previewHeight/previewWidth))))
	draw.Draw(top, top.Rect, image.NewUniform(color.White), image.Point{}, draw.Src) // a page that says no colour is on white
	draw.Draw(top, top.Rect, img, b.Min, draw.Over)
	if b.Dx() > previewWidth {
		top = picture.Shrink(top, previewWidth, max(1, top.Rect.Dy()*previewWidth/b.Dx()))
	}
	var out bytes.Buffer
	if err := webp.Encode(&out, top, webp.Options{Quality: previewQuality, Method: webp.DefaultMethod}); err != nil {
		return nil, errors.Wrap(err, ErrInput, "cannot make the preview")
	}
	return out.Bytes(), nil
}

// runPreviews makes the pictures due, at the start and after each run or delete.
func (s *Server) runPreviews(ctx context.Context, after time.Duration) {
	defer s.wg.Done()
	first := time.NewTimer(after)
	defer first.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-first.C:
		case <-s.previews.wake:
		}
		s.duePreviews(ctx)
	}
}

// duePreviews makes them one at a time, the latest changed first, and
// stops when an agent begins to work: its end asks again.
func (s *Server) duePreviews(ctx context.Context) {
	before := s.previews.all()
	list, _, err := s.unreadArtifacts(ctx, "")
	if err != nil {
		return
	}
	cards := cardsOf(list.Artifacts)
	sortArtifacts(cards, "changed")
	listed := map[string]bool{}
	for _, a := range cards {
		listed[previewKey(a.Artifact)] = true
	}
	for _, a := range cards {
		if ctx.Err() != nil || s.working() {
			return
		}
		if !s.previewed(a.Artifact) {
			continue
		}
		dir := workFolder(a.Work)
		if _, due := s.previews.of(previewKey(a.Artifact), s.previewStamp(a.Artifact, dir)); due {
			_, _ = s.makePreview(ctx, a.Artifact, dir) // one not drawn: its card does without
		}
	}
	s.previews.sweep(before, listed)
}

// working: an agent works.
func (s *Server) working() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active > 0
}

// cardsOf is a row for each card of the Artifacts page: of the files there
// now, a work shown by one it still has. One deleted elsewhere left a card
// of nothing (30/12, Antonio); it stays in its chat, said gone, and is back
// here with its file (a disk unplugged).
func cardsOf(list []Artifact) []Artifact {
	present := make([]Artifact, 0, len(list))
	seen := make(map[string]bool, len(list))
	for _, a := range list {
		there, ok := seen[a.Path]
		if !ok {
			there = artifact.IsThere(a.Artifact)
			seen[a.Path] = there
		}
		if there {
			present = append(present, a)
		}
	}
	return slices.DeleteFunc(onePerWork(onePerFile(present)), func(a Artifact) bool { return artifactHidden(a, "", "") })
}

// artifactPreview answers the picture kept at ?v, for good: another
// picture has another address.
func (s *Server) artifactPreview(w http.ResponseWriter, r *http.Request) {
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	name := previewFile(previewKey(a), r.URL.Query().Get("v"))
	if s.previews == nil || !previewName.MatchString(name) {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "no such preview"))
		return
	}
	data, err := os.ReadFile(filepath.Join(s.previews.dir, name)) // #nosec G304 G703 -- two digests, in hexadecimal
	if err != nil {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "no such preview"))
		return
	}
	h := w.Header()
	h.Set("Content-Type", "image/webp")
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	_, _ = w.Write(data) // #nosec G705 -- a picture made here, nosniff
}

// newPreview draws the picture due, and answers its stamp once it is kept.
func (s *Server) newPreview(w http.ResponseWriter, r *http.Request) {
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	if !s.previewed(a) {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "this server draws no preview of it"))
		return
	}
	stamp, err := s.makePreview(r.Context(), a, s.workDir(r.Context(), a))
	if err != nil {
		failure(w, http.StatusUnprocessableEntity, fail(ErrInput, "the file cannot be drawn"))
		return
	}
	respond(w, http.StatusOK, map[string]string{"preview": stamp})
}
