// printpage.go: the agent makes PDFs of the pages it writes
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	stderrors "errors"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/camera"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// pagePrinter prints pages for edit_pdf, with the window's browser; nil where
// there is none.
func (c *cli) pagePrinter() func(context.Context, string, []byte) (files.Printed, error) {
	if c.press == nil {
		return nil
	}
	return func(ctx context.Context, path string, data []byte) (files.Printed, error) {
		kind, _ := artifact.KindOf(path, "")
		file := c.toDraw(ctx, path, kind, data)
		out, err := camera.Print(ctx, c.press, c.officeFolder, file)
		if err != nil {
			return files.Printed{}, stderrors.New(plainly(err))
		}
		return files.Printed{PDF: out.PDF, Said: out.Said() + wrongFonts(file)}, nil
	}
}

// plainly is what err says, without its code.
func plainly(err error) string {
	if e, ok := stderrors.AsType[*errors.Error](err); ok {
		return e.Message
	}
	return err.Error()
}
