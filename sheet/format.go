// format.go: the names of the number formats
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

// Excel's own short day, and with its hour: each shows it in the order of
// its language, and no format written in the file is so. Here they go by
// these codes.
const (
	shortDay       = "dd/mm/yyyy"
	shortDayHour   = "dd/mm/yyyy hh:mm"
	shortDayID     = 14
	shortDayHourID = 22
)

// inFigures are the short days however they are written: 02/11 is read as
// another day in another country.
var inFigures = regexp.MustCompile(`(?i)^(?:d{1,2}[/.-]m{1,2}|m{1,2}[/.-]d{1,2})[/.-]y{2,4}( h{1,2}:mm)?$`)

// showAs gives a style the format of that code, "" for none.
func showAs(s *spreadsheets.Style, code string) {
	s.NumFmt, s.CustomNumFmt = 0, nil
	switch m := inFigures.FindStringSubmatch(code); {
	case m == nil && code != "":
		s.CustomNumFmt = &code
	case m != nil && m[1] == "":
		s.NumFmt = shortDayID
	case m != nil:
		s.NumFmt = shortDayHourID
	}
}

// codeOf is the format of a style as Excel writes it, "" for none.
func codeOf(s *spreadsheets.Style) string {
	if s.CustomNumFmt != nil {
		return *s.CustomNumFmt
	}
	return builtinCode(s.NumFmt)
}

var formats = map[string]string{
	"text": "@", "number": "#,##0", "decimal": "#,##0.00", "euro": `#,##0.00\ "€"`, "dollar": `"$"#,##0.00`,
	"pound": `"£"#,##0.00`, "percent": "0.0%", "date": shortDay,
}

// alsoNamed are other names a model gives them.
var alsoNamed = map[string]string{
	"eur": "euro", "euros": "euro", "€": "euro", "usd": "dollar", "dollars": "dollar", "$": "dollar", "gbp": "pound", "pounds": "pound", "£": "pound",
	"integer": "number", "int": "number", "float": "decimal", "percentage": "percent", "%": "percent", "string": "text",
	"time": "h:mm", "hour": "h:mm", "hours": "h:mm", "duration": "[h]:mm", "datetime": shortDayHour,
}

// otherMoney are the currencies written with their letters.
var otherMoney = []string{"CHF", "JPY", "CNY", "SEK", "NOK", "DKK", "PLN", "CAD", "AUD", "BRL", "INR", "RON", "CZK", "HUF"}

// formatName is the name of a format here, or the format as it is written.
func formatName(said string) string {
	said = strings.TrimSpace(said)
	low := strings.ToLower(said)
	if name, ok := alsoNamed[low]; ok {
		return name
	}
	if _, ok := formats[low]; ok {
		return low
	}
	return said
}

// formatCode is the number format named, or the one Excel writes so.
func formatCode(said string) string {
	name := formatName(said)
	if code, ok := formats[name]; ok {
		return code
	}
	if strings.EqualFold(name, "general") {
		return ""
	}
	if slices.Contains(otherMoney, strings.ToUpper(name)) {
		return `#,##0.00\ "` + strings.ToUpper(name) + `"`
	}
	return name
}

var (
	quotedOnly = regexp.MustCompile(`"[^"]*"|\\.|_.`)
	formatMark = regexp.MustCompile(`(?i)general|am/pm|a/p|e[+-]|y+|m+|d+|h+|s+`)
	aLetter    = regexp.MustCompile(`\pL`)
	aPlace     = regexp.MustCompile(`(?i)[0#?@ymdhs]|general`)
)

// checkFormat refuses a word that is no format: written as one, Excel shows
// its letters in place of the number.
func checkFormat(said string) error {
	code := formatCode(said)
	bare := quoted.ReplaceAllString(code, "")
	if code == "" || !aLetter.MatchString(formatMark.ReplaceAllString(bare, "")) && aPlace.MatchString(quotedOnly.ReplaceAllString(code, "")) {
		return nil
	}
	return bad("There is no format ", said, ": use text, number, decimal, euro, dollar, pound, percent, date, or an Excel number format such as 0.000, dd/mm/yyyy or #,##0.0 \"kg\".")
}
