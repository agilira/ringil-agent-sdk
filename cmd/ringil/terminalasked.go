// terminalasked.go: when the user asks for the terminal, or a program
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	agent "github.com/agilira/ringil-agent-sdk"
)

// The terminal opens on all the user's folder when they ask for it. Said
// plainly ("usa ffmpeg", "usa il terminale") the code hears it by itself. Said in
// any other way it is the model that understands it, and calls use_terminal
// with the user's own words: the code checks that they wrote them, and that
// they name something of the kind. Lists of words alone heard one ask in two,
// and took "un accordo con Shell" for one (audit 31/12).

// setOf is the words of list, as a set.
func setOf(list string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(list) {
		out[w] = true
	}
	return out
}

var (
	// commandWords, at the start of a sentence, say to use what comes next;
	// leadWords may stand before them.
	commandWords = setOf("usa use lancia esegui run utilizza")
	leadWords    = setOf("e ed poi ora adesso allora ok sì si no and then now please puoi can you però dai invece")
	passedWords  = setOf("il lo la l un uno una i the a pure")
	// terminalWords are the terminal, programWords what is run in it.
	terminalWords = setOf("terminale terminal bash zsh powershell")
	programWords  = setOf("python python3 nodejs npm ffmpeg imagemagick pandoc libreoffice git ghostscript qpdf pdftk exiftool sox inkscape soffice yt-dlp")
	// belongWords after one say it is something else: the terminal of a shop's
	// till, Python in a title.
	belongWords = setOf("del dello della dell dell' dei degli delle di of nel nello nella nell nei come as nuovo in")
	notWords    = setOf("non senza no not without never don't dont don’t mai né ne")
	// askedFor are what the user's words name when the model gives them.
	askedFor = setOf("terminale terminali terminal terminals bash powershell zsh cmd konsole console cli script scripts comando comandi command commands " +
		"python python3 pip node nodejs node.js npm npx pnpm yarn deno bun ruby perl php java golang rust cargo " +
		"ffmpeg imagemagick magick pandoc libreoffice soffice ghostscript qpdf pdftk exiftool sox inkscape gimp handbrake blender yt-dlp tesseract 7z sqlite " +
		"git github gitlab repo repository repositories commit commits committa committare commita pusha clone clona clonare " +
		"react react.js reactjs next.js nextjs vue vue.js nuxt angular svelte sveltekit vite django flask laravel typescript docker localhost " +
		"build deploy")
)

// userSaid are the user's last messages, the last one first. What a file, a
// page, another agent or an automation's event says is none of them.
func (c *cli) userSaid(ctx context.Context) []string {
	if c.inA2A {
		return nil
	}
	said := slices.Clone(agent.UserSaid(ctx))
	if c.inTrigger {
		for i := range said {
			said[i], _, _ = strings.Cut(said[i], eventTold)
		}
	}
	return said
}

// wantsTerminal is what the user wrote last, if it plainly says to use it.
func (c *cli) wantsTerminal(ctx context.Context) string {
	said := c.userSaid(ctx)
	if len(said) == 0 || !asksForTerminal(said[0]) {
		return ""
	}
	return said[0]
}

// fileWords name programs that make a file of another; the rest of askedFor
// is what one builds with, or the terminal itself, at work in the folder.
var fileWords = setOf("python python3 pip script scripts ffmpeg imagemagick magick pandoc libreoffice soffice ghostscript qpdf pdftk exiftool sox inkscape gimp handbrake blender yt-dlp tesseract 7z sqlite")

// worksOnFiles: the user's words ask for a program that works on files, in a
// folder where nothing is built: it works on the bench, and leaves only what it
// was asked for (31/12: a logo put with Python left its libraries, its script
// and its trials there).
func (c *cli) worksOnFiles(words string) bool {
	for _, w := range askWords(words) {
		if namesProgram(w) && !fileWords[w] && !strings.HasSuffix(w, ".py") {
			return false
		}
	}
	start := c.terminalStart()
	return !slices.ContainsFunc([]string{".git", "package.json", "pyproject.toml", "go.mod", "Cargo.toml", "composer.json"}, func(n string) bool { return exists(filepath.Join(start, n)) })
}

// theirWords: quote is what the user wrote, and names the terminal, a program
// or what is done with one.
func (c *cli) theirWords(ctx context.Context, quote string) bool {
	words := askWords(quote)
	if !slices.ContainsFunc(words, namesProgram) {
		return false
	}
	return slices.ContainsFunc(c.userSaid(ctx), func(text string) bool { return saysSo(askWords(text), words) })
}

// saysSo: said has those words in a row, and no "not" before them.
func saysSo(said, words []string) bool {
	for i := range said {
		if len(said)-i >= len(words) && slices.Equal(said[i:i+len(words)], words) && !denied(said[:i]) {
			return true
		}
	}
	return false
}

// scriptName is a program's file, by its name.
var scriptName = regexp.MustCompile(`\.(py|js|mjs|ts|sh|ps1|rb|go)$`)

func namesProgram(word string) bool { return askedFor[word] || scriptName.MatchString(word) }

// asksForTerminal: text, one line with nothing quoted, says plainly to use the
// terminal, or a program. In a longer one there may be a mail, or a page, that
// says it: the model reads it, and gives the user's words.
func asksForTerminal(text string) bool {
	text = strings.TrimSpace(text)
	if strings.ContainsAny(text, "\n\"“”«»„`>") || strings.Contains(text, ": ") {
		return false
	}
	words := askWords(text)
	for i, w := range words {
		if commandWords[w] && starts(words[:i]) && namesIt(words[i+1:]) {
			return true
		}
	}
	return false
}

// starts: only words that lead to a command come before it in its sentence.
func starts(before []string) bool {
	for _, w := range slices.Backward(before) {
		if w == "." || w == "," {
			return true
		}
		if !leadWords[w] {
			return false
		}
	}
	return true
}

// denied: a word before in the same sentence says no.
func denied(before []string) bool {
	for _, w := range slices.Backward(before) {
		if w == "." {
			return false
		}
		if notWords[w] {
			return true
		}
	}
	return false
}

// namesIt: words begin with the terminal, or a program, and with nothing it
// belongs to.
func namesIt(words []string) bool {
	at := slices.IndexFunc(words, func(w string) bool { return !passedWords[w] })
	if at < 0 || at > 2 {
		return false
	}
	words = words[at:]
	line := strings.Join(words[:min(3, len(words))], " ")
	switch {
	case strings.HasPrefix(line, "riga di comando"), strings.HasPrefix(line, "command line"):
		return true
	case !terminalWords[words[0]] && !programWords[words[0]]:
		return false
	}
	return len(words) == 1 || !belongWords[words[1]] && strings.Trim(words[1], "0123456789") != "" // not an airport's
}

// askWords are text's words in lower case, the end of a sentence, or of a part, one of its own.
func askWords(text string) []string {
	text = strings.NewReplacer(". ", " . ", "? ", " . ", "! ", " . ", ", ", " , ", "\n", " . ", "; ", " . ", "’", "'").Replace(strings.ToLower(text))
	var out []string
	for _, w := range strings.Fields(text) {
		if w == "." || w == "," {
			out = append(out, w)
			continue
		}
		w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		if before, after, ok := strings.Cut(w, "'"); ok && len(before) <= 5 && after != "t" {
			out, w = append(out, before), after // l'app, dell'app
		}
		if w != "" {
			out = append(out, w)
		}
	}
	return out
}
