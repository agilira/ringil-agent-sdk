package fonts

import "testing"

// The catalog is Google Fonts' whole list, most used first, each with
// its kind.
func TestTheCatalogIsGooglesWholeList(t *testing.T) {
	all := Google()
	if len(all) < 1500 {
		t.Fatalf("%d families", len(all))
	}
	if all[0].Name != "Roboto" {
		t.Fatalf("not most used first: %q", all[0].Name)
	}
	kinds := map[string]bool{}
	for _, f := range all {
		kinds[f.Kind] = true
		if f.Source != SourceGoogle {
			t.Fatalf("%+v", f)
		}
	}
	for _, k := range []string{KindSans, KindSerif, KindMono, KindDisplay, KindHandwriting} {
		if !kinds[k] {
			t.Fatalf("no %s family", k)
		}
	}
}

// A family is found by its name as the catalog spells it, and only one
// of the catalog's.
func TestAFamilyIsFoundByItsName(t *testing.T) {
	if f, ok := Lookup("JetBrains Mono"); !ok || f.Kind != KindMono {
		t.Fatalf("%+v %v", f, ok)
	}
	if _, ok := Lookup("Comic Sans MS"); ok {
		t.Fatal("a family not Google's found in its catalog")
	}
}

// A text needs its regular, semibold and bold, upright and italic: the
// request asks for those the family has, as Google's API wants them.
func TestTheRequestAsksForATextsWeights(t *testing.T) {
	cases := []struct {
		f    entry
		want string
	}{
		// a weight axis: the range, both styles
		{entry{Family: "Inter", Upright: []int{100, 400, 900}, Italic: []int{100, 400, 900}, Axis: []int{100, 900}}, "Inter:ital,wght@0,400..700;1,400..700"},
		// an axis narrower than the text's
		{entry{Family: "Fira Code", Upright: []int{300, 700}, Axis: []int{300, 700}}, "Fira Code:wght@400..700"},
		// static weights: those of 400 to 700 it has
		{entry{Family: "Lato", Upright: []int{100, 300, 400, 700, 900}, Italic: []int{100, 400, 700}}, "Lato:ital,wght@0,400;0,700;1,400;1,700"},
		// only a regular
		{entry{Family: "Lobster", Upright: []int{400}}, "Lobster"},
		// none in 400 to 700: the nearest
		{entry{Family: "Bungee Hairline", Upright: []int{100}}, "Bungee Hairline:wght@100"},
		{entry{Family: "Black Ops", Upright: []int{800, 900}}, "Black Ops:wght@800"},
		// an italic alone
		{entry{Family: "Molle", Italic: []int{400}}, "Molle:ital,wght@1,400"},
	}
	for _, c := range cases {
		if got := c.f.request(); got != c.want {
			t.Errorf("%s: %q, want %q", c.f.Family, got, c.want)
		}
	}
}

// A preview is one face: the regular, else the nearest, else an italic.
func TestAPreviewAsksForOneFace(t *testing.T) {
	cases := map[string]entry{
		"Inter":                 {Family: "Inter", Upright: []int{100, 400}},
		"Buda:wght@300":         {Family: "Buda", Upright: []int{300}},
		"Molle:ital,wght@1,400": {Family: "Molle", Italic: []int{400}},
	}
	for want, e := range cases {
		if got := e.previewRequest(); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
