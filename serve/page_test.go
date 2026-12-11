package serve_test

import (
	"fmt"
	"math"
	"net/url"
	"testing"

	"github.com/agilira/ringil-agent-sdk/serve"
)

// A page is the items from its offset, as many as its limit; one past
// the end is empty, never a panic.
func TestPage(t *testing.T) {
	list := []int{1, 2, 3, 4, 5}
	for _, c := range []struct {
		offset, limit int
		want          string
	}{
		{0, 0, "[1 2 3 4 5]"},
		{0, 2, "[1 2]"},
		{4, 2, "[5]"},
		{2, 0, "[3 4 5]"},
		{9, 2, "[]"},
		{-3, 2, "[1 2]"},
		{1, math.MaxInt, "[2 3 4 5]"},
	} {
		if got := fmt.Sprint(serve.Page(list, c.offset, c.limit)); got != c.want {
			t.Errorf("%d,%d: %s, want %s", c.offset, c.limit, got, c.want)
		}
	}
}

// A page asked out of bounds is refused.
func TestListPageBounds(t *testing.T) {
	for _, q := range []string{"offset=-1", "offset=x", "limit=0", "limit=201", "limit=-3"} {
		v, _ := url.ParseQuery(q)
		if _, _, err := serve.ListPage(v); err == nil {
			t.Errorf("%s read as a page", q)
		}
	}
	v, _ := url.ParseQuery("offset=20&limit=20")
	if o, l, err := serve.ListPage(v); err != nil || o != 20 || l != 20 {
		t.Errorf("%d %d %v", o, l, err)
	}
}
