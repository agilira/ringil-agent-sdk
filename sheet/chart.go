// chart.go: the charts of a sheet, drawn from the columns of its table
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"fmt"
	"html"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

// Chart is a chart of a table's columns. Where it stands, its size and its
// look are seen to here.
type Chart struct {
	Type    string   `json:"type" enum:"column,bar,line,area,pie,doughnut,scatter" desc:"column: amounts side by side, or over few periods. bar: the same lying down, for many or long names. line, area: how something goes over time. pie, doughnut: the parts of a whole, six at most. scatter: how two measures go together"`
	Title   string   `json:"title" desc:"What it shows, in the user's language"`
	Labels  string   `json:"labels,omitempty" desc:"The head of the column with the names or the days along the chart; for scatter, always say it: the one with the first measure. The table's first column when left out"`
	Values  []string `json:"values" min:"1" desc:"The heads of the columns it draws, or their letters when two have the same head; of one unit: amounts and percentages go in two charts. One alone for pie and doughnut"`
	Across  *bool    `json:"across,omitempty" desc:"True when the heads in values are what goes along the chart, as the months of a table with a column for each: each row of the table is then a line or a color. Left out, it is so when there are more of those columns than rows"`
	Stacked bool     `json:"stacked,omitempty" desc:"column, bar, area: the columns one over the other, to see their sum"`
	Colors  []string `json:"colors,omitempty" desc:"Only when the user asks for some, as their brand's: one for each line or color of the chart, or part of a pie, in their order, such as #1F3864"`
}

// The look of a chart made here: thin grey lines, small grey letters, and
// colors that whoever confuses some tells apart, always in this order.
var chartColors = []string{"#257DE0", "#F47230", "#00B894", "#F2A600", "#EE7FAC", "#008A17", "#6A4CE2", "#EC4647"}

const (
	chartWidth  = 620 // pixels
	chartHeight = 340
	maxChart    = 1000
	// manyNames is how many names a chart of that size has room for, and
	// perName the room each one more takes.
	manyNames = 12
	perName   = 26
	// chartGap is how many rows are left between two charts.
	chartGap = 1
	// rowPixels is how high a row is, when one has no height of its own.
	rowPixels = 20
	maxCharts = 20 // of a sheet
	maxSeries = 20 // of a chart
	maxParts  = 40 // of a pie
	// maxTried is how many rows are looked at to choose how amounts are written.
	maxTried = 50
)

var chartTypes = map[string][2]spreadsheets.ChartType{ // side by side, stacked
	"column":   {spreadsheets.Col, spreadsheets.ColStacked},
	"bar":      {spreadsheets.Bar, spreadsheets.BarStacked},
	"area":     {spreadsheets.Area, spreadsheets.AreaStacked},
	"line":     {spreadsheets.Line, spreadsheets.Line},
	"pie":      {spreadsheets.Pie, spreadsheets.Pie},
	"doughnut": {spreadsheets.Doughnut, spreadsheets.Doughnut},
	"scatter":  {spreadsheets.Scatter, spreadsheets.Scatter},
}

func (c Chart) round() bool { return c.Type == "pie" || c.Type == "doughnut" }

// drawing is a chart at work: of the table g of a sheet, at a cell.
type drawing struct {
	f     *spreadsheets.File
	sheet string
	g     grid
	c     Chart
}

// draw puts the chart in the sheet, its first corner in that cell.
func (d drawing) draw(at string) error {
	if err := d.check(); err != nil {
		return err
	}
	labels, err := d.labels()
	if err != nil {
		return err
	}
	columns, err := d.values(labels)
	if err != nil {
		return err
	}
	across, err := d.along(columns)
	if err != nil {
		return err
	}
	chart := d.plain(columns, labels, across)
	if across {
		first, last := columns[0], columns[len(columns)-1]
		for row := d.g.head + 1; row <= d.g.last; row++ {
			chart.Series = append(chart.Series, d.series(row-d.g.head-1, d.cell(labels, row), area{first, d.g.head, last, d.g.head}, area{first, row, last, row}))
		}
		return d.f.AddChart(d.sheet, at, chart)
	}
	for i, col := range columns {
		chart.Series = append(chart.Series, d.series(i, d.cell(col, d.g.head), area{labels, d.g.head + 1, labels, d.g.last}, area{col, d.g.head + 1, col, d.g.last}))
	}
	if d.c.round() {
		chart.Series[0].DataPoint = d.parts()
	}
	return d.f.AddChart(d.sheet, at, chart)
}

