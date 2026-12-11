package collation

import (
	"sync"
	"testing"
)

// Names compare case and accents aside, in the alphabet's order.
func TestCompare(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"alfa", "Beta", -1},
		{"Èlite", "elite", 0},
		{"Zeta", "élite", 1},
		{"", "a", -1},
	} {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("%q %q: %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

// Many goroutines at once compare safely (run with -race).
func TestCompareAtOnce(t *testing.T) {
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 200 {
				_ = Compare("Èlite", "zeta")
			}
		})
	}
	wg.Wait()
}
