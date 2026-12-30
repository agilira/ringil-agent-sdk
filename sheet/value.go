// value.go: what goes in a cell, and how it is shown
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sheet

import (
	"encoding/json"
	stderrors "errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

type valueKind int

const (
	empty valueKind = iota
	text
	number
	logical
	formula
	date
	percent
)

// value is what a cell is to hold.
type value struct {
	kind valueKind
	text string // of a text, a number as written, a formula with its =
	yes  bool
}

// Cell is a value as the model writes it, nil for null.
type Cell = *json.RawMessage

func readValue(raw Cell) (value, error) {
	if raw == nil {
		return value{}, nil
	}
	s := strings.TrimSpace(string(*raw))
	switch s {
	case "", "null":
		return value{}, nil
	case "true", "false":
		return value{kind: logical, yes: s == "true"}, nil
	}
	switch s[0] {
	case '"':
		return readText(*raw)
	case '{', '[':
		return value{}, bad("a value is text, a number, true, false, null, or a formula that begins with =.")
	}
	return value{kind: number, text: s}, nil
}

func readText(raw json.RawMessage) (value, error) {
	var t string
	if err := json.Unmarshal(raw, &t); err != nil {
		return value{}, bad("the text cannot be read.")
	}
	if len(t) > 1 && t[0] == '=' {
		return value{kind: formula, text: t}, nil
	}
	return value{kind: text, text: t}, nil
}

// width is how many letters the value takes; a formula's are not known.
func (v value) width() int {
	switch v.kind {
	case text:
		return widest(v.text)
	case number:
		return len(v.text) + 4 // the separators and the currency
	case formula:
		return 9
	}
	return 0
}

var (
	quoted   = regexp.MustCompile(`"[^"]*"|\\.|\[[^\]]*\]|_.`)
	isoDay   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}([ T]\d{2}:\d{2}(:\d{2})?)?$`)
	anHour   = regexp.MustCompile(`^(\d{1,4}):([0-5]\d)(?::([0-5]\d))?$`)
	aShare   = regexp.MustCompile(`^[+-]?\d+(\.\d+)?%$`)
	twoWays  = regexp.MustCompile(`^[+-]?[1-9]\d{0,2}\.\d{3}$`) // 1.234: in Italy, more than a thousand
	aNumber  = regexp.MustCompile(`^[+-]?\d+(\.\d+)?%?$`)
	digits   = regexp.MustCompile(`\d`)
	theWords = regexp.MustCompile(`\pL{2,}`)
	// anAmount is money written as people do: 1.200,50, € 300, 1200 euro.
	anAmount = regexp.MustCompile(`(?i)^(?:(?:€|\$|£|euro?|usd|gbp|chf)\s*)?[+-]?\d[\d.,']*(?:\s*(?:€|\$|£|euro?s?|usd|gbp|chf|dollar[si]?))?$`)
)

// kindOf is what a format is of: text, a date, a number; empty when it says
// none.
func kindOf(code string) valueKind {
	if code == "@" {
		return text
	}
	bare := strings.ToLower(quoted.ReplaceAllString(code, ""))
	switch {
	case bare == "" || bare == "general":
		return empty
	case strings.ContainsAny(bare, "ymdhs"):
		return date
	case strings.Contains(bare, "%"):
		return percent
	}
	return number
}

// setValue writes v in a cell shown as code. A number or a date written as
// text would be left out of every sum, unsaid: it is made one, or refused.
func setValue(f *spreadsheets.File, sheet, cell string, v value, code string, chk *formulaCheck) error {
	switch v.kind {
	case empty:
		return nil
	case logical:
		return f.SetCellBool(sheet, cell, v.yes)
	case number:
		return setNumber(f, sheet, cell, v.text, kindOf(code))
	case formula:
		return setFormula(f, sheet, cell, v.text, chk)
	}
	return setText(f, sheet, cell, v.text, code)
}

// maxText is how long a text Excel keeps in a cell, in UTF-16 units.
const maxText = 32767

func tooLong(s string) bool {
	return len(s) > maxText && len(utf16.Encode([]rune(s))) > maxText
}

func setText(f *spreadsheets.File, sheet, cell, written, code string) error {
	t, as := strings.TrimSpace(written), kindOf(code)
	switch {
	case tooLong(written):
		return bad("the text is longer than the 32,767 letters a cell holds: put it in more cells.")
	case as == text:
		return f.SetCellStr(sheet, cell, written)
	case isoDay.MatchString(t):
		return setDay(f, sheet, cell, t, as)
	case as == empty && aShare.MatchString(t):
		return setShare(f, sheet, cell, t)
	case as == empty || inWords(t):
		return f.SetCellStr(sheet, cell, written)
	case as == date:
		return setHour(f, sheet, cell, t, code)
	}
	return setAmount(f, sheet, cell, t, as)
}

// inWords: the text is not a number or a day badly written.
func inWords(t string) bool {
	return !digits.MatchString(t) || theWords.MatchString(t) && !anAmount.MatchString(t)
}

// setAmount writes a number given as a text, when it can be read in one way.
func setAmount(f *spreadsheets.File, sheet, cell, t string, as valueKind) error {
	if !aNumber.MatchString(t) || twoWays.MatchString(t) {
		return bad(strconv.Quote(t), " can be read in more than one way: write it as a JSON number, such as 1234.5. If the column holds words too, such as 3-4 or 10+, leave its format out.")
	}
	if share, ok := strings.CutSuffix(t, "%"); ok {
		return setNumber(f, sheet, cell, share+"e-2", number)
	}
	return setNumber(f, sheet, cell, t, as)
}

// setShare writes "10%" where no format is, as a percentage.
func setShare(f *spreadsheets.File, sheet, cell, written string) error {
	if err := setNumber(f, sheet, cell, strings.TrimSuffix(written, "%")+"e-2", number); err != nil {
		return err
	}
	return dress(f, sheet, cell, formatCode("percent"))
}

// dress gives a cell a number format, the rest of its look as it is.
func dress(f *spreadsheets.File, sheet, cell, code string) error {
	id, err := f.GetCellStyle(sheet, cell)
	if err != nil {
		return err
	}
	s, err := f.GetStyle(id)
	if err != nil {
		return err
	}
	showAs(s, code)
	if id, err = f.NewStyle(s); err != nil {
		return err
	}
	return f.SetCellStyle(sheet, cell, cell, id)
}

// setDay writes a day, with its hour or not; the format the cell has for
// days stays.
func setDay(f *spreadsheets.File, sheet, cell, written string, as valueKind) error {
	day, err := dayOf(written)
	if err != nil {
		return bad(strconv.Quote(written), " is not a date there is.")
	}
	had, err := f.GetCellStyle(sheet, cell)
	if err != nil {
		return err
	}
	if err := f.SetCellValue(sheet, cell, day); err != nil || as != date {
		return err
	}
	return f.SetCellStyle(sheet, cell, cell, had)
}

func dayOf(written string) (day time.Time, err error) {
	written = strings.Replace(written, "T", " ", 1)
	for _, layout := range []string{time.DateOnly, "2006-01-02 15:04", time.DateTime} {
		if day, err = time.Parse(layout, written); err == nil {
			return day, nil
		}
	}
	return day, err
}

// setHour writes an hour of no day: a part of one, or more than one where
// the format counts them.
func setHour(f *spreadsheets.File, sheet, cell, written, code string) error {
	seconds, ok := hourOf(written)
	switch {
	case !ok:
		return bad(strconv.Quote(written), " is not a day: write it as 2026-12-31, with the hour as 2026-12-31 18:30, an hour alone as 18:30.")
	case seconds >= 86400 && !strings.Contains(strings.ToLower(code), "[h"):
		return bad(strconv.Quote(written), " is not an hour of a day. For hours that go past 24, the format is [h]:mm.")
	}
	return f.SetCellValue(sheet, cell, float64(seconds)/86400)
}

// hourOf is an hour written as 8:30 or 38:30:15, in seconds.
func hourOf(written string) (seconds int, ok bool) {
	m := anHour.FindStringSubmatch(written)
	if m == nil {
		return 0, false
	}
	for _, part := range m[1:] {
		n, _ := strconv.Atoi(part) // no seconds are 0
		seconds = seconds*60 + n
	}
	return seconds, true
}

// digitsOf is how many a whole number has, with no zeros at its ends.
func digitsOf(written string) int {
	whole, _, _ := strings.Cut(strings.ToLower(written), "e")
	return len(strings.Trim(strings.TrimLeft(whole, "-"), "0"))
}

// maxDigits are those Excel keeps of a number.
const maxDigits = 15

func setNumber(f *spreadsheets.File, sheet, cell, written string, as valueKind) error {
	n, err := strconv.ParseFloat(written, 64)
	if err != nil {
		return bad(written, " is not a number Excel holds.")
	}
	if n == math.Trunc(n) && digitsOf(written) > maxDigits {
		return bad(written, " has more than the ", strconv.Itoa(maxDigits), " digits Excel keeps of a number. If it is a code, write it as text, in quotes.")
	}
	if err := fits(n, written, as); err != nil {
		return err
	}
	if as == empty && isLongCode(n) {
		if err := dress(f, sheet, cell, "0"); err != nil {
			return err
		}
	}
	return f.SetCellValue(sheet, cell, n)
}

// fits refuses a number that would be shown as something else.
func fits(n float64, written string, as valueKind) error {
	switch {
	case as == percent && math.Abs(n) > 1:
		return bad(written, " would be ", strconv.FormatFloat(n*100, 'f', -1, 64), "% there: write a percentage in quotes with its sign, such as \"3.75%\" or \"150%\".")
	case as == date && math.Abs(n) >= 1:
		return bad(written, " is not a day: write it as 2026-12-31. A year or a number goes in a column that is not of days.")
	}
	return nil
}

// isLongCode: Excel shows such a number with no format as 8E+12.
func isLongCode(n float64) bool { return n == math.Trunc(n) && math.Abs(n) >= 1e11 }

// newer are the functions that Excel keeps in the file with a mark before
// their name: without it, it shows #NAME?.
var newer = regexp.MustCompile(`(?i)\b(` + strings.Join([]string{
	"ACOT", "ACOTH", "AGGREGATE", "ARABIC", "BASE", `BETA\.DIST`, `BETA\.INV`, `BINOM\.DIST`, `BINOM\.DIST\.RANGE`, `BINOM\.INV`, "BITAND", "BITLSHIFT", "BITOR", "BITRSHIFT", "BITXOR",
	`CEILING\.MATH`, `CEILING\.PRECISE`, `CHISQ\.DIST`, `CHISQ\.DIST\.RT`, `CHISQ\.INV`, `CHISQ\.INV\.RT`, `CHISQ\.TEST`, "COMBINA", "CONCAT", `CONFIDENCE\.NORM`, `CONFIDENCE\.T`, "COT", "COTH",
	`COVARIANCE\.P`, `COVARIANCE\.S`, "CSC", "CSCH", "DAYS", "DECIMAL", "ENCODEURL", `ERF\.PRECISE`, `ERFC\.PRECISE`, `EXPON\.DIST`, `F\.DIST`, `F\.DIST\.RT`, `F\.INV`, `F\.INV\.RT`, `F\.TEST`,
	"FILTERXML", `FLOOR\.MATH`, `FLOOR\.PRECISE`, `FORECAST\.ETS`, `FORECAST\.LINEAR`, "FORMULATEXT", "GAMMA", `GAMMA\.DIST`, `GAMMA\.INV`, `GAMMALN\.PRECISE`, "GAUSS", `HYPGEOM\.DIST`, "IFNA", "IFS", "ISFORMULA", "ISOWEEKNUM",
	`LOGNORM\.DIST`, `LOGNORM\.INV`, "MAXIFS", "MINIFS", `MODE\.MULT`, `MODE\.SNGL`, "MUNIT", `NEGBINOM\.DIST`, `NORM\.DIST`, `NORM\.INV`, `NORM\.S\.DIST`, `NORM\.S\.INV`, "NUMBERVALUE",
	"PDURATION", `PERCENTILE\.EXC`, `PERCENTILE\.INC`, `PERCENTRANK\.EXC`, `PERCENTRANK\.INC`, "PERMUTATIONA", "PHI", `POISSON\.DIST`, `QUARTILE\.EXC`, `QUARTILE\.INC`, `RANK\.AVG`, `RANK\.EQ`, "RRI", "SEC", "SECH",
	"SHEET", "SHEETS", `SKEW\.P`, `STDEV\.P`, `STDEV\.S`, "SWITCH", `T\.DIST`, `T\.DIST\.2T`, `T\.DIST\.RT`, `T\.INV`, `T\.INV\.2T`, `T\.TEST`, "TEXTAFTER", "TEXTBEFORE", "TEXTJOIN",
	"UNICHAR", "UNICODE", `VAR\.P`, `VAR\.S`, `WEIBULL\.DIST`, "XLOOKUP", "XMATCH", "XOR", `Z\.TEST`,
}, "|") + `)\(`)

// arrays are the functions whose result fills more cells than one, or that
// name values of their own: Excel keeps them in other ways, and would show
// one value, or an error.
var arrays = regexp.MustCompile(`(?i)\b(FILTER|SORT|SORTBY|UNIQUE|SEQUENCE|RANDARRAY|TEXTSPLIT|HSTACK|VSTACK|TOCOL|TOROW|TAKE|DROP|CHOOSECOLS|CHOOSEROWS|WRAPCOLS|WRAPROWS|EXPAND|MAKEARRAY|MAP|SCAN|BYROW|BYCOL|TRANSPOSE|LET|LAMBDA|REDUCE)\(`)

// checkWritten refuses a formula written in a way Excel does not keep.
func checkWritten(written string) error {
	body := strings.TrimPrefix(written, "=")
	outside := outsideText(body)
	if strings.Contains(outside, ";") && !strings.Contains(outside, "{") {
		return bad("the formula ", written, " has ; between its arguments: write it with commas, a point for decimals and the functions' English names. Excel shows it in the user's language.")
	}
	if strings.Count(outside, "(") != strings.Count(outside, ")") || strings.Count(body, `"`)%2 != 0 {
		return bad("the formula ", written, " has a parenthesis or a quotation mark that is not closed.")
	}
	if word := wordInBraces(outside); word != "" {
		return bad("the formula ", written, " has ", word, ": words in braces are for the formulas of a new sheet and of add_column. Write the cell, such as D8.")
	}
	if m := localNames.FindStringSubmatch(outside); m != nil {
		return bad("the formula ", written, " has ", strings.ToUpper(m[1]), ", which is not an English name: write SUM, IF, VLOOKUP, AVERAGE. Excel shows it in the user's language.")
	}
	if arrays.MatchString(outside) {
		return bad("the formula ", written, " uses a function this tool does not write (LET, LAMBDA, or one that fills more than one cell). Write a formula for each cell, with functions such as SUMIFS, COUNTIFS, INDEX, MATCH, LARGE, or write the values.")
	}
	return inOneLanguage(written)
}

// setFormula writes a formula as the file keeps it.
func setFormula(f *spreadsheets.File, sheet, cell, written string, chk *formulaCheck) error {
	if err := checkWritten(written); err != nil {
		return err
	}
	body := strings.TrimPrefix(written, "=")
	m := marked(body)
	if err := chk.check(m); err != nil {
		return bad("the formula ", written, message(err))
	}
	return f.SetCellFormula(sheet, cell, m)
}

// localNames are the functions' Italian names that are none in English.
var localNames = regexp.MustCompile(`(?i)(?:^|[^\w.])(SOMMA|SE|MEDIA|CONTA\.SE|CONTA\.PIÙ\.SE|CONTA\.NUMERI|CONTA\.VALORI|SOMMA\.SE|SOMMA\.PIÙ\.SE|MEDIA\.SE|CERCA\.VERT|CERCA\.ORIZZ|CERCA\.X|SE\.ERRORE|ARROTONDA|OGGI|DATA|MAIUSC|MINUSC|RATA|LUNGHEZZA|SCARTO|DESTRA|SINISTRA|NON|O|E|ADESSO|CONCATENA|TESTO|INDICE|CONFRONTA|GIORNO|MESE|ANNO|MATR\.SOMMA\.PRODOTTO)\(`)

// notKnown is what the engine says of a function it has not.
var notKnown = regexp.MustCompile(`not support (\S+) function`)

// formulaCheck reuses a single empty workbook and caches results across all
// formulas validated during one Make or Edit call.
type formulaCheck struct {
	f    *spreadsheets.File
	seen map[string]error
}

func newFormulaCheck() *formulaCheck {
	return &formulaCheck{seen: map[string]error{}}
}

func (c *formulaCheck) close() {
	if c != nil && c.f != nil {
		_ = c.f.Close()
	}
}

func (c *formulaCheck) check(body string) error {
	if c == nil {
		return broken(body)
	}
	if err, ok := c.seen[body]; ok {
		return err
	}
	if c.f == nil {
		c.f = spreadsheets.NewFile()
	}
	err := checkFormulaIn(c.f, body)
	c.seen[body] = err
	return err
}

// broken says what no program can read in the formula, or what is not worked
// out here. It is tried in a workbook with nothing in it.
func broken(body string) error {
	f := spreadsheets.NewFile()
	defer func() { _ = f.Close() }()
	return checkFormulaIn(f, body)
}

func checkFormulaIn(f *spreadsheets.File, body string) error {
	err := f.SetCellFormula("Sheet1", "A1", body)
	if err == nil {
		_, err = f.CalcCellValue("Sheet1", "A1")
		if err == nil {
			return nil
		}
		if m := notKnown.FindStringSubmatch(err.Error()); m != nil {
			return bad(" has ", m[1], ", which is not a function known here: write the English name, such as SUM, MAX, VLOOKUP, or use other functions.")
		}
		if !stderrors.Is(err, spreadsheets.ErrInvalidFormula) {
			return nil
		}
	}
	return bad(" is not written as Excel wants it: look at its operators and its commas.")
}

var formulaPrefixes = strings.NewReplacer("_xlfn.", "", "_xlws.", "")

// marked is a formula with the marks of the newer functions.
func marked(body string) string {
	parts := strings.Split(body, `"`)
	for i := 0; i < len(parts); i += 2 { // the texts are the odd ones
		parts[i] = newer.ReplaceAllString(formulaPrefixes.Replace(parts[i]), "_xlfn.${1}(")
	}
	return strings.Join(parts, `"`)
}

// outsideText is a formula without its texts.
func outsideText(body string) string {
	var b strings.Builder
	for i, part := range strings.Split(body, `"`) {
		if i%2 == 0 {
			b.WriteString(part)
		}
	}
	return b.String()
}