func (d drawing) check() error {
	_, known := chartTypes[d.c.Type]
	switch {
	case !known:
		return bad("The chart's type is column, bar, line, area, pie, doughnut or scatter, not ", strconv.Quote(d.c.Type), ".")
	case len(d.c.Values) == 0:
		return bad("A chart needs values, the heads of the columns it draws: ", strings.Join(d.g.names, ", "), ".")
	case d.g.last <= d.g.head:
		return bad("The chart's table has no rows of data.")
	case utf8.RuneCountInString(d.c.Title) > 255:
		return bad("The chart's title is too long: keep it short.")
	}
	if i := slices.IndexFunc(d.c.Colors, func(s string) bool { return !aColor.MatchString(s) }); i >= 0 {
		return bad("A chart's color is written as #1F3864, not ", strconv.Quote(d.c.Colors[i]), ".")
	}
	if d.c.round() {
		return d.checkRound()
	}
	return nil
}

// checkRound: a pie shows one column, of parts one can tell.
func (d drawing) checkRound() error {
	parts := d.g.last - d.g.head
	switch {
	case len(d.c.Values) > 1:
		return bad("A ", d.c.Type, " shows one column: give one of values, or make a column chart.")
	case parts > maxParts:
		return bad("A ", d.c.Type, " of ", strconv.Itoa(parts), " parts cannot be read: make a bar chart, or a table with the largest ones and the rest in one row.")
	}
	return nil
}

// drawn is how many series the chart has.
func (d drawing) drawn(columns []int, across bool) int {
	if across {
		return d.g.last - d.g.head
	}
	return len(columns)
}

// along says whether the chart goes across, and refuses one of too many series.
func (d drawing) along(columns []int) (bool, error) {
	across, err := d.across(columns)
	if n := d.drawn(columns, across); err == nil && n > maxSeries {
		return false, bad("The chart would have ", strconv.Itoa(n), " lines or colors, and at most ", strconv.Itoa(maxSeries), " can be told apart: give fewer values, or make a table with the largest ones and the rest in one row.")
	}
	return across, err
}

// across: each row is a series, and the heads go along the chart. As Excel
// does, when it is not said, with more columns than rows.
func (d drawing) across(columns []int) (bool, error) {
	can := slices.Contains([]string{"column", "bar", "line", "area"}, d.c.Type)
	rows := d.g.last - d.g.head
	beside := true
	for i, col := range columns {
		beside = beside && col == columns[0]+i
	}
	fits := can && beside && rows <= maxSeries
	if d.c.Across == nil {
		return fits && len(columns) > max(rows, 2), nil
	}
	if *d.c.Across && !fits {
		return false, bad("across needs a column, bar, line or area chart, values of columns one beside the other and in their order, and at most ", strconv.Itoa(maxSeries), " rows.")
	}
	return *d.c.Across, nil
}

// labels is the column with the names along the chart.
func (d drawing) labels() (int, error) {
	if strings.TrimSpace(d.c.Labels) == "" {
		return d.g.left, nil
	}
	return d.column(d.c.Labels)
}

// column is the one with that head, or with that letter.
func (d drawing) column(head string) (int, error) {
	var same []int
	var letters []string
	for i, name := range d.g.names {
		if strings.EqualFold(oneSpaced(name), oneSpaced(head)) {
			letter, _ := spreadsheets.ColumnNumberToName(d.g.left + i)
			same, letters = append(same, d.g.left+i), append(letters, letter)
		}
	}
	switch len(same) {
	case 0:
		if col, err := spreadsheets.ColumnNameToNumber(strings.ToUpper(strings.TrimSpace(head))); err == nil && col >= d.g.left && col <= d.g.right {
			return col, nil
		}
		return 0, bad("The chart's table has no column ", strconv.Quote(head), ". Its heads are: ", strings.Join(d.g.names, ", "), ".")
	case 1:
		return same[0], nil
	}
	return 0, bad("The chart's table has more than one column ", strconv.Quote(head), ": say the letter of the one to use, ", strings.Join(letters, " or "), ".")
}

