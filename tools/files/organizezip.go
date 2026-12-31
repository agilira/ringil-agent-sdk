// organizezip.go: how organize_files makes and opens zip archives
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"archive/zip"
	"cmp"
	"context"
	stderrors "errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	agent "github.com/agilira/ringil-agent-sdk"
)

// maxUnzipped bounds what an archive may become: a small one may be made to
// fill the disk.
const maxUnzipped = 8 << 30

// zipped are the changes from the i-th that go in one archive: those one after
// the other with the same name for it.
func zipped(all []fileChange, i int) []fileChange {
	end := i + 1
	for end < len(all) && all[end].Do == DoZip && all[end].To == all[i].To {
		end++
	}
	return all[i:end]
}

// zipAll puts the files and folders of parts in one new archive.
func (w *workspace) zipAll(ctx context.Context, parts []fileChange) (step, error) {
	to := parts[0].To
	if !strings.EqualFold(filepath.Ext(to), ".zip") {
		return step{}, agent.ToolError(ErrInput, "zip needs in to the name of a new .zip file.")
	}
	at, err := w.resolve(ctx, to)
	if err != nil {
		return step{}, err
	}
	undoFolders := removesNew(filepath.Dir(at))
	p, err := w.place(ctx, at)
	if err != nil {
		undoFolders()
		return step{}, err
	}
	defer closeRoot(p.dir)
	left, err := w.zipTo(ctx, p, parts)
	undo := func() {
		_ = os.Remove(p.real) // ours, made now
		undoFolders()
	}
	if err != nil {
		undo()
		return step{}, err
	}
	return step{Organized: Organized{Do: DoZip, To: p.real}, undo: undo, kept: leftSaid(left)}, nil
}

func leftSaid(left int) string {
	if left == 0 {
		return ""
	}
	return " " + strconv.Itoa(left) + " of the files are not in it: links, or files that may hold secrets or people's own rules."
}

func (w *workspace) zipTo(ctx context.Context, p place, parts []fileChange) (left int, err error) {
	f, err := p.dir.OpenFile(p.base, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) // #nosec G302 -- a file of the person's own
	if err != nil {
		return 0, statError(err)
	}
	z := &zipper{w: w, z: zip.NewWriter(f), names: map[string]bool{}}
	for _, part := range parts {
		if err = z.add(ctx, part.Path, p.real); err != nil {
			break
		}
	}
	err = cmp.Or(err, systemError(z.z.Close()), systemError(f.Sync()))
	return z.left, cmp.Or(err, systemError(f.Close()))
}

// zipper fills an archive.
type zipper struct {
	w     *workspace
	z     *zip.Writer
	names map[string]bool
	left  int
}

// add puts in the file or folder at path, by its own name.
func (z *zipper) add(ctx context.Context, path, archive string) error {
	from, info, err := z.w.source(ctx, path)
	if err != nil {
		return err
	}
	name := filepath.Base(from)
	if z.names[strings.ToLower(name)] {
		return agent.ToolError(ErrInput, "Two things of the name "+quoteName(name)+" do not go in one archive: put them in a folder each.")
	}
	z.names[strings.ToLower(name)] = true
	if !info.IsDir() {
		return z.file(ctx, from, name, info)
	}
	return z.w.eachIn(ctx, from, func(p string, d fs.DirEntry) error {
		switch {
		case p == archive: // made in the folder it holds
			return nil
		case z.w.policy.excluded(p), !d.IsDir() && !d.Type().IsRegular():
			z.left++
			return skipDir(d)
		}
		as := strings.TrimSuffix(name+"/"+filepath.ToSlash(strings.TrimPrefix(strings.TrimPrefix(p, from), string(filepath.Separator))), "/")
		if d.IsDir() {
			return z.folder(p, as)
		}
		info, err := d.Info()
		if err != nil {
			return statError(err)
		}
		return z.file(ctx, p, as, info)
	})
}

// folder puts in an empty folder: of one with files, their names tell.
func (z *zipper) folder(at, name string) error {
	if in, err := os.ReadDir(at); err != nil || len(in) > 0 {
		return nil //nolint:nilerr // what is in it is said by the walk
	}
	_, err := z.z.Create(name + "/")
	return systemError(err)
}

// firstDay is the first a zip can tell.
var firstDay = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

func skipDir(d fs.DirEntry) error {
	if d.IsDir() {
		return fs.SkipDir
	}
	return nil
}

func (z *zipper) file(ctx context.Context, from, name string, info os.FileInfo) error {
	if err := z.w.isClosed(from); err != nil {
		return err
	}
	o, err := z.w.open(from)
	if err != nil {
		return err
	}
	defer closeQuiet(o.f)
	when := info.ModTime()
	if when.Before(firstDay) {
		when = firstDay
	}
	out, err := z.z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: when})
	if err == nil {
		_, err = io.Copy(out, whileOn{ctx, o.f})
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return systemError(err)
}

