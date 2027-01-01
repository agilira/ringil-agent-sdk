// sheet.go: the write_sheet and edit_sheet tools
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	stderrors "errors"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/document"
	"github.com/agilira/ringil-agent-sdk/sheet"
)

// maxSheetLines is how much of a workbook its tools answer with.
const maxSheetLines = 40

type writeSheetIn struct {
	Path   string        `json:"path" desc:"Path of the .xlsx file: absolute, or relative to the first granted directory"`
	Sheets []sheet.Table `json:"sheets" min:"1" max:"50" desc:"The sheets, in order"`
}

type editSheetIn struct {
	Path    string         `json:"path" desc:"Path of the .xlsx or .xlsm file: absolute, or relative to the first granted directory"`
	Changes []sheet.Change `json:"changes" min:"1" max:"500" desc:"The changes, made in order, all or none. Each counts rows and columns as they are after those before it"`
}

func (w *workspace) writeSheetTool() agent.Tool {
	return agent.NewTool("write_sheet",
		"Create an Excel workbook (.xlsx). Give the data and the formulas: this tool sets a plain look, calculates every formula and writes the results. "+
			"Write formulas in English, with commas and points; Excel shows them in the user's language. Use a formula for each value that comes from others. "+
			"Do not make a workbook with a script: rows a script worked out, or too many to write here, go in a CSV file that rows_from names, inside that sheet and not beside sheets. To change a workbook, use edit_sheet. The look is made here, plain on purpose: add no colors and no styles after, unless the user asks for them. Granted directories: "+w.dirList()+".",
		w.writeSheet, agent.Edits())
}

func (w *workspace) editSheetTool() agent.Tool {
	return agent.NewTool("edit_sheet",
		"Change an Excel workbook (.xlsx, .xlsm): cells, rows, columns, sheets and looks. To add to a table use add_rows and add_column: they find its place, its look and its formulas. All the rest stays as it is, charts and pictures included, and every formula is calculated again. "+
			"The workbook must have been read with read_document first, and not changed since. Do not change a workbook with a script, and do not write it again whole. Granted directories: "+w.dirList()+".",
		w.editSheet, agent.Edits())
}

func (w *workspace) writeSheet(ctx context.Context, in writeSheetIn) (string, error) {
	if !strings.EqualFold(path.Ext(in.Path), ".xlsx") {
		return "", agent.ToolError(ErrInput, "write_sheet writes .xlsx files. For CSV, use write_file.")
	}
	t, err := w.target(ctx, in.Path, true)
	if err != nil {
		return "", err
	}
	defer t.close()
	unlock := w.lock(t.real)
	defer unlock()
	var now []byte
	if t.exists {
		if now, err = w.sheetCurrent(t, true); err != nil {
			return "", err
		}
	}
	if err := w.tables(ctx, sheetFileText(t.name, now), in.Sheets); err != nil {
		return "", err
	}
	data, r, err := sheet.Make(ctx, in.Sheets)
	if err != nil {
		return "", sheetError(err)
	}
	if err := w.replaceSheet(ctx, t, now, data); err != nil {
		return "", err
	}
	verb := "Created "
	if t.exists {
		verb = "Wrote "
	}
	return verb + w.display(t.real) + "." + r.String() + w.sheetText(t.name, data), nil
}

// tables puts back in the sheets, for file, the secrets the model saw as marks,
// and gives them their rows from the files that have them.
func (w *workspace) tables(ctx context.Context, file string, sheets []sheet.Table) error {
	if err := w.revealTables(file, sheets); err != nil {
		return err
	}
	for i, t := range sheets {
		if t.RowsFrom == "" {
			continue
		}
		f, err := w.ReadFile(ctx, t.RowsFrom, maxWrite)
		if err != nil {
			return err
		}
		text, ok := textOf(f.Data)
		if !ok {
			return agent.ToolError(ErrInput, "The file of rows_from is no text: write it as a CSV in UTF-8.")
		}
		if err := sheets[i].Take([]byte(text)); err != nil {
			return sheetError(err)
		}
	}
	return nil
}