// oneSpaced is a head on one line.
func oneSpaced(s string) string { return strings.Join(strings.Fields(s), " ") }

// values are the columns the chart draws: of numbers, and of one unit.
func (d drawing) values(labels int) ([]int, error) {
	var out []int
	shares := 0
	for _, head := range d.c.Values {
		col, err := d.column(head)
		if err != nil {
			return nil, err
		}
		if err := d.draws(col, labels, head); err != nil {
			return nil, err
		}
		if slices.Contains(out, col) {
			return nil, bad("The chart lists column ", strconv.Quote(head), " more than once.")
		}
		if kindOf(d.code(col)) == percent {
			shares++
		}
		out = append(out, col)
	}
	if shares > 0 && shares < len(out) {
		return nil, bad("In one chart percentages beside amounts cannot be seen: make two charts.")
	}
	return out, nil
}

// draws: the column can be drawn in this chart, with those names.
func (d drawing) draws(col, labels int, head string) error {
	low := 0.0
	if d.c.round() {
		low, _ = d.reach([]int{col})
	}
	switch {
	case col == labels && d.g.left == d.g.right:
		return bad("The chart's table has one column alone: it needs one with the names too.")
	case col == labels:
		return bad("The chart's column ", strconv.Quote(head), " is the one with its names: say in labels another, or in values.")
	case !d.hasNumbers(col):
		return bad("The chart's column ", strconv.Quote(head), " has no numbers to draw.")
	case d.c.Type == "scatter" && !d.hasNumbers(labels):
		return bad("A scatter chart shows how two measures go together: say in labels the head of the first, a column of numbers, and in values the second.")
	case low < 0:
		return bad("A ", d.c.Type, " cannot show amounts below zero, and column ", strconv.Quote(head), " has some: make a column or bar chart.")
	}
	return nil
}

// hasNumbers: some cell of the column has a number or a formula, or they are
// all still to be filled in.
func (d drawing) hasNumbers(col int) bool {
	texts := false
	for row := d.g.head + 1; row <= d.g.last; row++ {
		cell := cellAt(col, row)
		if formula, _ := d.f.GetCellFormula(d.sheet, cell); formula != "" {
			return true
		}
		switch kind, _ := d.f.GetCellType(d.sheet, cell); kind {
		case spreadsheets.CellTypeSharedString, spreadsheets.CellTypeInlineString:
			texts = true
		default:
			if v, _ := d.f.GetCellValue(d.sheet, cell); v != "" {
				return true
			}
		}
	}
	return !texts
}

// code is the format of the column's numbers: of the first there is, or of the
// first cell of those still to be filled in.
func (d drawing) code(col int) string {
	for row := d.g.head + 1; row <= d.g.last; row++ {
		cell := cellAt(col, row)
		formula, _ := d.f.GetCellFormula(d.sheet, cell)
		if v, _ := d.f.GetCellValue(d.sheet, cell); v != "" || formula != "" {
			return codeAt(d.f, d.sheet, cell)
		}
	}
	return codeAt(d.f, d.sheet, cellAt(col, d.g.head+1))
}

