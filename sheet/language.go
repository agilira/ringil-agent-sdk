// language.go: formulas that would work in one language alone
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	aText     = regexp.MustCompile(`"(?:[^"]|"")*"`)
	textCall  = regexp.MustCompile(`(?i)(?:^|[^\w.])TEXT\(`)
	dayCall   = regexp.MustCompile(`(?i)(?:^|[^\w.])DATEVALUE\(\s*~(\d+)~`)
	textAt    = regexp.MustCompile(`^\s*~(\d+)~`)
	inWordsOf = regexp.MustCompile(`(?i)[dy.,]`)
	plainDay  = regexp.MustCompile(`^"\d{4}-\d{2}-\d{2}"$`)
)

// textAtIndex returns texts[i] for a marker index, or "" when out of range.
func textAtIndex(texts []string, raw string) string {
	i, err := strconv.Atoi(raw)
	if err != nil || i < 0 || i >= len(texts) {
		return ""
	}
	return texts[i]
}

// inOneLanguage refuses the words Excel does not turn into the language of
// who opens the file: the year of TEXT(A1,"yyyy") is "aaaa" in Italian, its
// 0.00 is 0,00, and 02/11/2026 is one day or another.
func inOneLanguage(written string) error {
	var texts []string
	body := aText.ReplaceAllStringFunc(written, func(s string) string {
		texts = append(texts, s)
		return "~" + strconv.Itoa(len(texts)-1) + "~"
	})
	for _, at := range textCall.FindAllStringIndex(body, -1) {
		args, _ := splitTop(body[at[1]:], ",")
		if len(args) < 2 {
			continue
		}
		if m := textAt.FindStringSubmatch(args[1]); m != nil && inWordsOf.MatchString(textAtIndex(texts, m[1])) {
			return bad("the formula ", written, " has TEXT with ", textAtIndex(texts, m[1]), ", which works in one language alone. Leave the value as it is and give its cell or its column that format; inside words, use YEAR, MONTH, DAY and ROUND.")
		}
	}
	for _, m := range dayCall.FindAllStringSubmatch(body, -1) {
		if s := textAtIndex(texts, m[1]); s != "" && !plainDay.MatchString(s) {
			return bad("the formula ", written, " has the day ", strings.Trim(s, `"`), ", which is another one in another country: write DATE(2026,12,31).")
		}
	}
	return nil
}
