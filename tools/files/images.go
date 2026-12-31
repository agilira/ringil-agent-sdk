// images.go: the edit_images tool: size, shape, format of pictures
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/document"
	"github.com/agilira/ringil-agent-sdk/internal/picture"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/pdf"
)

const (
	maxPicture = 64 << 20 // the largest picture file read
	maxTaken   = 200      // the pictures a call takes out of PDFs
)

type editImagesIn struct {
	Changes []imageChange `json:"changes" min:"1" max:"100" desc:"The pictures"`
	Width   int           `json:"width,omitempty" min:"1" max:"10000" desc:"At most this wide, in pixels; the height follows. Never enlarged"`
	Height  int           `json:"height,omitempty" min:"1" max:"10000" desc:"At most this high, in pixels"`
	Shape   string        `json:"shape,omitempty" desc:"Cut to this shape around the centre, as width:height: 1:1, 4:5, 16:9. For an exact size, give shape and width"`
	Turn    int           `json:"turn,omitempty" desc:"Degrees clockwise: 90, 180 or 270; a photo is put upright by itself"`
	MaxKB   int           `json:"max_kb,omitempty" min:"1" desc:"The most each may weigh, in KB, if the user said it: .jpg and .webp only"`
}

type imageChange struct {
	Path  string `json:"path" desc:"The picture: JPEG, PNG, WebP or GIF; or a PDF, to take pictures out of it"`
	To    string `json:"to" desc:"The new file, whose ending says the format: .jpg, .png or .webp; or a folder, to keep the name. For a PDF, a folder: many are made"`
	Area  string `json:"area,omitempty" desc:"Keep only this part, as left,top,width,height in percent: 10,20,50,30. Look at the picture first"`
	Take  string `json:"take,omitempty" enum:"pictures,pages" desc:"For a PDF: the pictures in it (default), or its whole pages, each a picture"`
	Pages string `json:"pages,omitempty" desc:"For a PDF: only these pages, such as 1,3-5; default all"`
	// Models say these of each picture, and they were passed over: the copies
	// came out as large as the pictures (31/12).
	Width  int    `json:"width,omitempty" min:"1" max:"10000" desc:"For this one alone; so the next four"`
	Height int    `json:"height,omitempty" min:"1" max:"10000"`
	Shape  string `json:"shape,omitempty"`
	Turn   int    `json:"turn,omitempty"`
	MaxKB  int    `json:"max_kb,omitempty" min:"1"`
}

func (w *workspace) editImagesTool() agent.Tool {
	return agent.NewTool("edit_images",
		"Resize, crop, turn, lighten or convert pictures, and take the pictures or the pages out of a PDF as image files: many in one call, exactly and for free. The user's stay as they are: each is a new file. "+
			"It draws nothing: what is in the picture stays the same.",
		w.editImages, agent.Edits())
}

// imageFormats are the formats written, by a file's ending.
var imageFormats = map[string]string{".jpg": "jpeg", ".jpeg": "jpeg", ".png": "png", ".webp": "webp"}

func (w *workspace) editImages(ctx context.Context, in editImagesIn) (string, error) {
	w.organizing.Lock()
	defer w.organizing.Unlock()
	e := &imageRun{w: w, all: in}
	for _, c := range in.Changes {
		if err := e.change(ctx, c); err != nil {
			e.back() // all of them, or none
			return "", err
		}
	}
	return strings.Join(append(e.lines, e.notes...), "\n"), nil
}

// shapeOf is a width:height as a number; 0 for none.
func shapeOf(shape string) (float64, error) {
	if shape == "" {
		return 0, nil
	}
	a, b, ok := strings.Cut(shape, ":")
	w, errW := strconv.ParseFloat(strings.TrimSpace(a), 64)
	h, errH := strconv.ParseFloat(strings.TrimSpace(b), 64)
	if !ok || errW != nil || errH != nil || !(w > 0 && h > 0 && w/h <= 100 && h/w <= 100) {
		return 0, agent.ToolError(ErrInput, "shape is width:height, such as 1:1 or 16:9.")
	}
	return w / h, nil
}

// imageRun is one call at work: what it made, and what it says.
type imageRun struct {
	w     *workspace
	all   editImagesIn
	lines []string // the files made
	notes []string
	undo  []func()
}

func (e *imageRun) back() {
	for i := range e.undo {
		e.undo[len(e.undo)-1-i]()
	}
}

// change makes the picture, or those of a PDF, that c asks for.
func (e *imageRun) change(ctx context.Context, c imageChange) error {
	from, err := e.w.ReadFile(ctx, c.Path, maxDocument)
	if err != nil {
		return err
	}
	how, err := e.howFor(c)
	if err != nil {
		return err
	}
	if bytes.HasPrefix(from.Data, []byte("%PDF-")) {
		return e.ofPDF(ctx, c, from, how)
	}
	return e.ofPicture(ctx, c, from, how)
}