// plain is the chart with nothing drawn yet.
func (d drawing) plain(columns []int, labels int, across bool) *spreadsheets.Chart {
	first, names, drawn := columns[0], d.g.last-d.g.head, len(columns)
	if across {
		names, drawn = drawn, names
	}
	kind, stacked := chartTypes[d.c.Type], 0
	if d.c.Stacked {
		stacked = 1
	}
	small := spreadsheets.Font{Size: 10, Color: headText, Family: "Calibri"}
	// the parts of a pie put in later take colors by themselves
	vary, gap := d.c.round(), uint(60)
	wide, high := d.size(names)
	chart := &spreadsheets.Chart{
		Type:       kind[stacked],
		Dimension:  spreadsheets.ChartDimension{Width: wide, Height: high},
		Format:     spreadsheets.GraphicOptions{Positioning: "oneCell", AltText: d.c.Title},
		Title:      spreadsheets.ChartTitle{Paragraph: []spreadsheets.RichTextRun{{Text: d.title(), Font: &spreadsheets.Font{Size: 14, Color: bodyText, Family: "Calibri"}}}},
		Legend:     spreadsheets.ChartLegend{Position: "none", Font: &small},
		XAxis:      spreadsheets.ChartAxis{Font: small, TickLabelPosition: spreadsheets.ChartTickLabelLow}, // clear of the losses
		YAxis:      spreadsheets.ChartAxis{Font: small, MajorGridLines: true, NumFmt: d.alongAxis(columns)},
		Border:     spreadsheets.LineOptions{Type: spreadsheets.LineSolid, Fill: solid(frameLine), Width: 0.75},
		VaryColors: &vary,
		GapWidth:   &gap,
		// a cell still empty is no zero
		ShowBlanksAs: "gap",
	}
	switch {
	case d.c.round():
		chart.Legend.Position = "right"
		chart.HoleSize = 60
		chart.PlotArea = spreadsheets.ChartPlotArea{ShowPercent: true, NumFmt: spreadsheets.ChartNumFmt{CustomNumFmt: "0%"}}
	case drawn > 1:
		chart.Legend.Position = "bottom"
	}
	if code := d.code(labels); kindOf(code) == date && !across {
		chart.XAxis.NumFmt = spreadsheets.ChartNumFmt{CustomNumFmt: code, SourceLinked: true}
	}
	switch d.c.Type {
	case "bar": // the first name above, as in the table, and the amounts below
		chart.XAxis.ReverseOrder = true
		chart.YAxis.TickLabelPosition = spreadsheets.ChartTickLabelHigh
	case "scatter": // nothing else says which measure is which
		chart.XAxis.NumFmt = d.alongAxis([]int{labels})
		chart.XAxis.Title, chart.YAxis.Title = axisTitle(d.head(labels), small), axisTitle(d.head(first), small)
	}
	return chart
}

func axisTitle(s string, font spreadsheets.Font) spreadsheets.ChartTitle {
	return spreadsheets.ChartTitle{Paragraph: []spreadsheets.RichTextRun{{Text: s, Font: &font}}}
}

func (d drawing) head(col int) string { return d.g.names[col-d.g.left] }

var pointZeros = regexp.MustCompile(`\.0+`)

// alongAxis is how the amounts of some columns are written along an axis: as in
// their cells, with no decimals when they go far enough to need none.
func (d drawing) alongAxis(columns []int) spreadsheets.ChartNumFmt {
	code := d.code(columns[0])
	enough := 10.0
	if kindOf(code) == percent {
		enough = 0.1
	}
	if kind := kindOf(code); (kind == number || kind == percent) && alongs(d.reach(columns)) >= enough {
		return spreadsheets.ChartNumFmt{CustomNumFmt: pointZeros.ReplaceAllString(code, "")}
	}
	if code == "" {
		code = "General"
	}
	return spreadsheets.ChartNumFmt{CustomNumFmt: code, SourceLinked: true}
}

// alongs is how much an axis goes along, from the lowest amount to the highest:
// it begins at zero, unless they are all far from it and near each other.
func alongs(low, high float64) float64 {
	if far := max(math.Abs(low), math.Abs(high)); low*high > 0 && high-low < far/6 {
		return high - low
	}
	return max(high, 0) - min(low, 0)
}

// reach are the lowest and the highest amount of some columns, in some of their
// rows: the results of the formulas are worked out for it.
func (d drawing) reach(columns []int) (low, high float64) {
	some := false
	for _, col := range columns {
		for row := d.g.head + 1; row <= d.g.last; row += 1 + (d.g.last-d.g.head)/maxTried {
			v, err := d.f.CalcCellValue(d.sheet, cellAt(col, row), spreadsheets.Options{RawCellValue: true})
			n, e := strconv.ParseFloat(v, 64)
			if err != nil || e != nil {
				continue
			}
			if !some {
				low, high, some = n, n, true
			}
			low, high = min(low, n), max(high, n)
		}
	}
	return low, high
}

func (d drawing) title() string {
	if s := strings.TrimSpace(d.c.Title); s != "" {
		return s
	}
	return strings.Join(d.c.Values, ", ")
}

