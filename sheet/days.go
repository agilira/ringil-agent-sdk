// days.go: whether a formula gives a day, an hour or a number
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"regexp"
	"slices"
	"strings"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

// timeKind is what a part of a formula gives, as far as days go.
type timeKind int

const (
	unsure timeKind = iota
	aCount          // a number, that moves a day
	aDay
	anHourOf // an hour, or some
)

var (
	refRow    = regexp.MustCompile(`^\$?([A-Za-z]{1,3})\$?(?:\{(?:row|first|last)[^{}]*\}|\d+)(?::.*)?$`)
	aLiteral  = regexp.MustCompile(`^\d+(\.\d+)?$`)
	wholeCall = regexp.MustCompile(`(?s)^([A-Za-z][A-Za-z.]*)\((.*)\)$`)
	dayCalls  = []string{"EDATE", "EOMONTH", "WORKDAY", "WORKDAY.INTL", "TODAY", "NOW", "DATE", "DATEVALUE"}
	// passOn are the functions that give one of their values.
	passOn = []string{"IF", "IFERROR", "IFNA", "MAX", "MIN"}
)

// dayFormat is the format of a formula that gives a day or an hour, that of
// the first column of its kind; "number" for the days between two.
func dayFormat(written string, columns []Column) string {
	d := &days{columns: columns}
	switch d.kind(strings.TrimPrefix(outsideText(written), "=")) {
	case aDay:
		if d.day == "" {
			return "date"
		}
		return d.day
	case anHourOf:
		return d.hour
	case aCount:
		if d.day != "" {
			return "number"
		}
	}
	return ""
}

type days struct {
	columns   []Column
	day, hour string // the formats of the first of each kind
}

func (d *days) kind(expr string) timeKind {
	expr = strings.TrimSpace(expr)
	terms, minus := splitTop(expr, "+-")
	if len(terms) > 1 {
		return d.sum(terms, minus)
	}
	if inner, ok := strings.CutPrefix(expr, "("); ok && strings.HasSuffix(inner, ")") {
		return d.kind(strings.TrimSuffix(inner, ")"))
	}
	if aLiteral.MatchString(expr) {
		return aCount
	}
	if m := refRow.FindStringSubmatch(expr); m != nil {
		return d.column(m[1])
	}
	if m := wholeCall.FindStringSubmatch(expr); m != nil {
		return d.call(strings.ToUpper(m[1]), m[2])
	}
	return unsure
}

// sum: a day moved by numbers is a day, from one to another is a number, and
// hours stay hours.
func (d *days) sum(terms []string, minus []bool) timeKind {
	of := map[timeKind]int{}
	n := 0
	for i, term := range terms {
		k := d.kind(term)
		of[k]++
		if k == aDay {
			n += map[bool]int{false: 1, true: -1}[minus[i]]
		}
	}
	switch {
	case of[unsure] > 0:
		return unsure
	case n == 1:
		return aDay
	case n != 0:
		return unsure
	case of[anHourOf] > 0:
		return anHourOf
	}
	return aCount
}

func (d *days) column(letters string) timeKind {
	col, err := spreadsheets.ColumnNameToNumber(strings.ToUpper(letters))
	if err != nil || col > len(d.columns) {
		return unsure
	}
	format := d.columns[col-1].Format
	code := formatCode(format)
	switch {
	case kindOf(code) == date && isHours(code):
		if d.hour == "" {
			d.hour = format
		}
		return anHourOf
	case kindOf(code) == date:
		if d.day == "" {
			d.day = format
		}
		return aDay
	case kindOf(code) == text:
		return unsure
	}
	return aCount
}

func (d *days) call(name, args string) timeKind {
	if name == "NOW" && d.day == "" {
		d.day = shortDayHour
	}
	if slices.Contains(dayCalls, name) {
		return aDay
	}
	if !slices.Contains(passOn, name) {
		return unsure
	}
	values, _ := splitTop(args, ",")
	if name == "IF" {
		values = values[1:]
	}
	out := unsure
	for _, v := range values {
		if k := d.kind(v); k == aDay || k == anHourOf {
			out = max(out, k)
		}
	}
	return out
}

// isHours: the format shows hours and no day.
func isHours(code string) bool {
	bare := strings.ToLower(quotedOnly.ReplaceAllString(code, ""))
	return strings.ContainsAny(bare, "hs") && !strings.ContainsAny(bare, "dy")
}

// splitTop cuts s at the marks that are in no parentheses; after says which
// parts come after a minus.
func splitTop(s, marks string) (parts []string, after []bool) {
	deep, from, minus := 0, 0, false
	for i, r := range s {
		switch {
		case strings.ContainsRune("({", r):
			deep++
		case strings.ContainsRune(")}", r):
			deep--
		case deep == 0 && strings.ContainsRune(marks, r):
			parts, after = append(parts, s[from:i]), append(after, minus)
			from, minus = i+1, r == '-'
		}
	}
	return append(parts, s[from:]), append(after, minus)
}