// howFor is how the picture of c is made: as c says, else as is said of all.
func (e *imageRun) howFor(c imageChange) (how picture.Remake, err error) {
	turn := cmp.Or(c.Turn, e.all.Turn)
	if turn%90 != 0 || turn < -270 || turn > 270 {
		return how, agent.ToolError(ErrInput, "turn is 90, 180 or 270.")
	}
	how = picture.Remake{Turn: turn / 90, Width: cmp.Or(c.Width, e.all.Width), Height: cmp.Or(c.Height, e.all.Height), Bytes: cmp.Or(c.MaxKB, e.all.MaxKB) * 1000}
	if how.Ratio, err = shapeOf(cmp.Or(c.Shape, e.all.Shape)); err != nil {
		return how, err
	}
	how.Area, err = areaOf(c.Area)
	return how, err
}

func (e *imageRun) ofPicture(ctx context.Context, c imageChange, from Content, how picture.Remake) error {
	if len(from.Data) > maxPicture {
		return agent.ToolError(ErrCannot, quoteName(c.Path)+" is larger than 64 MiB.")
	}
	at, err := e.w.destination(ctx, from.Path, c.To)
	if err != nil {
		return err
	}
	if how.Format = imageFormats[strings.ToLower(filepath.Ext(at))]; how.Format == "" {
		return agent.ToolError(ErrInput, "to needs a name ending in .jpg, .png or .webp.")
	}
	if moves(from.Data) {
		return agent.ToolError(ErrCannot, quoteName(c.Path)+" is an animation: here it would stop moving.")
	}
	data, size, err := how.Again(from.Data)
	if err != nil {
		return pictureSaid(c.Path, from.Data, err)
	}
	if len(data) >= len(from.Data) && how.Same(from.Data, size) {
		data = from.Data // written anew it would weigh more, and be worse
	}
	return e.put(ctx, at, data, size)
}

// put writes one picture made.
func (e *imageRun) put(ctx context.Context, at string, data []byte, size image.Point) error {
	real, undo, err := e.w.putNew(ctx, at, data)
	if err != nil {
		return err
	}
	e.undo = append(e.undo, undo)
	e.lines = append(e.lines, "Made "+e.w.display(real)+": "+strconv.Itoa(size.X)+"x"+strconv.Itoa(size.Y)+" pixels, "+strconv.Itoa(max(1, len(data)/1000))+" KB.")
	return nil
}

// errEnough ends the taking: there are maxTaken.
var errEnough = errors.New(ErrInput, "enough")

// ofPDF takes the pictures out of the PDF from, or its pages as pictures.
func (e *imageRun) ofPDF(ctx context.Context, c imageChange, from Content, how picture.Remake) error {
	stem, ext, err := e.w.namesFor(ctx, from.Path, c.To)
	if err != nil {
		return err
	}
	how.Format = imageFormats[strings.ToLower(ext)]
	before := len(e.lines)
	err = pdf.Take(ctx, bytes.NewReader(from.Data), int64(len(from.Data)), c.Pages, c.Take == "pages", e.taker(ctx, c, how, stem, ext))
	switch {
	case err == errEnough: //nolint:errorlint // ours, given back as it is
		e.notes = append(e.notes, "There are more: at most "+strconv.Itoa(maxTaken)+" are made in a call. Ask for the pages after the last one.")
		return nil
	case errors.HasCode(err, document.ErrFormat):
		e.w.shut(pathsec.Real(from.Path))
	case err == nil && len(e.lines) == before:
		if len(e.notes) > 0 {
			return agent.ToolError(ErrInput, strings.Join(e.notes, " "))
		}
		return agent.ToolError(ErrInput, "There are no pictures in "+quoteName(c.Path)+" on those pages. A figure made of lines and text is part of the page: look at the page with view_media, then take pages, with area for the part it is in.")
	}
	return pdfError(err)
}

// taker writes each picture taken. The same one on many pages, a logo, is
// written once.
func (e *imageRun) taker(ctx context.Context, c imageChange, how picture.Remake, stem, ext string) func(pdf.Taken) error {
	seen := map[[sha256.Size]byte]bool{}
	return func(t pdf.Taken) error {
		if t.Left {
			said := "Page " + strconv.Itoa(t.Page) + " has pictures that are not taken, too large or kept in strips: take the page itself, with area for the part."
			if !slices.Contains(e.notes, said) {
				e.notes = append(e.notes, said)
			}
			return nil
		}
		data, size, err := how.Of(t.Image)
		if err != nil {
			return pictureSaid(c.Path, nil, err)
		}
		name := stem + "-p" + strconv.Itoa(t.Page)
		if t.Index > 0 {
			name += "-" + strconv.Itoa(t.Index)
			sum := sha256.Sum256(data)
			if seen[sum] {
				return nil
			}
			seen[sum] = true
		}
		if len(e.lines) == maxTaken {
			return errEnough
		}
		return e.put(ctx, name+ext, data, size)
	}
}

