// thumb.go: a picture's small copy, for the gallery's grid
//
// The grid shows each picture some 240 pixels wide: its whole file (a
// 2K or 4K PNG of megabytes) read and decoded for it made the page slow
// (11/12). A copy ThumbWidth wide (twice the tile, for sharp screens) is
// made the first time it is asked, and kept beside the files; the whole
// file stays for the screen's view.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gallery

import (
	"bytes"
	"context"
	stderrors "errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
	"github.com/agilira/ringil-agent-sdk/internal/picture"
)

const (
	// ThumbWidth is a small copy's width, in pixels.
	ThumbWidth = 480
	// ThumbVersion names the way the copies are made: asked as
	// ?thumb=ThumbVersion and kept under it, so a copy made another way
	// (another width, another filter) is never one a browser or the
	// directory kept from before. Changed with the way.
	ThumbVersion = "1"
	thumbsDir    = "thumbs"
	thumbQuality = 82
	// MaxPosterBytes bounds a video's frame sent to be kept, and
	// maxPosterSide, maxPosterPixels its decoded size: the app sends
	// PosterWidth at most (audit 12/12: one at the pictures' bound took
	// some 350 MB to decode).
	MaxPosterBytes  = 4 << 20
	maxPosterSide   = 4096
	maxPosterPixels = 16 << 20
	// PosterWidth is a video's kept frame's width at most: wider than a
	// picture's copy, as it is also shown on the whole screen while the
	// video loads (12/12: 480 showed soft there).
	PosterWidth = 960
)

// thumbKinds are the media types a small copy is kept as.
var thumbKinds = []string{"image/jpeg", "image/png"}

// thumbWork makes the small copies one at a time: a picture at the
// bound, decoded, takes some 600 MB, and a page of tiles asks them all
// at once (audit 11/12). A copy asked again while it is made is waited
// for, never made twice.
type thumbWork struct {
	mu     sync.Mutex
	making map[string]*thumbJob
	slot   chan struct{}
}

// thumbJob is a copy being made: done closed when it is, err its end;
// dropped where its asker went before it was made (made by none).
type thumbJob struct {
	done    chan struct{}
	err     error
	dropped bool
}

func newThumbWork() thumbWork {
	return thumbWork{making: map[string]*thumbJob{}, slot: make(chan struct{}, 1)}
}

// made makes the item id's copy with do, or waits for the one being
// made; ctx ended (the tile gone from the page), it waits no more.
func (w *thumbWork) made(ctx context.Context, id string, do func() error) error {
	w.mu.Lock()
	for job, ok := w.making[id]; ok; job, ok = w.making[id] {
		w.mu.Unlock()
		if err := waitFor(ctx, job); err != nil || !job.dropped {
			return err
		}
		w.mu.Lock() // its asker went before it was made: made here
	}
	job := &thumbJob{done: make(chan struct{})}
	w.making[id] = job
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		delete(w.making, id)
		w.mu.Unlock()
		close(job.done)
	}()
	select {
	case w.slot <- struct{}{}:
	case <-ctx.Done():
		job.dropped = true
		return errors.Wrap(ctx.Err(), ErrIO, "the copy is no longer asked")
	}
	defer func() { <-w.slot }()
	job.err = do()
	return job.err
}

// waitFor waits for job, made by another asker: its end, or ctx's.
func waitFor(ctx context.Context, job *thumbJob) error {
	select {
	case <-job.done:
		if job.dropped {
			return nil
		}
		return job.err
	case <-ctx.Done():
		return errors.Wrap(ctx.Err(), ErrIO, "the copy is no longer asked")
	}
}

// Thumb opens the small copy of the item's picture, made now if it is
// not yet, and says its media type; false where there is none to make:
// not a picture read here (WebP, SVG, a GIF: its frames, a video), or
// one no wider than a copy would be. The caller closes the file.
func (l *Local) Thumb(ctx context.Context, it Item) (*os.File, string, bool, error) {
	if it.Kind == artifact.Video {
		return l.poster(it)
	}
	if !thumbed(it) {
		return nil, "", false, nil
	}
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return nil, "", false, errors.Wrap(err, ErrIO, "cannot open the gallery")
	}
	defer closeRoot(root)
	if f, kind, err := openThumb(root, it); err != nil || f != nil {
		return f, kind, f != nil, err
	}
	if err := l.thumbs.made(ctx, it.ID, func() error { return makeThumb(root, it) }); err != nil {
		return nil, "", false, err
	}
	f, kind, err := openThumb(root, it)
	if err == nil && f == nil {
		err = errors.New(ErrIO, "the small copy is gone") // removed meanwhile
	}
	return f, kind, f != nil, err
}

// poster opens a video's kept frame; false where none is kept.
func (l *Local) poster(it Item) (*os.File, string, bool, error) {
	if !it.Poster {
		return nil, "", false, nil
	}
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return nil, "", false, errors.Wrap(err, ErrIO, "cannot open the gallery")
	}
	defer closeRoot(root)
	f, kind, err := openThumb(root, it)
	return f, kind, f != nil, err
}