// size gives many names the room to be read.
func (d drawing) size(names int) (wide, high uint) {
	more := perName * max(0, names-manyNames)
	switch d.c.Type {
	case "bar":
		return chartWidth, uint(min(maxChart, chartHeight+more))
	case "column", "line", "area":
		return uint(min(maxChart, chartWidth+more)), chartHeight
	}
	return chartWidth, chartHeight
}

func (d drawing) series(i int, name string, along, values area) spreadsheets.ChartSeries {
	color := solid(d.color(i))
	s := spreadsheets.ChartSeries{
		Name:       name,
		Categories: d.ref(along),
		Values:     d.ref(values),
		Fill:       color,
	}
	switch d.c.Type {
	case "line":
		s.Line = spreadsheets.LineOptions{Width: 2.25}
		s.Marker = spreadsheets.ChartMarker{Symbol: "circle", Size: 5, Fill: color, Border: spreadsheets.LineOptions{Type: spreadsheets.LineNone}}
	case "scatter":
		s.Marker = spreadsheets.ChartMarker{Symbol: "circle", Size: 8, Fill: color, Border: spreadsheets.LineOptions{Type: spreadsheets.LineNone}}
	case "pie":
		s.DataLabelPosition = spreadsheets.ChartDataLabelsPositionOutsideEnd
		s.DataLabel.Font = spreadsheets.Font{Size: 10, Color: headText, Family: "Calibri"}
	case "doughnut": // over the colors, whatever they are
		s.DataLabel.Font = spreadsheets.Font{Size: 10, Color: bodyText, Family: "Calibri"}
		s.DataLabel.Fill = solid("#FFFFFF")
	}
	return s
}

func (d drawing) color(i int) string {
	if i < len(d.c.Colors) {
		return d.c.Colors[i]
	}
	return lighter(chartColors[i%len(chartColors)], i/len(chartColors))
}

// lighter is a color with as much white in it as the rounds before: past the
// colors there are, each part of a pie is still told from the others.
func lighter(color string, rounds int) string {
	rgb, _ := strconv.ParseUint(color[1:], 16, 32)
	out := "#"
	for _, shift := range []int{16, 8, 0} {
		c := float64(rgb >> shift & 0xFF)
		out += fmt.Sprintf("%02X", int(255-(255-c)*math.Pow(0.55, float64(rounds))))
	}
	return out
}

// parts are the colors of a pie, one for each row.
func (d drawing) parts() (out []spreadsheets.ChartDataPoint) {
	for i := range d.g.last - d.g.head {
		out = append(out, spreadsheets.ChartDataPoint{Index: i, Fill: solid(d.color(i))})
	}
	return out
}

func solid(color string) spreadsheets.Fill {
	return spreadsheets.Fill{Type: "pattern", Pattern: 1, Color: []string{color}}
}

// ref is how a chart names some cells: from one to another even for one alone,
// that the rows added after it may be taken in.
func (d drawing) ref(a area) string {
	last, _ := spreadsheets.CoordinatesToCellName(a.c2, a.r2, true)
	return d.cell(a.c1, a.r1) + ":" + last
}

func (d drawing) cell(col, row int) string {
	at, _ := spreadsheets.CoordinatesToCellName(col, row, true)
	return "'" + strings.ReplaceAll(d.sheet, "'", "''") + "'!" + at
}

// beside is where a new chart of the table goes: at the right of all the sheet
// has in its cells, below the charts and the pictures already there.
func (d drawing) beside(wide int) (string, error) {
	col, row := wide+2, d.g.head+1
	if col+chartWidth/rowPixels > spreadsheets.MaxColumns {
		return "", bad("There is no room for a chart at the right of sheet ", d.sheet, ": something is written in its last columns. Take it away first, or put the chart's table in a new sheet.")
	}
	drawn, err := d.f.GetDrawn(d.sheet)
	if err != nil {
		return "", err
	}
	for _, o := range drawn {
		_, _, right, end, err := corners(o)
		if err != nil {
			return "", err
		}
		if right >= col {
			row = max(row, end+1+chartGap)
		}
	}
	if row+chartHeight/rowPixels > spreadsheets.TotalRows {
		return "", bad("There is no room for another chart below the ones in sheet ", d.sheet, ".")
	}
	return cellAt(col, row), nil
}

