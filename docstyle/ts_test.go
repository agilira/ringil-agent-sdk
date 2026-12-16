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
