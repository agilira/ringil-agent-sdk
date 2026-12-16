package docstyle

import (
	"flag"
	"os"
	"path/filepath"
	"testing"
)

var update = flag.Bool("update", false, "write the app's docstyle.gen.ts")

// The app's style types are these, written from them: never drifted.
func TestTheAppsStyleIsGenerated(t *testing.T) {
	path := filepath.Join("..", "app", "src", "docstyle.gen.ts")
	want := TypeScript()
	if *update {
		if err := os.WriteFile(path, []byte(want), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("%s is stale: go test ./docstyle -update", path)
	}
}

// tsObject: the default as the app's formatter writes it (16/12: the
// generated file was the only one prettier flagged).
func TestTSObjectAsTheFormatter(t *testing.T) {
	in := "{\n  \"page\": {\n    \"size\": \"A4\",\n    \"margins\": {\n      \"top\": 20\n    }\n  },\n  \"line_height\": 1.45\n}"
	want := "{\n  page: {\n    size: \"A4\",\n    margins: {\n      top: 20,\n    },\n  },\n  line_height: 1.45,\n}"
	if got := tsObject(in); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestTSObjectKeepsColonsInValues(t *testing.T) {
	in := "{\n  \"url\": \"a\\\": b\"\n}"
	if got := tsObject(in); got != "{\n  url: \"a\\\": b\",\n}" {
		t.Fatalf("got %q", got)
	}
}
