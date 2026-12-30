// shown.go: how a column's numbers are shown when nobody said
//
// The one who asks may know nothing of Excel, and the model forgets: 1.5
// over 6 over 13.25 is no table to give to anyone (29/12, Antonio).
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"iter"
	"regexp"
	"slices"
	"strings"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

// shown gives the columns with no format the one their values ask for. A
// column's formula takes the money of those it is made from. No currency is
// made up, and a number that may be a year or a code stays as it is.
func (t Table) shown() []Column {
	out := slices.Clone(t.Columns)
	for i := range out { // formulas come after what they are made from
		if t.formulaOf(i) == "" {
			out[i].Format = t.figuresShown(i)
		}
	}
	for i := range out {
		if f := t.formulaOf(i); out[i].Format == "" && f != "" {
			if out[i].Format = madeFrom(f, out); out[i].Format == "" {
				out[i].Format = moneyIn(out[i].Name, nil)
			}
		}
	}
	return out
}

// formulaOf is the formula of the ith column, its own or its first row's.
func (t Table) formulaOf(i int) string {
	if t.Columns[i].Formula != "" {
		return t.Columns[i].Formula
	}
	if len(t.Rows) > 0 && len(t.Rows[0]) > i {
		if v, err := readValue(t.Rows[0][i]); err == nil && v.kind == formula {
			return v.text
		}
	}
	return ""
}

// figuresShown is the format of the ith column's numbers.
func (t Table) figuresShown(i int) string {
	values := make([]Cell, 0, len(t.Rows))
	for _, row := range t.Rows {
		if i < len(row) {
			values = append(values, row[i])
		}
	}
	said := timesShown(t.Columns[i].Format, values)
	if said == "" {
		said = moneyIn(t.Columns[i].Name, values)
	}
	return figuresShown(said, values, t.addedUp(i))
}

// timesShown is the format of values that are all days, or all hours; said,
// when they are others.
func timesShown(said string, values []Cell) string {
	if code := formatCode(said); said != "" && (kindOf(code) != date || !isHours(code)) {
		return said
	}
	if said == "" && areDays(values) {
		return "date"
	}
	return hoursShown(said, values)
}

// hoursShown is the format of values that are all hours, such as 8:30: left
// as texts a sum of them is 0. Those that go past the day are counted.
func hoursShown(said string, values []Cell) string {
	most := -1
	for v := range texts(values) {
		seconds, ok := hourOf(v)
		if !ok {
			return said
		}
		most = max(most, seconds)
	}
	switch {
	case most >= 86400 && !strings.Contains(said, "["):
		return "[h]:mm"
	case most >= 0 && said == "":
		return "h:mm"
	}
	return said
}

// areDays: all the values are days with no hour.
func areDays(values []Cell) bool {
	some := false
	for v := range texts(values) {
		if !isoDay.MatchString(v) || len(v) > len("2026-01-31") {
			return false
		}
		some = true
	}
	return some
}

// texts are the values there are, "" for one that is no text.
func texts(values []Cell) iter.Seq[string] {
	return func(yield func(string) bool) {
		for _, raw := range values {
			if raw == nil || string(*raw) == `""` {
				continue
			}
			v, err := readValue(raw)
			if err != nil || v.kind != text {
				v.text = ""
			}
			if !yield(strings.TrimSpace(v.text)) {
				return
			}
		}
	}
}

var heads = map[string]*regexp.Regexp{
	"euro": regexp.MustCompile(`(?i)€|\beuro?\b`), "dollar": regexp.MustCompile(`(?i)\$|\busd\b`), "pound": regexp.MustCompile(`(?i)£|\bgbp\b`),
}

// moneyIn is the money the head of a column of numbers says it holds, when
// it says one.
func moneyIn(head string, values []Cell) string {
	if _, shares, ok := decimalsOf(values, false); len(values) > 0 && (!ok || shares) || strings.Contains(head, "%") {
		return ""
	}
	found := ""
	for name, said := range heads {
		if said.MatchString(head) {
			if found != "" {
				return ""
			}
			found = name
		}
	}
	return found
}

// figuresShown is for a column of numbers alone: two decimals when some have
// one or two, thousands apart when they are added up. A format that would
// hide decimals there are, 1.5 kg as 2 or 3.75% as 3.8%, shows them.
func figuresShown(said string, values []Cell, added bool) string {
	most, shares, ok := decimalsOf(values, added || said != "")
	name := formatName(said)
	switch {
	case !ok:
		return said
	case name == "percent" || name == "" && shares:
		return shareWith(most - 2)
	case said != "":
		return withDecimals(name, said, most)
	}
	return plain(most, added)
}

// plain is the format of numbers of which nothing is said.
func plain(most int, added bool) string {
	switch {
	case most > 0 && most <= 2:
		return "decimal"
	case most == 0 && added:
		return "number"
	}
	return ""
}

func shareWith(decimals int) string {
	return []string{"0%", "0.0%", "0.00%"}[max(0, min(2, decimals))]
}

// withDecimals is a named format with room for as many decimals as there
// are, to four.
func withDecimals(name, said string, most int) string {
	code, named := formats[name]
	if !named || most > 4 {
		return said
	}
	switch {
	case name == "number" && most > 0:
		return "#,##0." + strings.Repeat("0", most)
	case strings.Contains(code, "0.00") && most > 2:
		return strings.Replace(code, "0.00", "0."+strings.Repeat("0", most), 1)
	}
	return said
}