// corners are the cells a thing drawn goes over; one with no last cell is
// taken to be as large as a chart.
func corners(o spreadsheets.Drawn) (left, top, right, end int, err error) {
	if left, top, err = spreadsheets.CellNameToCoordinates(o.From); err != nil {
		return
	}
	right, end = left+chartWidth/rowPixels/4, top+chartHeight/rowPixels
	if o.To != "" {
		right, end, err = spreadsheets.CellNameToCoordinates(o.To)
	}
	return
}

// charts draws the charts of a new table.
func (w *tableWriter) charts(last int) error {
	if len(w.t.Charts) > maxCharts {
		return bad("At most ", strconv.Itoa(maxCharts), " charts in a sheet.")
	}
	g := grid{head: 1, last: last, left: 1, right: len(w.t.Columns)}
	for _, c := range w.t.Columns {
		g.names = append(g.names, c.Name)
	}
	for i, c := range w.t.Charts {
		d := drawing{f: w.f, sheet: w.t.Name, g: g, c: c}
		at, err := d.beside(g.right)
		if err == nil {
			err = d.draw(at)
		}
		if err != nil {
			return bad("Chart ", strconv.Itoa(i+1), " of sheet ", w.t.Name, ": ", message(err))
		}
	}
	return nil
}

func (e *editor) addChart(c Change) error {
	if c.Chart == nil {
		return bad("add_chart needs chart, with its type, its title and its values.")
	}
	there, err := e.chartsAt(c.Sheet)
	if err != nil {
		return err
	}
	if len(there) >= maxCharts {
		return bad("At most ", strconv.Itoa(maxCharts), " charts in a sheet.")
	}
	g, err := e.table(c.Sheet, c.Cell)
	if err != nil {
		return err
	}
	wide, err := e.wide(c.Sheet)
	if err != nil {
		return err
	}
	d := drawing{f: e.f, sheet: c.Sheet, g: g, c: *c.Chart}
	at, err := d.beside(max(wide, g.right))
	if err != nil {
		return err
	}
	if err := d.draw(at); err != nil {
		return err
	}
	e.notes = append(e.notes, "The chart is at "+at+" of sheet "+c.Sheet+".")
	return nil
}

// wide is the last column of the sheet with something in it.
func (e *editor) wide(name string) (int, error) {
	rows, err := e.f.GetRows(name)
	wide := 0
	for _, r := range rows {
		wide = max(wide, len(r))
	}
	return wide, err
}

// chartsAt are the first cells of the charts of a sheet.
func (e *editor) chartsAt(sheet string) (at []string, err error) {
	all, err := e.f.GetDrawn(sheet)
	for _, d := range all {
		if d.Chart != "" {
			at = append(at, d.From)
		}
	}
	return at, err
}

// deleteChart takes out the chart whose first corner is at the cell, or the
// sheet's only one.
func (e *editor) deleteChart(c Change) error {
	at, err := e.chartsAt(c.Sheet)
	if err != nil {
		return err
	}
	cell, err := whichChart(at, c)
	if err != nil {
		return err
	}
	err = e.f.DeleteChart(c.Sheet, cell)
	e.forget()
	return err
}

// whichChart is the cell of the chart c is about, of those there are.
func whichChart(at []string, c Change) (string, error) {
	cell := strings.ToUpper(strings.TrimSpace(c.Cell))
	if cell == "" && len(at) == 1 {
		cell = at[0]
	}
	first := slices.Index(at, cell)
	switch {
	case len(at) == 0:
		return "", bad("There are no charts in ", c.Sheet, " that can be taken out by themselves.")
	case first < 0:
		return "", bad("Say in cell which chart of ", c.Sheet, ", by its first corner: ", firstOf(at, maxNamed), ".")
	case slices.Contains(at[first+1:], cell):
		return "", bad("More than one chart of ", c.Sheet, " begins at ", cell, ", one over the other: all would go. Ask the user to move apart the ones to keep.")
	}
	return cell, nil
}

