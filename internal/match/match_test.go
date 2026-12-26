package match

import "testing"

func TestFinder(t *testing.T) {
	for _, c := range []struct {
		q     string
		texts []string
		want  bool
	}{
		{"", nil, true},
		{"  ", []string{"x"}, true},
		{"caffe", []string{"Il Caffè"}, true},
		{"CAFFÈ", []string{"caffe"}, true},
		{"bio pane", []string{"Pane", "forno BIO"}, true}, // any order, any text
		{"pane vino", []string{"Pane"}, false},
		{"neforno", []string{"pane", "forno"}, false}, // never across two texts
	} {
		if got := Finder(c.q)(c.texts...); got != c.want {
			t.Errorf("%q in %q: %v", c.q, c.texts, got)
		}
	}
}