// unzip opens the archive at from in a new folder.
func (w *workspace) unzip(ctx context.Context, from, to string) (step, error) {
	z, err := zip.OpenReader(from)
	if err != nil {
		return step{}, agent.ToolError(ErrInput, w.display(from)+" is not a zip archive, or is damaged.")
	}
	defer func() { _ = z.Close() }()
	if err := opens(w.display(from), z.File); err != nil {
		return step{}, err
	}
	at, err := w.resolve(ctx, to)
	if err != nil {
		return step{}, err
	}
	if info, err := os.Stat(at); err == nil && info.IsDir() {
		at = filepath.Join(at, strings.TrimSuffix(filepath.Base(from), filepath.Ext(from)))
	}
	undoFolders := removesNew(filepath.Dir(at))
	p, err := w.place(ctx, at)
	if err != nil {
		undoFolders()
		return step{}, err
	}
	defer closeRoot(p.dir)
	undo := func() {
		_ = os.RemoveAll(p.real) // ours, made now
		undoFolders()
	}
	left, err := w.unzipTo(ctx, p, z.File)
	if err != nil {
		undo()
		return step{}, err
	}
	return step{Organized: Organized{Do: DoUnzip, From: from, To: p.real}, undo: undo, kept: leftSaid(left)}, nil
}

// opens says why an archive is not opened: a password, or too much in it.
func opens(name string, all []*zip.File) error {
	total := uint64(0)
	for _, f := range all {
		if f.Flags&1 != 0 {
			return agent.ToolError(ErrCannot, name+" is closed with a password: ask the user for it, unless they said it.")
		}
		total += min(f.UncompressedSize64, maxUnzipped+1)
	}
	if total > maxUnzipped || len(all) > maxOrganized {
		return agent.ToolError(ErrInput, "This archive holds too much to be opened here: tell the user.")
	}
	return nil
}

func (w *workspace) unzipTo(ctx context.Context, p place, all []*zip.File) (left int, err error) {
	if err := p.dir.Mkdir(p.base, 0o755); err != nil { // #nosec G301 -- a folder of the person's own
		return 0, statError(err)
	}
	in, err := p.dir.OpenRoot(p.base)
	if err != nil {
		return 0, statError(err)
	}
	defer closeRoot(in)
	for _, f := range all {
		name := filepath.Clean(filepath.FromSlash(strings.ReplaceAll(nameIn(f), `\`, "/")))
		switch at := filepath.Join(p.real, name); {
		case strings.HasPrefix(name, "__MACOSX"):
			continue
		case name == ".", !filepath.IsLocal(name), shortName(filepath.Base(name)) != nil, !f.Mode().IsDir() && !f.Mode().IsRegular(), w.policy.excluded(at), w.refusedNew(at) != nil:
			left++
			continue
		}
		if err := unzipOne(ctx, in, name, f); err != nil {
			return 0, err
		}
	}
	return left, nil
}

// nameIn is the name of f: one not in UTF-8 is in the letters of the old
// Windows programs that make such archives.
func nameIn(f *zip.File) string {
	if utf8.ValidString(f.Name) {
		return f.Name
	}
	name, err := charmap.CodePage850.NewDecoder().String(f.Name)
	if err != nil {
		return strings.ToValidUTF8(f.Name, "_")
	}
	return name
}

func damagedZip(err error) bool {
	return stderrors.Is(err, zip.ErrChecksum) || stderrors.Is(err, zip.ErrFormat) || stderrors.Is(err, io.ErrUnexpectedEOF)
}

// unzipOne writes the entry f, no more than it says it is.
func unzipOne(ctx context.Context, in *os.Root, name string, f *zip.File) error {
	if f.Mode().IsDir() || strings.HasSuffix(f.Name, "/") {
		return systemError(in.MkdirAll(name, 0o755)) // #nosec G301 -- a folder of the person's own
	}
	if err := in.MkdirAll(filepath.Dir(name), 0o755); err != nil { // #nosec G301 -- the same
		return systemError(err)
	}
	r, err := f.Open()
	if err != nil {
		return agent.ToolError(ErrInput, quoteName(f.Name)+" in this archive is packed in a way that cannot be opened here.")
	}
	defer func() { _ = r.Close() }()
	out, err := in.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) // #nosec G302 -- a file of the person's own
	if os.IsExist(err) {
		return agent.ToolError(ErrInput, "This archive holds two files named "+quoteName(name)+": it cannot be opened here.")
	}
	if err != nil {
		return systemError(err)
	}
	if err := unzipTo(ctx, out, r, f); err != nil {
		return err
	}
	return systemError(in.Chtimes(name, f.Modified, f.Modified))
}

// unzipTo writes what r gives of f to out, and closes it.
func unzipTo(ctx context.Context, out io.WriteCloser, r io.Reader, f *zip.File) error {
	limit := int64(min(f.UncompressedSize64, maxUnzipped)) // #nosec G115 -- bounded
	n, err := io.Copy(out, io.LimitReader(whileOn{ctx, r}, limit+1))
	err = cmp.Or(ctx.Err(), err, out.Close())
	if damagedZip(err) {
		return agent.ToolError(ErrInput, "This archive is damaged: ask the user for a good copy.")
	}
	if err == nil && n > limit {
		return agent.ToolError(ErrInput, "This archive holds more than it says: it cannot be opened here.")
	}
	return systemError(err)
}