// SetPoster implements Store. A video's frame is drawn by the app's
// browser, which plays it (12/12: the grid showed each video as a
// player, loading its head every time; no decoder of videos here). It
// must be a JPEG: shrunk to PosterWidth when wider, written again (only
// its pixels kept). One kept stays, as its address is kept by browsers
// for good.
func (l *Local) SetPoster(ctx context.Context, id string, data []byte) (Item, error) {
	small, err := posterOf(data)
	if err != nil {
		return Item{}, err
	}
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return Item{}, errors.Wrap(err, ErrIO, "cannot open the gallery")
	}
	defer closeRoot(root)
	var kept Item
	err = l.locked(ctx, root, func(idx *index) (bool, error) {
		var changed bool
		kept, changed, err = keepPoster(root, idx, id, small)
		return changed, err
	})
	return kept, err
}

// keepPoster writes small as the video id's frame in idx, under the
// lock. One kept stays; one said kept but gone (removed by hand) is
// written again (audit 12/12: its tile broken for good).
func keepPoster(root *os.Root, idx *index, id string, small []byte) (Item, bool, error) {
	at := slices.IndexFunc(idx.Items, func(x Item) bool { return x.ID == id })
	if at < 0 {
		return Item{}, false, errors.New(ErrNotFound, "no such item in the gallery")
	}
	it := idx.Items[at]
	if it.Kind != artifact.Video {
		return Item{}, false, refuse("only a video has a frame kept")
	}
	if _, err := root.Stat(thumbOf(it, "image/jpeg")); it.Poster && err == nil {
		return it, false, nil
	}
	if err := root.MkdirAll(thumbsDir, 0o700); err != nil {
		return Item{}, false, errors.Wrap(err, ErrIO, "cannot keep the frame")
	}
	if err := atomicfile.Write(root, thumbOf(it, "image/jpeg"), small); err != nil {
		return Item{}, false, errors.Wrap(err, ErrIO, "cannot keep the frame")
	}
	it.Poster = true
	idx.Items[at] = it
	return it, true, nil
}

// posterOf is data, a JPEG, as it is kept: its size read first (never a
// bomb decoded), shrunk to PosterWidth when wider, encoded again.
func posterOf(data []byte) ([]byte, error) {
	c, err := posterSize(data)
	if err != nil {
		return nil, err
	}
	m, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.Wrap(err, ErrInput, "cannot read the frame")
	}
	src := picture.NRGBA(m)
	if c.Width > PosterWidth {
		src = picture.Shrink(src, PosterWidth, max(1, c.Height*PosterWidth/c.Width))
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, src, &jpeg.Options{Quality: thumbQuality}); err != nil {
		return nil, errors.Wrap(err, ErrIO, "cannot keep the frame")
	}
	return b.Bytes(), nil
}

// posterSize is the size of data, a JPEG frame within the bounds.
func posterSize(data []byte) (image.Config, error) {
	if len(data) == 0 || len(data) > MaxPosterBytes {
		return image.Config{}, refuse("the frame is empty or too large")
	}
	c, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "jpeg" {
		return image.Config{}, refuse("the frame is not a JPEG")
	}
	if !posterBounded(c) {
		return image.Config{}, refuse("the frame is not a picture kept here")
	}
	return c, nil
}

// posterBounded says whether a frame of size c is one kept here.
func posterBounded(c image.Config) bool {
	w, h := c.Width, c.Height
	return w >= 1 && h >= 1 && w <= maxPosterSide && h <= maxPosterSide && w*h <= maxPosterPixels
}

// openThumb opens the item's small copy and says its type; none (nil)
// where it is not made yet.
func openThumb(root *os.Root, it Item) (*os.File, string, error) {
	for _, kind := range thumbKinds {
		f, err := atomicfile.OpenRegular(root, thumbOf(it, kind))
		if err == nil {
			return f, kind, nil
		}
		if !stderrors.Is(err, fs.ErrNotExist) {
			return nil, "", errors.Wrap(err, ErrIO, "cannot read the small copy")
		}
	}
	return nil, "", nil
}

// thumbed says whether the item has a small copy: a picture of a kind
// read here, wider than the copy. Never a GIF: its copy, one frame, would
// no longer move.
func thumbed(it Item) bool {
	switch it.MediaType {
	case "image/png", "image/jpeg":
	default:
		return false
	}
	return it.Kind == artifact.Image && it.Width > ThumbWidth && picture.Bounded(image.Config{Width: it.Width, Height: it.Height})
}

// thumbOf is the item's small copy within the directory, of media type
// kind: a JPEG for a picture all opaque, else a PNG (its transparency).
func thumbOf(it Item, kind string) string {
	ext := ".jpg"
	if kind == "image/png" {
		ext = ".png"
	}
	return filepath.Join(thumbsDir, it.ID+".v"+ThumbVersion+ext)
}