func (w *workspace) editSheet(ctx context.Context, in editSheetIn) (string, error) {
	if !sheet.Is(in.Path) {
		return "", agent.ToolError(ErrInput, "edit_sheet changes .xlsx and .xlsm files.")
	}
	t, err := w.target(ctx, in.Path, false)
	if err != nil {
		return "", err
	}
	defer t.close()
	unlock := w.lock(t.real)
	defer unlock()
	now, err := w.sheetCurrent(t, false)
	if err != nil {
		return "", err
	}
	if err := w.revealChanges(sheetFileText(t.name, now), in.Changes); err != nil {
		return "", err
	}
	data, r, notes, err := sheet.Edit(ctx, now, in.Changes)
	if err != nil {
		return "", sheetError(err)
	}
	if err := w.replaceSheet(ctx, t, now, data); err != nil {
		return "", err
	}
	said := "Edited " + w.display(t.real) + "."
	for _, n := range notes {
		said += "\n" + n
	}
	return said + r.String() + w.sheetText(t.name, data), nil
}

// replaceSheet writes data, unless the file is no longer what it was when
// the work, that may take seconds, began.
func (w *workspace) replaceSheet(ctx context.Context, t *target, was, data []byte) error {
	if len(data) > maxWrite {
		return agent.ToolError(ErrInput, "The workbook would be larger than 10 MiB.")
	}
	if t.exists {
		now, err := w.current(t, false)
		if err != nil {
			return sheetRead(err)
		}
		if !bytes.Equal(now, was) {
			return agent.ToolError(ErrChanged, "The workbook changed meanwhile: read it again.")
		}
	} else if _, err := t.dir.Lstat(t.name); err == nil {
		return agent.ToolError(ErrChanged, "A file of that name was made meanwhile: read it first.")
	}
	return w.commit(ctx, t, data)
}

// sheetFileText extracts plain text from an existing workbook so Reveal can
// restore marks referring to secrets already in the file.
func sheetFileText(name string, data []byte) string {
	if len(data) == 0 {
		return ""
	}
	doc, err := document.Read(bytes.NewReader(data), int64(len(data)), name, document.Limits{})
	if err != nil {
		return ""
	}
	return doc.Text
}

// revealTables puts back secrets the model saw as marks in write_sheet's
// typed fields without mutating raw JSON structure.
func (w *workspace) revealTables(file string, tables []sheet.Table) error {
	if w.revealed == nil {
		return nil
	}
	for i := range tables {
		if err := w.revealTable(file, &tables[i]); err != nil {
			return err
		}
	}
	return nil
}

func (w *workspace) revealTable(file string, t *sheet.Table) error {
	if err := w.reveal(file, &t.Name); err != nil {
		return err
	}
	if err := w.revealColumns(file, t.Columns); err != nil {
		return err
	}
	if err := w.revealCells(file, t.Rows); err != nil {
		return err
	}
	if err := w.revealCells(file, t.Totals); err != nil {
		return err
	}
	return w.revealCharts(file, t.Charts)
}

func (w *workspace) revealCharts(file string, charts []sheet.Chart) error {
	for i := range charts {
		if err := w.revealChart(file, &charts[i]); err != nil {
			return err
		}
	}
	return nil
}

func (w *workspace) revealChart(file string, c *sheet.Chart) error {
	said := []*string{&c.Title, &c.Labels}
	for i := range c.Values {
		said = append(said, &c.Values[i])
	}
	return w.reveal(file, said...)
}

