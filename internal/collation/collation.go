// Package collation compares names as a person reads them: case and
// accents aside (the app's lists sorted by name: projects, artifacts).
package collation

import (
	"sync"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// names is the one collator; a collator is not safe for two goroutines
// at once.
var names = struct {
	sync.Mutex
	c *collate.Collator
}{c: collate.New(language.Und, collate.IgnoreCase, collate.IgnoreDiacritics)}

// Compare is -1, 0 or 1 as a comes before, with or after b.
func Compare(a, b string) int {
	names.Lock()
	defer names.Unlock()
	return names.c.CompareString(a, b)
}
