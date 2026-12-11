package project

import (
	"testing"
	"time"
)

func projectNames(list []Project) string {
	out := ""
	for i, p := range list {
		if i > 0 {
			out += ","
		}
		out += p.Name
	}
	return out
}

func sample() []Project {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	return []Project{
		{Name: "beta", Created: day(1), Changed: day(9)},
		{Name: "Èlite", Created: day(3), Changed: day(2)},
		{Name: "alfa", Created: day(2), Changed: day(5)},
		{Name: "Zeta", Created: day(4), Changed: day(1)},
	}
}

// Each order puts the projects as the list's sort says.
func TestSortOrders(t *testing.T) {
	for _, c := range []struct {
		by   Order
		want string
	}{
		{ByChanged, "beta,alfa,Èlite,Zeta"},
		{ByCreated, "Zeta,Èlite,alfa,beta"},
		// by name as a person reads it: case and accents aside
		{ByName, "alfa,beta,Èlite,Zeta"},
	} {
		list := sample()
		Sort(list, c.by)
		ok(t, projectNames(list) == c.want, "%s: %s", c.by, projectNames(list))
	}
}

// Two projects of one name keep the latest changed first.
func TestSortNameTies(t *testing.T) {
	list := []Project{
		{Name: "Piano", Changed: time.Unix(1, 0)},
		{Name: "piano", Changed: time.Unix(2, 0)},
	}
	Sort(list, ByName)
	ok(t, list[0].Name == "piano", "%s", projectNames(list))
}

// An order is read from its word; any other word is not one.
func TestParseOrder(t *testing.T) {
	for _, w := range []string{"", "changed"} {
		by, good := ParseOrder(w)
		ok(t, good && by == ByChanged, "%q: %q %v", w, by, good)
	}
	by, good := ParseOrder("name")
	ok(t, good && by == ByName, "name")
	by, good = ParseOrder("created")
	ok(t, good && by == ByCreated, "created")
	for _, w := range []string{"status", "Name", "name ", "../x"} {
		_, good := ParseOrder(w)
		ok(t, !good, "%q read as an order", w)
	}
}
