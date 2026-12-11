package project

import (
	"slices"
	"sync"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// Order is how a list of projects is sorted: the latest changed first
// (the default), the latest made first, or by name.
type Order string

const (
	ByChanged Order = "changed"
	ByCreated Order = "created"
	ByName    Order = "name"
)

// ParseOrder reads an order from its word; none is ByChanged.
func ParseOrder(word string) (Order, bool) {
	switch Order(word) {
	case "", ByChanged:
		return ByChanged, true
	case ByCreated, ByName:
		return Order(word), true
	}
	return "", false
}

// byName compares names as a person reads them: case and accents aside.
// A collator is not safe for two goroutines at once.
var byName = struct {
	sync.Mutex
	c *collate.Collator
}{c: collate.New(language.Und, collate.IgnoreCase, collate.IgnoreDiacritics)}

// Sort sorts list by its order; projects equal in it keep the latest
// changed first.
func Sort(list []Project, by Order) {
	byName.Lock()
	defer byName.Unlock()
	slices.SortStableFunc(list, func(a, b Project) int {
		n := 0
		switch by {
		case ByCreated:
			n = b.Created.Compare(a.Created)
		case ByName:
			n = byName.c.CompareString(a.Name, b.Name)
		}
		if n == 0 {
			n = b.Changed.Compare(a.Changed)
		}
		return n
	})
}
