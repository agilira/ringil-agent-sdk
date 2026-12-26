// Package match is how the app's lists are searched: one way for all.
package match

import (
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Fold is s lower case, its accents off (Caffè, caffe).
func Fold(s string) string {
	if isASCII(s) {
		return strings.ToLower(s)
	}
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s
	}
	return strings.ToLower(out)
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// Finder says whether texts, together, hold every word of q, case and
// accents aside, in any order; no words, anything does.
func Finder(q string) func(texts ...string) bool {
	each := strings.Fields(Fold(q))
	return func(texts ...string) bool {
		if len(each) == 0 {
			return true
		}
		hay := Fold(strings.Join(texts, "\n"))
		for _, w := range each {
			if !strings.Contains(hay, w) {
				return false
			}
		}
		return true
	}
}
