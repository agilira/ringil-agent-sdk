package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

func TestNamesTheirs(t *testing.T) {
	home := pathsec.Real(t.TempDir())
	writeTexts(t, home, map[string]string{"Documents/prove/volantino.pdf": "x", "Documents/prove/Catalogo nuovo.pdf": "x", "Documents/Ringil/volantino/volantino.pdf": "x", "nota.txt": "x",
		"Documents/Lavori 2026/listino.pdf": "x", "Downloads/aurora.svg": "x", "logo/logo.png": "x"})
	work := filepath.Join(home, "Documents", "Ringil")
	c := &cli{home: func() (string, error) { return home, nil }, cwd: func() (string, error) { return work, nil }}
	for said, want := range map[string]string{
		"alleggeriscimi volantino.pdf che sta in Documents/prove": "sure",
		"alleggerisci Documents/prove/volantino.pdf.":             "sure",
		"nella cartella prove c'è catalogo nuovo.pdf, fallo":      "maybe",
		"apri \"~/Documents/prove/volantino.pdf\"":                "sure",
		"apri " + filepath.Join(home, "nota.txt"):                 "sure",
		"alleggeriscimi volantino.pdf":                            "",
		"alleggeriscimi il volantino che sta in Documents/prove":  "",
		"in Documents/prove c'è altrovolantino.pdf":               "",
		"alleggerisci Documents/Ringil/volantino/volantino.pdf":   "",
		"riprendi il volantino di ieri":                           "", "": "", "... / ~": "",
		"listino.pdf in Documents/Lavori 2026": "sure", "apri Documents/Lavori 2026/listino.pdf": "sure", "apri Documents/prove/Catalogo nuovo.pdf": "sure",
		"riprendi aurora.svg che hai fatto ieri": "", "riprendi il logo.png, quello del logo Aurora": "maybe",
	} {
		sure, maybe := c.namesTheirs(said)
		if got := map[bool]string{true: "sure", false: map[bool]string{true: "maybe"}[maybe]}[sure]; got != want {
			t.Errorf("%q: %q", said, got)
		}
	}
}

// The judge says a work of another chat's may be it: the file the user named is,
// and no one is told that they did not ask for the other.
func TestAFileNamedIsNotAnothersWork(t *testing.T) {
	home := pathsec.Real(t.TempDir())
	writeTexts(t, home, map[string]string{"prove/logo.txt": "il mio"})
	form := lookForm{Message: 1, Asked: true, Count: 1, Fits: []int{1}}
	steps := []fake.Step{{}, fake.Reply(saidJSON(form)), readStep(filepath.Join(home, "prove", "logo.txt")), fake.Reply("ecco")}
	appAPISetup(t, nil, "models: [openai:m]\n", steps, func(c *cli) { c.noJudge, c.home = false, func() (string, error) { return home, nil } }, func(h *harness, _ *serve.Server, call appCall) {
		steps[0] = readStep(otherLogo(t, h.c))
		inChat(t, call, "leggi logo.txt in ~/prove")
		if got := lastTold(h); !strings.Contains(got, "il mio") || !strings.Contains(got, "The user named a file") || strings.Contains(got, "did not ask") || strings.Contains(got, "ask them which") {
			t.Error(got)
		}
	})
}

// Told that the user asked, but of no work, nothing of the others' opens.
func TestAFileNamedOpensNoOther(t *testing.T) {
	home := pathsec.Real(t.TempDir())
	writeTexts(t, home, map[string]string{"prove/logo.txt": "il mio"})
	steps := []fake.Step{{}, lookSays(1, true), fake.Reply("ecco")}
	appAPISetup(t, nil, "models: [openai:m]\n", steps, func(c *cli) { c.noJudge, c.home = false, func() (string, error) { return home, nil } }, func(h *harness, _ *serve.Server, call appCall) {
		steps[0] = readStep(otherLogo(t, h.c))
		inChat(t, call, "leggi logo.txt in ~/prove")
		if got := lastTold(h); strings.Contains(got, "c0ffee") {
			t.Error(got)
		}
	})
}