// revealChanges puts back secrets the model saw as marks in edit_sheet's
// typed fields without mutating raw JSON structure.
func (w *workspace) revealChanges(file string, changes []sheet.Change) error {
	if w.revealed == nil {
		return nil
	}
	for i := range changes {
		if err := w.revealChange(file, &changes[i]); err != nil {
			return err
		}
		if c := changes[i].Chart; c != nil {
			if err := w.revealChart(file, c); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *workspace) revealChange(file string, c *sheet.Change) error {
	if err := w.reveal(file, &c.Sheet, &c.Cell, &c.Column, &c.Range, &c.Format, &c.Name); err != nil {
		return err
	}
	if err := w.revealCell(file, &c.Each); err != nil {
		return err
	}
	for _, rows := range [][][]sheet.Cell{c.Values, c.Rows, c.Totals} {
		if err := w.revealCells(file, rows); err != nil {
			return err
		}
	}
	if err := w.revealCharts(file, c.Charts); err != nil {
		return err
	}
	if err := w.revealColumns(file, c.Columns); err != nil || c.Style == nil {
		return err
	}
	return w.reveal(file, &c.Style.Format, &c.Style.Color, &c.Style.Background, &c.Style.Align)
}

func (w *workspace) revealColumns(file string, columns []sheet.Column) error {
	for i := range columns {
		c := &columns[i]
		if err := w.reveal(file, &c.Name, &c.Format, &c.Formula); err != nil {
			return err
		}
	}
	return nil
}

func (w *workspace) revealCells(file string, rows [][]sheet.Cell) error {
	for i := range rows {
		for j := range rows[i] {
			if err := w.revealCell(file, &rows[i][j]); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *workspace) revealCell(file string, c *sheet.Cell) error {
	if c == nil || *c == nil {
		return nil
	}
	trimmed := bytes.TrimSpace(**c)
	if len(trimmed) == 0 || trimmed[0] != '"' {
		return nil
	}
	var s string
	if err := json.Unmarshal(**c, &s); err != nil {
		return nil
	}
	orig := s
	if err := w.reveal(file, &s); err != nil {
		return err
	}
	if s == orig {
		return nil
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return agent.ToolError(ErrInput, "A hidden key cannot be written in a cell.")
	}
	msg := json.RawMessage(raw)
	*c = &msg
	return nil
}

// sheetCurrent checks the workbook size before requiring read state, so an
// oversized workbook returns ErrCannot instead of looping on ErrNotRead.
func (w *workspace) sheetCurrent(t *target, whole bool) ([]byte, error) {
	if info, err := t.dir.Lstat(t.name); err == nil && info.Size() > maxWrite {
		return nil, agent.ToolError(ErrCannot, "The workbook is larger than 10 MiB: it cannot be changed here.")
	}
	now, err := w.current(t, whole)
	if err != nil {
		return nil, sheetRead(err)
	}
	return now, nil
}

// sheetRead names the tool that reads a workbook, where current names the
// one of texts.
func sheetRead(err error) error {
	if errors.HasCode(err, ErrNotRead) {
		return agent.ToolError(ErrNotRead, "Read the workbook with read_document first, whole if you are to replace it.")
	}
	return err
}

func sheetError(err error) error {
	var e *errors.Error
	if stderrors.As(err, &e) && errors.HasCode(err, sheet.ErrInput) {
		return agent.ToolError(ErrInput, e.Message)
	}
	if stderrors.Is(err, context.DeadlineExceeded) {
		return agent.ToolError(ErrInput, "The changes and their formulas take too long: nothing was written. Make fewer at once, or simpler formulas.")
	}
	return err
}

// sheetText is the beginning of the workbook as it is now: the model checks
// its results without reading it again.
func (w *workspace) sheetText(name string, data []byte) string {
	doc, err := document.Read(bytes.NewReader(data), int64(len(data)), name, document.Limits{Formulas: true})
	if err != nil {
		return ""
	}
	text := strings.TrimSpace(doc.Text)
	if w.hide != nil && doc.Text != "" {
		text = w.hide(doc.Text)(text)
	}
	lines := strings.Split(text, "\n")
	more := ""
	if n := len(lines) - maxSheetLines; n > 0 {
		lines, more = lines[:maxSheetLines], "\n["+strconv.Itoa(n)+" more lines: read_document shows them.]"
	}
	return "\nIt holds now, each result with its formula:\n" + strings.Join(lines, "\n") + more + sheet.Parts(data)
}

// sawSheet remembers the workbook o as read, for edit_sheet, and says what
// it has beside its cells.
func (w *workspace) sawSheet(o *opened, whole bool) string {
	if !sheet.Is(o.real) || o.info.Size() > maxWrite {
		return ""
	}
	data, err := io.ReadAll(io.NewSectionReader(o.f, 0, o.info.Size()))
	if err != nil {
		return ""
	}
	w.remember(o.real, stamp{sum: sha256.Sum256(data), whole: whole})
	return sheet.Parts(data)
}
