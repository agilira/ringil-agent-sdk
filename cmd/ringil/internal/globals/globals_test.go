// globals_test.go: the flags given on to a serve in the background
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package globals

import (
	"slices"
	"testing"

	"github.com/agilira/orpheus/pkg/orpheus"
)

// What a run was given comes out as it can be given again: in the table's
// order, a no and a zero too, and nothing that was not said.
func TestGiven(t *testing.T) {
	for _, c := range []struct{ args, want []string }{
		{nil, nil},
		{[]string{"--session", "a b", "-m", "x", "--max-turns", "0", "--accept-edits=false", "--no-tools"},
			[]string{"--model=x", "--max-turns=0", "--no-tools=true", "--accept-edits=false", "--session=a b"}},
	} {
		var got []string
		app := orpheus.New("prova")
		Add(app)
		app.Command("go", "goes", func(ctx *orpheus.Context) error { got = Given(ctx); return nil })
		if err := app.Run(append(slices.Clone(c.args), "go")); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: %q, want %q", c.args, got, c.want)
		}
	}
}

// Every flag is one, with its words.
func TestTable(t *testing.T) {
	seen := map[string]bool{}
	for _, g := range globals {
		for _, name := range []string{g.name, g.short} {
			if name != "" && seen[name] {
				t.Error("twice:", name)
			}
			seen[name] = true
		}
		if g.name == "" || g.help == "" {
			t.Errorf("%+v", g)
		}
	}
}