// decimalsOf is how many the values have at most, those of the number a
// percentage is; shares, that they are all percentages. A number written as
// a text is one only when asNumbers. Not ok for no numbers, or for more.
func decimalsOf(values []Cell, asNumbers bool) (most int, shares, ok bool) {
	shares = true
	for _, raw := range values {
		if raw == nil {
			continue
		}
		v, err := readValue(raw)
		if err != nil {
			return 0, false, false
		}
		n, share, isOne := decimals(v, asNumbers)
		if !isOne {
			return 0, false, false
		}
		most, shares, ok = max(most, n), shares && share, true
	}
	return most, shares && ok, ok
}

func decimals(v value, asNumbers bool) (n int, share, ok bool) {
	t := strings.TrimSpace(v.text)
	share = v.kind == text && aShare.MatchString(t)
	switch {
	case share:
		_, after, _ := strings.Cut(strings.TrimSuffix(t, "%"), ".")
		return len(after) + 2, true, true
	case v.kind == text && !(asNumbers && plainNumber.MatchString(t)), v.kind != number && v.kind != text, strings.ContainsAny(t, "eE"):
		return 0, false, false
	}
	_, after, _ := strings.Cut(t, ".")
	return len(after), false, true
}

// plainNumber is one that is no code: 00123 is.
var plainNumber = regexp.MustCompile(`^[+-]?(0|[1-9]\d*)(\.\d+)?$`)

// addsColumn is a total that adds up: one that counts, or takes the last
// year, says nothing of how a number is shown.
var addsColumn = regexp.MustCompile(`(?i)^=\s*(SUM|SUBTOTAL)\(`)

// addedUp: a row of totals adds up the ith column.
func (t Table) addedUp(i int) bool {
	return slices.ContainsFunc(t.Totals, func(row []Cell) bool {
		if i >= len(row) {
			return false
		}
		v, err := readValue(row[i])
		return err == nil && v.kind == formula && addsColumn.MatchString(v.text)
	})
}

var (
	ofRow = regexp.MustCompile(`\$?\b([A-Za-z]{1,3})\$?(?:\{row\}|\d+)`)
	aCall = regexp.MustCompile(`([A-Za-z][A-Za-z0-9.]*)\(`)
	// asked is what an IF looks at, that is no part of its result.
	asked = regexp.MustCompile(`(?i)\bIF\([^,]*,`)
	whole = regexp.MustCompile(`(?i)\bROUND\([^()]*,\s*0\s*\)`)
	times = regexp.MustCompile(`\*\s*100\b|\b100\s*\*`)
	// figuresOf are the functions that give a figure like those they take.
	figuresOf = []string{"SUM", "ROUND", "IFERROR", "MAX", "MIN", "AVERAGE", "ABS"}
)

func notFigures(call []string) bool { return !slices.Contains(figuresOf, strings.ToUpper(call[1])) }

// madeFrom is the format of a formula made from other columns: the money in
// it, a share when it is a part over its whole, two decimals for a division,
// or theirs. One that may give something else, words or a flag, has none.
func madeFrom(written string, columns []Column) string {
	if day := dayFormat(written, columns); day != "" {
		return day
	}
	body := asked.ReplaceAllString(outsideText(written), "(")
	if strings.ContainsAny(body, "&!") || slices.ContainsFunc(aCall.FindAllStringSubmatch(body, -1), notFigures) {
		return ""
	}
	above, below, divided := strings.Cut(body, "/")
	over, okOver := partsOf(above, columns)
	under, okUnder := partsOf(below, columns)
	switch {
	case !okOver || !okUnder:
		return ""
	case whole.MatchString(body):
		return "number"
	case divided:
		return divide(over, under, times.MatchString(body))
	}
	return over.figure()
}

// divide is the format of a part over another; hundred, that it is times 100.
func divide(over, under parts, hundred bool) string {
	switch {
	case !hundred && over.shares(under):
		return "percent"
	case over.money != "" && under.money == "":
		return over.money
	}
	return "decimal"
}

// figure is the format of what is not divided.
func (p parts) figure() string {
	switch {
	case p.money != "":
		return p.money
	case p.decimals:
		return "decimal"
	case p.whole:
		return "number"
	}
	return ""
}

// parts are the columns in a part of a formula, and what they hold.
type parts struct {
	columns         []int
	money           string
	days            bool
	decimals, whole bool
}

// shares: one part is made of columns of the other, as a sale over all.
func (p parts) shares(o parts) bool {
	in := func(a, b []int) bool {
		return !slices.ContainsFunc(a, func(c int) bool { return !slices.Contains(b, c) })
	}
	return len(p.columns) > 0 && len(o.columns) > 0 && (in(p.columns, o.columns) || in(o.columns, p.columns))
}

// partsOf is not ok for a column that is not there, or is of days.
func partsOf(written string, columns []Column) (p parts, ok bool) {
	for _, m := range ofRow.FindAllStringSubmatch(written, -1) {
		col, err := spreadsheets.ColumnNameToNumber(strings.ToUpper(m[1]))
		if err != nil || col > len(columns) {
			return p, false
		}
		p.columns = append(p.columns, col)
		p.add(columns[col-1].Format)
	}
	return p, !p.days
}

func (p *parts) add(format string) {
	code := formatCode(format)
	switch {
	case kindOf(code) == date:
		p.days = true
	case strings.ContainsAny(code, "€$£"):
		p.money = format
	case kindOf(code) == percent || strings.Contains(code, "."):
		p.decimals = true
	case code != "":
		p.whole = true
	}
}