// underDrawn: a chart or a picture is over those cells.
func (e *editor) underDrawn(name string, a area) (bool, error) {
	all, err := e.f.GetDrawn(name)
	if err != nil {
		return false, err
	}
	for _, d := range all {
		left, top, right, end, err := corners(d)
		if err != nil {
			return false, err
		}
		if left <= a.c2 && right >= a.c1 && top <= a.r2 && end >= a.r1 {
			return true, nil
		}
	}
	return false, nil
}

// aChart is one of the charts of a workbook: the part of the file it is in, that
// stays the same when it moves, its title, the cells it shows, and the sheet and
// the cells it is over, none for one in a group or in a sheet of its own.
type aChart struct {
	part, title, sheet, at string
	over                   area
	ranges                 []string
}

func (c aChart) String() string {
	place := ""
	if c.sheet != "" {
		place = c.sheet + "!" + c.at
	}
	return aboutChart(c.title, place) + strings.Join(c.ranges, ", ")
}

// name says which chart it is.
func (c aChart) name() string {
	if c.sheet == "" {
		return strings.TrimSuffix(aboutChart(c.title, "a place of its own"), ": ")
	}
	return strings.TrimSuffix(aboutChart(c.title, c.sheet+"!"+c.at), ": ")
}

func chartsOf(f *spreadsheets.File) []aChart {
	places := map[string]aChart{}
	for _, name := range f.GetSheetList() {
		all, err := f.GetDrawn(name)
		if err != nil {
			continue // a sheet that is a chart
		}
		for _, d := range all {
			c := aChart{sheet: name, at: d.From}
			c.over.c1, c.over.r1, c.over.c2, c.over.r2, _ = corners(d)
			places[d.Chart] = c
		}
	}
	delete(places, "")
	var out []aChart
	f.Pkg.Range(func(k, v any) bool {
		path, _ := k.(string)
		content, ok := v.([]byte)
		if !ok || !strings.HasPrefix(path, "xl/charts/chart") || !strings.HasSuffix(path, ".xml") {
			return true
		}
		c := places[path]
		c.part, c.title, c.ranges = path, titleOf(content), shownBy(content)
		if len(c.ranges) > 0 {
			out = append(out, c)
		}
		return true
	})
	slices.SortFunc(out, func(a, b aChart) int { return strings.Compare(a.String(), b.String()) })
	return out
}

func charts(f *spreadsheets.File) []string {
	var out []string
	for _, c := range chartsOf(f) {
		out = append(out, c.String())
	}
	return out
}

// shows: some of the cells it shows are in the area of the sheet.
func (c aChart) shows(sheet string, a area) bool {
	return slices.ContainsFunc(c.ranges, func(r string) bool {
		i := strings.LastIndex(r, "!")
		if i < 0 || !strings.EqualFold(unquoted(r[:i]), sheet) {
			return false
		}
		o, err := areaOf(r[i+1:])
		return err == nil && a.c1 <= o.c2 && o.c1 <= a.c2 && a.r1 <= o.r2 && o.r1 <= a.r2
	})
}

// leftOut finds the charts of a table that do not show what was added to it.
func (e *editor) leftOut(sheet string, g grid, added area) {
	if added.c1 > g.left && !(drawing{f: e.f, sheet: sheet, g: g}).hasNumbers(added.c1) {
		return // a column of words
	}
	for _, c := range chartsOf(e.f) {
		if c.shows(sheet, area{g.left, g.head, max(g.right, added.c2), max(g.last, added.r2)}) && !c.shows(sheet, added) {
			e.behind = append(e.behind, c.part)
		}
	}
}

// forget leaves out the charts that are no more: another may take their part.
func (e *editor) forget() {
	e.behind = slices.DeleteFunc(e.behind, func(part string) bool {
		_, there := e.f.Pkg.Load(part)
		return !there
	})
}

// state is what the charts of a workbook were before the changes.
type state struct {
	lost    map[string]bool    // the parts of those with cells that are no more
	crossed map[[2]string]bool // those one over the other
}

