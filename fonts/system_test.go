package fonts

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The computer's typefaces are read from its fonts' folders, sub-folders
// too: a family once, by its name in the file; a monospaced one says it.
func TestTheComputersTypefacesAreItsFolders(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	yes := true
	regular := sfntFont([]rec{{3, 0x409, 1, "Go"}}, nil)
	write("go/Go-Regular.ttf", regular)
	write("go/Go-Regular-copy.TTF", regular) // the same family twice
	write("Go-Mono.ttf", sfntFont([]rec{{3, 0x409, 1, "Go Mono"}}, &yes))
	write("broken.ttf", []byte("not a font"))
	write("readme.txt", []byte("Go-Regular.ttf"))
	got := scan([]string{dir, filepath.Join(dir, "missing")})
	want := []Family{
		{Name: "Go", Source: SourceSystem},
		{Name: "Go Mono", Kind: KindMono, Source: SourceSystem},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
}

// A family whose name starts with a dot is the system's own, hidden from
// its pickers (macOS's .SF NS), and names not accepted by docstyle are
// never listed.
func TestAHiddenFamilyIsNotListed(t *testing.T) {
	if listed(".SF NS") || listed("") || !listed("DejaVu Sans") {
		t.Fatal("hidden families")
	}
	if listed("Bad (Font)") || listed("One, Two") || listed(strings.Repeat("a", 65)) {
		t.Fatal("invalid style family names should not be listed")
	}
}

// A family is monospaced as its font says, or as its name does when
// the font forgets (FreeMono); an emoji font's fixed pitch is not code's.
func TestAMonospacedFamilyIsKnownByItsNameToo(t *testing.T) {
	for name, fixed := range map[string]bool{"FreeMono": false, "Fira Code": false, "Go Mono": true, "Anything": true} {
		if !monoName(name, fixed) {
			t.Errorf("%s is monospaced", name)
		}
	}
	for name, fixed := range map[string]bool{"Noto Color Emoji": true, "DejaVu Sans": false} {
		if monoName(name, fixed) {
			t.Errorf("%s is not monospaced", name)
		}
	}
}

// Each system has its folders; the person's own among them.
func TestEachSystemHasItsFolders(t *testing.T) {
	home := "/home/ada"
	for _, goos := range []string{"linux", "darwin", "windows"} {
		ds := folders(goos, home, func(k string) string {
			return map[string]string{"WINDIR": `C:\Windows`, "LOCALAPPDATA": `C:\Users\ada\AppData\Local`}[k]
		})
		if len(ds) < 2 {
			t.Fatalf("%s: %v", goos, ds)
		}
	}
	if ds := folders("linux", home, func(string) string { return "" }); !slices.Contains(ds, "/home/ada/.local/share/fonts") || !slices.Contains(ds, "/usr/share/fonts") {
		t.Fatal(ds)
	}
	// Empty home or LOCALAPPDATA must never produce relative paths against CWD.
	for _, goos := range []string{"linux", "darwin", "windows"} {
		for _, d := range folders(goos, "", func(string) string { return "" }) {
			if !strings.HasPrefix(d, "/") && !strings.HasPrefix(d, `C:\`) {
				t.Fatalf("%s returned relative path %q", goos, d)
			}
		}
	}
}
