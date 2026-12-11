package project

import (
	"slices"

	"github.com/agilira/ringil-agent-sdk/internal/collation"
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

// Sort sorts list by its order (by name as a person reads it: case and
// accents aside); projects equal in it keep the latest changed first.
func Sort(list []Project, by Order) {
	slices.SortStableFunc(list, func(a, b Project) int {
		if a.Pinned != b.Pinned { // the pinned first, whatever the order
			if a.Pinned {
				return -1
			}
			return 1
		}
		n := 0
		switch by {
		case ByCreated:
			n = b.Created.Compare(a.Created)
		case ByName:
			n = collation.Compare(a.Name, b.Name)
		}
		if n == 0 {
			n = b.Changed.Compare(a.Changed)
		}
		return n
	})
}