func stateOf(all []aChart) state {
	s := state{map[string]bool{}, map[[2]string]bool{}}
	for i, c := range all {
		s.lost[c.part] = c.isLost()
		for _, o := range all[i+1:] {
			s.crossed[pairOf(c, o)] = c.crosses(o)
		}
	}
	return s
}

func pairOf(a, b aChart) [2]string { return [2]string{min(a.part, b.part), max(a.part, b.part)} }

// isLost: some of the cells it showed are no more.
func (c aChart) isLost() bool {
	return slices.ContainsFunc(c.ranges, func(r string) bool { return strings.Contains(r, "#REF!") })
}

func (c aChart) crosses(o aChart) bool {
	return c.sheet != "" && c.sheet == o.sheet && c.over.c1 < o.over.c2 && o.over.c1 < c.over.c2 && c.over.r1 < o.over.r2 && o.over.r1 < c.over.r2
}

// saysCharts says what the changes did to the charts that were there, by where
// they are now.
func (e *editor) saysCharts(was state) {
	var behind, lost, over []aChart
	all := chartsOf(e.f)
	for i, c := range all {
		if slices.Contains(e.behind, c.part) {
			behind = append(behind, c)
		}
		if c.isLost() && !was.lost[c.part] {
			lost = append(lost, c)
		}
		if slices.ContainsFunc(all[:i], func(o aChart) bool { return c.crosses(o) && !was.crossed[pairOf(c, o)] }) {
			over = append(over, c)
		}
	}
	e.sayOf(behind, "Charts of the table that do not show what was added", "If they are to, take each out and add it again.")
	e.sayOf(lost, "Charts that showed cells taken out, and are now broken", "Take each out with delete_chart, and add it again as it is to be.")
	e.sayOf(over, "Charts that are now over another", "Take each out with delete_chart and add it again: it goes in a free place.")
}

// sayOf says something of some charts, and what to do with those that can be
// taken out.
func (e *editor) sayOf(charts []aChart, what, todo string) {
	var ours, others []string
	for _, c := range charts {
		if c.sheet == "" {
			others = append(others, c.name())
		} else {
			ours = append(ours, c.name())
		}
	}
	if len(ours) > 0 {
		e.notes = append(e.notes, what+": "+firstOf(ours, maxNamed)+". "+todo)
	}
	if len(others) > 0 {
		e.notes = append(e.notes, what+", and can be changed in Excel alone: "+firstOf(others, maxNamed)+".")
	}
}

func aboutChart(title, place string) string {
	about := strings.TrimSpace(title)
	if place != "" {
		about = strings.TrimSpace(about + " at " + place)
	}
	if about == "" {
		return ""
	}
	return about + ": "
}

var (
	chartRange = regexp.MustCompile(`<(?:\w+:)?f(?:\s[^<>]*)?>([^<]+)</`)
	chartOpen  = regexp.MustCompile(`<(?:\w+:)?chart(?:\s[^<>]*)?>`)
	plotOpen   = regexp.MustCompile(`<(?:\w+:)?plotArea[\s>]`)
	chartTitle = regexp.MustCompile(`(?s)<(?:\w+:)?title(?:\s[^<>]*)?>(.*?)</(?:\w+:)?title>`)
	titleText  = regexp.MustCompile(`<(?:\w+:)?t(?:\s[^<>]*)?>([^<]+)</`)
)

// titleOf is the chart's title, in quotes; "" for none written in it.
func titleOf(chart []byte) string {
	open := chartOpen.FindIndex(chart)
	if open == nil {
		return ""
	}
	head := chart[open[1]:]
	if plot := plotOpen.FindIndex(head); plot != nil {
		head = head[:plot[0]]
	}
	m := chartTitle.FindSubmatch(head)
	if m == nil {
		return ""
	}
	said := ""
	for _, t := range titleText.FindAllSubmatch(m[1], maxPartsSaid) {
		said += html.UnescapeString(string(t[1]))
	}
	if said == "" {
		return ""
	}
	return strconv.Quote(short(said))
}

func shownBy(chart []byte) (ranges []string) {
	for _, m := range chartRange.FindAllSubmatch(chart, maxPartsSaid) {
		if r := html.UnescapeString(string(m[1])); !slices.Contains(ranges, r) {
			ranges = append(ranges, r)
		}
	}
	return ranges
}
