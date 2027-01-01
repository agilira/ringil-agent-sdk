// merge.go: PDFs put together
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pdf

import (
	"bytes"
	"context"
	stderrors "errors"
	"io"
	"strconv"

	"github.com/agilira/go-errors"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// maxSources bounds the PDFs put together at once.
const maxSources = 50

// Source is a PDF to put with others.
type Source struct {
	Name  string // for what is said of it
	R     io.ReaderAt
	Size  int64
	Pages string // only these; "" for all
	New   bool   // never seen: its pages are among those changed
}

// Merge puts PDFs together, in order. Their forms, bookmarks and
// descriptions stay, which the engine would drop: pdfcpu does it, on each
// PDF as the engine writes it anew, for it is strict on what it reads.
func Merge(ctx context.Context, sources []Source, o Options) (Result, error) {
	if len(sources) < 2 || len(sources) > maxSources {
		return Result{}, errors.New(ErrInput, "Give from 2 to "+strconv.Itoa(maxSources)+" PDFs to put together.")
	}
	ctx, stop := context.WithTimeout(ctx, maxTime)
	defer stop()
	var all []io.ReadSeeker
	var out Result
	total, fields := 0, 0
	for _, s := range sources {
		one, n, err := s.alone(ctx, o)
		if err != nil {
			return Result{}, about(s.Name, err)
		}
		if total += len(one.Data); total > maxOut {
			return Result{}, errors.New(ErrInput, "Together the PDFs are larger than 256 MiB: nothing was written.")
		}
		all = append(all, bytes.NewReader(one.Data))
		out.Pages = append(out.Pages, s.fresh(out.Count, one.Count)...)
		out.Count += one.Count
		fields += n
		for _, note := range one.Notes {
			out.Notes = append(out.Notes, s.Name+": "+note)
		}
	}
	data, err := joined(ctx, sources, all)
	if err != nil {
		return Result{}, err
	}
	out.Data = data
	return out, whole(ctx, data, out.Count, fields)
}

// fresh are the many pages of s after the first ones, when they are New.
func (s Source) fresh(after, many int) (pages []int) {
	for n := range many {
		if s.New {
			pages = append(pages, after+n+1)
		}
	}
	return pages
}

// about says which PDF an error is of.
func about(name string, err error) error {
	var e *errors.Error
	if !stderrors.As(err, &e) {
		return err
	}
	return errors.Wrap(err, e.Code, name+": "+e.Message)
}

// open refuses a PDF its author protected: put with others, it would no
// longer be.
func (s Source) open(ctx context.Context) error {
	closed, err := with(ctx, s.R, s.Size, (*session).protected)
	if closed {
		return errors.New(ErrLocked, "Whoever made this PDF protected it: it cannot be put with others. Tell the user: they can ask for one that is not.")
	}
	return err
}

// alone is the PDF s as it goes with the others, and how many fields it has.
func (s Source) alone(ctx context.Context, o Options) (Result, int, error) {
	if err := s.open(ctx); err != nil {
		return Result{}, 0, err
	}
	c := Change{Action: "keep", Pages: s.Pages}
	if s.Pages == "" {
		c.Pages = "all"
	}
	r, err := Edit(ctx, s.R, s.Size, []Change{c}, o)
	if err != nil {
		return Result{}, 0, err
	}
	f, err := ReadForm(ctx, bytes.NewReader(r.Data), int64(len(r.Data)))
	return r, len(f.Fields), err
}

// joined puts together the PDFs all, made of sources.
func joined(ctx context.Context, sources []Source, all []io.ReadSeeker) ([]byte, error) {
	out, at, err := join(ctx, all)
	if err != nil && ctx.Err() != nil {
		return nil, errors.New(ErrInput, "The PDFs take too long to put together: nothing was written.")
	}
	if err != nil {
		return nil, errors.Wrap(err, ErrInput, sources[at].Name+": something in this PDF is not made as it should be, and it cannot be put with others. Nothing was written. Tell the user: printed again as a PDF, it can be.")
	}
	return out, nil
}

// join also says at which of them it stopped.
func join(ctx context.Context, all []io.ReadSeeker) ([]byte, int, error) {
	conf, err := api.LoadConfiguration(api.ConfigurationOptions{Mode: api.ConfigurationModeStateless})
	if err != nil {
		return nil, 0, err
	}
	conf.Cmd = model.MERGECREATE
	conf.MergeBookmarkMode = model.MergeBookmarkModePreserve
	to, err := api.ReadAndValidate(ctx, all[0], conf)
	if err != nil {
		return nil, 0, err
	}
	to.EnsureVersionForWriting()
	for i, r := range all[1:] {
		if err := add(ctx, r, to, i+1, conf); err != nil {
			return nil, i + 1, err
		}
	}
	var out bytes.Buffer
	err = api.WriteContext(ctx, to, &out)
	return out.Bytes(), 0, err
}

// add puts the PDF r, the i-th, after to.
func add(ctx context.Context, r io.ReadSeeker, to *model.Context, i int, conf *model.Configuration) error {
	from, err := api.ReadAndValidate(ctx, r, conf)
	if err != nil {
		return err
	}
	tie, err := structured(ctx, from, to)
	if err != nil {
		return err
	}
	if err := pdfcpu.MergeXRefTables(ctx, strconv.Itoa(i), from, to, false, false); err != nil {
		return err
	}
	return tie()
}

// whole checks that the PDF put together has all its pages and fields.
func whole(ctx context.Context, data []byte, pages, fields int) error {
	r := bytes.NewReader(data)
	n, err := with(ctx, r, r.Size(), func(s *session) (int, error) { return s.count, nil })
	if err != nil {
		return err
	}
	f, err := ReadForm(ctx, r, r.Size())
	if err != nil {
		return err
	}
	if n != pages || len(f.Fields) != fields {
		return errors.New(ErrInput, "Put together, these PDFs would lose something ("+strconv.Itoa(n)+" pages of "+strconv.Itoa(pages)+", "+strconv.Itoa(len(f.Fields))+" fields of "+strconv.Itoa(fields)+"): nothing was written.")
	}
	return nil
}