// sweepThumbs removes the small copies of no item of the index, or made
// another way: an item removed while its copy was made (the copy written
// after), an older ThumbVersion. Hidden names, copies cut short, are
// removeLeftovers', and anything not a file is left as it is. An index
// that cannot be read removes nothing: it is said where it is read.
func (l *Local) sweepThumbs() error {
	idx, err := l.snapshot(context.Background())
	if err != nil {
		return nil //nolint:nilerr // said where the index is read
	}
	kept := keptThumbs(idx)
	dir := filepath.Join(l.dir, thumbsDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if kept[e.Name()] || strings.HasPrefix(e.Name(), ".") || !e.Type().IsRegular() {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// keptThumbs are the names the index's items' copies may have.
func keptThumbs(idx *index) map[string]bool {
	kept := map[string]bool{}
	for _, it := range idx.Items {
		for _, name := range copiesOf(it) {
			kept[filepath.Base(name)] = true
		}
	}
	return kept
}

// copiesOf are the names, within the directory, the item's copies may
// have: its small copy, its sizes in each format (sized.go).
func copiesOf(it Item) []string {
	var out []string
	for _, kind := range thumbKinds {
		out = append(out, thumbOf(it, kind))
	}
	return append(out, sizedNames(it)...)
}

// makeThumb makes the item's small copy. It is shrunk before it is
// turned upright: the turn then moves its few pixels, not the picture's.
func makeThumb(root *os.Root, it Item) error {
	src, o, err := readPicture(root, it, func(wide, _ int) bool { return wide > ThumbWidth })
	if err != nil {
		return err
	}
	w, h := smallShape(src.Rect.Dx(), src.Rect.Dy(), o)
	data, kind, err := encodeThumb(picture.Upright(picture.Shrink(src, w, h), o))
	if err != nil {
		return err
	}
	if err := root.MkdirAll(thumbsDir, 0o700); err != nil {
		return errors.Wrap(err, ErrIO, "cannot keep the small copy")
	}
	if err := atomicfile.Write(root, thumbOf(it, kind), data); err != nil {
		return errors.Wrap(err, ErrIO, "cannot keep the small copy")
	}
	return nil
}

// smallShape is the shape a w x h picture is shrunk to, as it is stored,
// for its copy upright to be ThumbWidth wide: turned (orientation 5 to
// 8), its stored height becomes the width.
func smallShape(w, h, o int) (int, int) {
	if o >= 5 {
		return max(1, w*ThumbWidth/h), ThumbWidth
	}
	return ThumbWidth, max(1, h*ThumbWidth/w)
}

// readPicture decodes the item's picture as it is stored, and says its
// EXIF orientation (a JPEG's; 0 for none): how it is turned upright, as
// the browser shows it (the copy no longer has its EXIF). worth says, of
// its width upright and its long side, whether a copy is worth making.
func readPicture(root *os.Root, it Item, worth func(wide, long int) bool) (*image.NRGBA, int, error) {
	f, err := atomicfile.OpenRegular(root, fileOf(it))
	if err != nil {
		return nil, 0, errors.Wrap(err, ErrNotFound, "the gallery's file is no longer there")
	}
	defer closeFile(f)
	c, format, err := image.DecodeConfig(f) // its size first: never a bomb decoded
	if err != nil {
		return nil, 0, pictureError(err)
	}
	o, err := orientationOf(f, format)
	if err != nil {
		return nil, 0, err
	}
	wide := c.Width
	if o >= 5 {
		wide = c.Height
	}
	if !picture.Bounded(c) || !worth(wide, max(c.Width, c.Height)) {
		return nil, 0, refuse("no small copy of this picture")
	}
	m, _, err := image.Decode(f)
	if err != nil {
		return nil, 0, pictureError(err)
	}
	return picture.NRGBA(m), o, nil
}

// pictureError is a picture not read: the file not read (ErrIO), or
// not a picture read here, damaged (ErrInput: the whole file answered).
func pictureError(err error) error {
	if _, ok := stderrors.AsType[*fs.PathError](err); ok {
		return errors.Wrap(err, ErrIO, "cannot read the picture")
	}
	return errors.Wrap(err, ErrInput, "cannot read the picture")
}

// orientationOf is the EXIF orientation of f's head (0 for none, and
// for all but a JPEG), f left at its start to be decoded.
func orientationOf(f *os.File, format string) (int, error) {
	head := make([]byte, 64<<10)
	n, err := f.ReadAt(head, 0)
	if err != nil && !stderrors.Is(err, io.EOF) {
		return 0, errors.Wrap(err, ErrIO, "cannot read the picture")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return 0, errors.Wrap(err, ErrIO, "cannot read the picture")
	}
	return picture.Orientation(head[:n], format), nil
}

// encodeThumb is small as a JPEG when all opaque, else as a PNG (its
// transparency kept), and its media type.
func encodeThumb(small *image.NRGBA) ([]byte, string, error) {
	var b bytes.Buffer
	kind, err := "image/jpeg", error(nil)
	if small.Opaque() {
		err = jpeg.Encode(&b, small, &jpeg.Options{Quality: thumbQuality})
	} else {
		kind, err = "image/png", png.Encode(&b, small)
	}
	if err != nil {
		return nil, "", errors.Wrap(err, ErrIO, "cannot make the small copy")
	}
	return b.Bytes(), kind, nil
}
