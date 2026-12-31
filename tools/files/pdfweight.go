// pdfweight.go: how much a PDF is to weigh is the user's to say
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"cmp"
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/pdf"
)

// weightSaid finds how much a file weighs or is to, as people write it: a number
// and a unit, or a unit that is nothing else ("mio" and "go" are words too).
var weightSaid = regexp.MustCompile(`(?i)(?:(\d{1,3}/\d{1,3}|\d(?:[\d.,'’ \x{a0}\x{202f}]*\d)?)\s*(k|kio|ko|m|mio|mo|g|gio|go|bytes?|octets?|байт|` + units + `)|(?:^|[^\p{L}\p{N}])(` + units + `))(?:[^\p{L}]|$)`)

const units = `[kmg]i?b|[kmg]bytes?|megs?|(?:kilo|m[eé]ga|giga)(?:s|bytes?|octets?)?|[кмг]б|(?:кило|мега|гига)байт\p{L}*|兆`

// spelled are the numbers people write in letters before a unit.
var spelled = func() map[string]float64 {
	out := map[string]float64{}
	for n, words := range map[float64]string{
		0.5: "mezzo half demi medio medio halb halbes meio half halve", 2: "due two deux dos dois duas zwei twee", 3: "tre three trois tres três drei drie",
		4: "quattro four quatre cuatro quatro vier", 5: "cinque five cinq cinco fünf vijf", 6: "sei six seis sechs zes", 7: "sette seven sept siete sete sieben zeven",
		8: "otto eight huit ocho oito acht", 9: "nove nine neuf nueve neun negen", 10: "dieci ten dix diez dez zehn tien", 12: "dodici twelve douze doce doze zwölf twaalf",
		15: "quindici fifteen quinze quince fünfzehn vijftien", 20: "venti twenty vingt veinte vinte zwanzig twintig", 25: "venticinque", 30: "trenta thirty trente treinta trinta dreißig dertig",
		50: "cinquanta fifty cinquante cincuenta cinquenta fünfzig vijftig", 100: "cento hundred cent cien cem hundert honderd", 200: "duecento", 300: "trecento", 500: "cinquecento", 800: "ottocento", 1000: "mille thousand mil tausend duizend",
	} {
		for _, w := range strings.Fields(words) {
			out[w] = n
		}
	}
	return out
}()

// asLight is changes with a limit to what the PDF weighs only when it is the
// user's: one they said, or were offered for that PDF before in the chat. A
// model made up one, and gave them a PDF seen worse without asking (31/12).
// left says that one was not taken.
func asLight(ctx context.Context, changes []pdf.Change, sources []source) (light []pdf.Change, left bool) {
	if agent.RunID(ctx) == "" { // a program calls the tool
		return changes, false
	}
	said := agent.UserSaid(ctx)
	offers, now := offered(ctx, sources), 0
	for _, s := range sources {
		now += len(s.Data)
	}
	changes = slices.Clone(changes)
	for i, c := range changes {
		if c.Under <= 0 || slices.ContainsFunc(said, func(s string) bool { return saysWeight(s, c.Under, now) }) || slices.Contains(offers, c.Under) {
			continue
		}
		if changes[i].Under = 0; len(offers) > 0 {
			changes[i].Under = offers[len(offers)-1]
		} else {
			left = true
		}
	}
	return changes, left
}

// offered are the KB the user was told, before, that the one PDF of sources
// could weigh.
func offered(ctx context.Context, sources []source) (offers []int) {
	if len(sources) != 1 {
		return nil
	}
	for _, t := range agent.ToldBefore(ctx, "edit_pdf") {
		var in struct {
			From []pdfFrom `json:"from"`
		}
		m := pdf.Offered.FindStringSubmatch(t.Answer)
		if m == nil || json.Unmarshal(t.Input, &in) != nil || len(in.From) != 1 || filepath.Base(in.From[0].Path) != filepath.Base(sources[0].Path) {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		offers = append(offers, n)
	}
	return offers
}

// saysWeight: text says a weight that under, in KB, is, or keeps below by less
// than half. One close to now, the bytes of the PDF as it is, may be only what
// they say of it: that must be under itself.
func saysWeight(text string, under, now int) bool {
	kb := float64(under)
	for _, at := range weightSaid.FindAllStringSubmatchIndex(text, -1) {
		var numbers []float64
		unit := ""
		if at[2] >= 0 {
			numbers, unit = numbersIn(text[at[2]:at[3]]), text[at[4]:at[5]]
		} else {
			numbers, unit = []float64{numberBefore(text[:at[6]])}, text[at[6]:at[7]]
			if m := numberAfter.FindStringSubmatch(text[at[7]:]); m != nil {
				numbers = append(numbers, numbersIn(m[1])...)
			}
		}
		size, more := sizeOf(unit), 0.0
		if andHalf.MatchString(text[max(at[5], at[7]):]) {
			more = 0.5
		}
		if slices.ContainsFunc(numbers, func(n float64) bool {
			total := n + more
			least := total * size / 2
			if total*size*1000 > float64(now)*0.75 {
				least = total * size * 0.9
			}
			return kb >= least && kb <= total*size*1.05 // 1 MB may be 1024 KB
		}) {
			return true
		}
	}
	return false
}

// sizeOf is a unit in KB.
func sizeOf(unit string) float64 {
	unit = strings.ToLower(unit)
	switch first, _ := utf8.DecodeRuneInString(unit); {
	case strings.HasPrefix(unit, "byte") || strings.HasPrefix(unit, "octet") || strings.HasPrefix(unit, "байт"):
		return 0.001
	case first == 'k' || first == 'к':
		return 1
	case first == 'g' || first == 'г':
		return 1_000_000
	default:
		return 1000
	}
}

// numberBefore is the number in letters that text ends with, 1 for none: "a
// mega".
func numberBefore(text string) float64 {
	start := max(0, len(text)-40)
	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}
	words := strings.FieldsFunc(strings.ToLower(text[start:]), func(r rune) bool { return !unicode.IsLetter(r) })
	if len(words) == 0 {
		return 1
	}
	return cmp.Or(spelled[words[len(words)-1]], 1)
}

var (
	// numberAfter goes on from "MB", andHalf from "2 mega".
	numberAfter = regexp.MustCompile(`^\s*(\d(?:[\d.,]*\d)?)(?:[^\p{L}\p{N}]|$)`)
	andHalf     = regexp.MustCompile(`(?i)^\s*(?:e|and|et|y|und|en)\s+(?:an?\s+|un\s+|een\s+)?(?:mezz|half|demi|medi|mei|halb)`)
)

// numbersIn are what a number may be: its points and commas part the thousands
// for some, the decimals for others.
func numbersIn(s string) []float64 {
	var out []float64
	add := func(s string) {
		if n, err := strconv.ParseFloat(s, 64); err == nil && n > 0 {
			out = append(out, n)
		}
	}
	if up, down, ok := strings.Cut(s, "/"); ok {
		n, _ := strconv.ParseFloat(up, 64)
		if d, _ := strconv.ParseFloat(down, 64); d > 0 {
			return []float64{n / d}
		}
		return nil
	}
	groups := strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune("'’ \u00a0\u202f", r) })
	if len(groups) == 0 {
		return nil
	}
	for _, s := range []string{strings.Join(groups, ""), groups[len(groups)-1]} {
		plain := strings.NewReplacer(".", "", ",", "")
		add(plain.Replace(s))
		if i := strings.LastIndexAny(s, ".,"); i >= 0 {
			add(plain.Replace(s[:i]) + "." + s[i+1:])
		}
	}
	return out
}