// namesFor is how the pictures out of the PDF from are named, when to is
// said: a folder, or a name each begins with.
func (w *workspace) namesFor(ctx context.Context, from, to string) (stem, ext string, err error) {
	ext = filepath.Ext(to)
	if imageFormats[strings.ToLower(ext)] != "" && !os.IsPathSeparator(to[len(to)-1]) {
		abs, err := w.resolve(ctx, to)
		return strings.TrimSuffix(abs, ext), ext, err
	}
	abs, err := w.resolve(ctx, to)
	name := filepath.Base(from)
	return filepath.Join(abs, strings.TrimSuffix(name, filepath.Ext(name))), ".png", err
}

// areaOf is a left,top,width,height in percent; the zero one for none.
func areaOf(said string) (picture.Area, error) {
	if said == "" {
		return picture.Area{}, nil
	}
	parts := strings.Split(strings.ReplaceAll(said, "%", ""), ",")
	n := make([]float64, len(parts))
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return picture.Area{}, errArea
		}
		n[i] = v
	}
	if len(n) != 4 || !inSide(n[0], n[2]) || !inSide(n[1], n[3]) {
		return picture.Area{}, errArea
	}
	return picture.Area{Left: n[0], Top: n[1], Width: n[2], Height: n[3]}, nil
}

var errArea = agent.ToolError(ErrInput, "area is left,top,width,height in percent of the picture, such as 10,20,50,30.")

// inSide: a part so long from there is inside a side, but for the rounding.
func inSide(from, long float64) bool { return from >= 0 && long > 0 && from+long <= 100.5 }

// putNew writes data in a new file at path, its folders made; undo takes away
// what was made.
func (w *workspace) putNew(ctx context.Context, path string, data []byte) (real string, undo func(), err error) {
	undoFolders := removesNew(filepath.Dir(path))
	p, err := w.place(ctx, path)
	if err != nil {
		undoFolders()
		return "", nil, err
	}
	defer closeRoot(p.dir)
	f, err := p.dir.OpenFile(p.base, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) // #nosec G302 -- a file of the person's own folder
	if err != nil {
		undoFolders()
		return "", nil, statError(err)
	}
	undo = func() {
		_ = os.Remove(p.real) // ours, made now
		undoFolders()
	}
	if err := writeAll(f, data); err != nil {
		undo()
		return "", nil, statError(err)
	}
	w.madeNow(ctx, p.real)
	return p.real, undo, nil
}

func pictureSaid(path string, data []byte, err error) error {
	name := quoteName(path)
	switch {
	case errors.HasCode(err, picture.ErrHeavy):
		return agent.ToolError(ErrInput, name+" cannot weigh so little at this size: give a smaller width, or .jpg or .webp in place of .png.")
	case errors.HasCode(err, picture.ErrTooLarge):
		return agent.ToolError(ErrCannot, name+" is larger than 50 megapixels.")
	case errors.HasCode(err, picture.ErrEncode):
		return agent.ToolError(ErrInput, name+" cannot be written so: a .webp has at most 16383 pixels a side. Give a smaller size, or .jpg.")
	case errors.HasCode(err, picture.ErrInput) && (otherPicture[strings.ToLower(filepath.Ext(path))] || isOther(data)):
		return agent.ToolError(ErrCannot, name+" is of a format not read here.")
	case errors.HasCode(err, picture.ErrInput):
		return agent.ToolError(ErrInput, name+" is not a picture, or is damaged.")
	}
	return err
}

// isOther: data is a picture of a format not read here, whatever its name.
func isOther(data []byte) bool {
	for _, mark := range []string{"II*\x00", "MM\x00*", "BM", "8BPS"} {
		if bytes.HasPrefix(data, []byte(mark)) {
			return true
		}
	}
	return len(data) > 12 && string(data[4:8]) == "ftyp"
}

// otherPicture are the pictures' formats not read here, by their endings.
var otherPicture = map[string]bool{".heic": true, ".heif": true, ".avif": true, ".tif": true, ".tiff": true, ".bmp": true, ".psd": true, ".svg": true, ".ico": true, ".raw": true, ".dng": true, ".cr2": true, ".nef": true}
