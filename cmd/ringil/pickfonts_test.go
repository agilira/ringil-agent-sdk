// pickfonts_test.go: tests of pickfonts.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/fonts"
)

func TestPickFonts(t *testing.T) {
	c, _ := showingCli(t)
	if c.fontTools() != nil {
		t.Error("typefaces offered where there are none")
	}
	c.fonts = &fonts.Cache{Dir: t.TempDir(), API: "http://127.0.0.1:1/css2"}
	tools := c.fontTools()
	if len(tools) != 1 || !slices.Contains(coreTools, tools[0].Spec().Name) || !tools[0].Spec().Annotations.ReadOnly {
		t.Fatalf("%v", tools)
	}
	picksAsked(t, c)
}

func picksAsked(t *testing.T, c *cli) {
	t.Helper()
	tool := c.fontTools()[0]
	for _, all := range [][]string{fonts.Moods(), fonts.Scripts()[1:]} { // the schema says those there are
		if want := strings.Join(all, ", "); !strings.Contains(string(tool.Spec().InputSchema), want) {
			t.Errorf("the schema does not say %s", want)
		}
	}
	for input, want := range map[string]string{
		`{"moods":["Elegant"]}`:                       "1. Titles Playfair Display (serif, weight 400, 700, 900), text ",
		`{"moods":["calm"],"script":"Cyrillic"}`:      "1. Titles ",
		`{"moods":["vintage"]}`:                       ";font-weight:400} body{font-family:",
		`{"moods":["calm"],"skip":6}`:                 "\n8. Titles ",
		`{"moods":["calm"],"skip":60}`:                "Titles",
		`{"moods":["bello"]}`:                         `"bello" is not a mood: use artistic, bold,`,
		`{"moods":[]}`:                                "1 to 3 moods",
		`{"moods":["calm"],"script":"klingon"}`:       "not an alphabet",
		`{"moods":["futuristic"],"script":"sinhala"}`: "",
	} {
		out, err := c.fontTools()[0].Call(t.Context(), json.RawMessage(input))
		said := out.Content
		if err != nil {
			said = err.Error()
		}
		if !strings.Contains(said, want) || said == "" {
			t.Errorf("%s: %s", input, said)
		}
	}
}

// A run that goes on looking is told to choose.
func TestPickFontsEnds(t *testing.T) {
	c, _ := showingCli(t)
	c.fonts = &fonts.Cache{}
	tool := c.fontTools()[0]
	for n := 1; n <= maxPicks+1; n++ {
		out, err := tool.Call(t.Context(), json.RawMessage(`{"moods":["calm"]}`))
		if err != nil || strings.Contains(out.Content, "seen enough") != (n > maxPicks) {
			t.Errorf("%d: %s %v", n, out.Content, err)
		}
	}
}

// What is wrong of a page's typefaces is said as it is written, those its
// stylesheet names too; nothing of a page that is right, or of a text.
func TestWritingChecksTheFonts(t *testing.T) {
	c, work := showingCli(t)
	written(t, work, "s.css", []byte("h1{font-family:'Lora',serif}"))
	write := func(name, text string) string {
		t.Helper()
		in, _ := json.Marshal(map[string]string{"path": filepath.Join(work, name), "content": text})
		tools := c.checksFonts(c.ws.WriteTools())
		i := slices.IndexFunc(tools, func(x agent.Tool) bool { return x.Spec().Name == "write_file" })
		out, err := tools[i].Call(t.Context(), in)
		if err != nil {
			t.Fatal(err)
		}
		return out.Content
	}
	const wrong = `<link rel=stylesheet href="https://fonts.googleapis.com/css2?family=Playfare+Display"><link rel=stylesheet href=s.css>`
	if said := write("a.html", wrong); strings.Contains(said, "typefaces") {
		t.Errorf("no fonts here: %s", said)
	}
	c.fonts = &fonts.Cache{Dir: t.TempDir(), API: "http://127.0.0.1:1/css2"}
	for name, x := range map[string][2]string{
		"b.html": {wrong, "did you mean Playfair Display?"},
		"c.html": {wrong, "Lora is used and never asked for"},
		"d.html": {"<p style='font-family:Georgia'>ciao", ""},
		"e.txt":  {wrong, ""},
	} {
		said := write(name, x[0])
		if strings.Contains(said, "typefaces, to correct") != (x[1] != "") || !strings.Contains(said, x[1]) {
			t.Errorf("%s: %s", name, said)
		}
	}
}
