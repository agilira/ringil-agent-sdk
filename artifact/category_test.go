package artifact

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// A file's category is its extension's, where it says one, else its
// kind's, else what the extension suggests: the cases the app's own
// categoryOf passes too (app/tests/category.test.ts), so the list's
// filter and the cards never disagree.
func TestCategoryOf(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "categories.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Kind, Path, Category string }
	if err := json.Unmarshal(data, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("%v %d", err, len(cases))
	}
	for _, c := range cases {
		if got := CategoryOf(c.Kind, c.Path); string(got) != c.Category {
			t.Errorf("%s %s: %s, want %s", c.Kind, c.Path, got, c.Category)
		}
	}
}

// Only a category's own word reads as one.
func TestParseCategory(t *testing.T) {
	for _, c := range Categories {
		if got, ok := ParseCategory(string(c)); !ok || got != c {
			t.Errorf("%s not read", c)
		}
	}
	for _, w := range []string{"", "Media", "image", "folder", "link", "../x"} {
		if _, ok := ParseCategory(w); ok {
			t.Errorf("%q read as a category", w)
		}
	}
}
