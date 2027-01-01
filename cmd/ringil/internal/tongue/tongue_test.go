// tongue_test.go: the language the user writes in
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package tongue

import (
	"strings"
	"testing"
)

func TestLanguageTold(t *testing.T) {
	const unclear, asked = "", "the language they ask in"
	for message, want := range map[string]string{
		"In questa cartella c'è brochure.pdf: rendila più leggera per l'email": "Italian",
		"fammi un volantino": "Italian", "alleggerisci il catalogo": "Italian", "andiamo in pescheria": "Italian", "e quanto pesa?": "Italian", "no fanne uno nuovo": "Italian", "creiamo sul desktop un file hello world in python": asked, "[the user sent a file, saved as /home/a/b.pdf] guarda questo": "Italian", "grazie": "Italian", "sì": "Italian",
		"adesso guarda brochure.pdf e dimmi quante pagine ha e cosa c'è":               "Italian",
		"Now check brochure.pdf and tell me how many pages it has and what is on them": "English",
		"make it lighter": "English", "Can you write a landing page for my shop?": "English", "thanks": "English",
		"En esta carpeta está catalogo.pdf: hazlo más ligero, tengo que enviarlo por correo":    "Spanish",
		"Dans ce dossier il y a brochure.pdf : rends-la plus légère, je dois l'envoyer":         "French",
		"In diesem Ordner liegt catalogo.pdf: mach es kleiner, ich muss es per E-Mail schicken": "German",
		"Nesta pasta há catalogo.pdf: preciso de uma versão mais leve para enviar":              "Portuguese",
		"Maak deze brochure lichter, ik moet het per mail sturen":                               "Dutch",
		"traduci in inglese: \"The quick brown fox is on the table and it is there for you\"":   "Italian",
		"traducilo in italiano, è per il sito\n\nThe shop is open and we are here for you":      asked,
		"W tym folderze jest broszura, zrób ją mniejszą proszę":                                 asked,
		"このフォルダのパンフレットを 軽く して ください お願いします":                                                      asked,
		"ok": asked, "alleggeriscimi volantino.pdf": asked, "[the user sent a file, saved as /home/a/b.pdf]": unclear, "brochure.pdf": unclear, "": unclear, "<check-later id=\"1\">\nThis is a check": unclear,
	} {
		got := Told(message, "")
		if told[want] != "" {
			want = told[want]
		}
		if want == unclear && got != "" || !strings.Contains(got, want) {
			t.Errorf("%q: %q, want %q", message, got, want)
		}
	}
}

// In doubt the language is the one before, never against what is said now.
func TestLanguageBefore(t *testing.T) {
	for _, c := range []struct{ before, message, want string }{
		{"Italian", "la 1 e la 3", "Italian"},
		{"Spanish", "cambia la foto", "Spanish"},
		{"Spanish", "no me gusta", "Spanish"},
		{"Italian", "no thanks", "English"},
		{"Italian", "make it lighter", "English"},
		{"English", "fammelo più leggero", "Italian"},
		{"Italian", "W tym folderze jest broszura, zrób ją mniejszą proszę", "asked"},
		{"Italian", "ok", ""},
		{"Italian", "brochure logo", ""},
		{"Italian", "brochure logo newsletter", "asked"},
		{"", "no\nme gusta mucho pero", "Spanish"},
		{"", "mi serve una pagina per il mio sito\ncon", "Italian"},
		{"", "mi serve una pagina per il mio sito\nlogo", "asked"},
		{"", "Riassumi\n\nThe contract is for the year and it was signed by you, with all the terms", "asked"},
		{"", "Sistema: The contract is for the year and it was signed by you, please read it", "asked"},
		{"English", "Translate this: il contratto è per un anno e lo hai già firmato", "asked"},
	} {
		want := map[string]string{"asked": "the language they ask in", "": ""}[c.want] + told[c.want]
		got := Told(c.message, "<language>"+told[c.before]+"</language>")
		if want == "" && got != "" || !strings.Contains(got, want) {
			t.Errorf("%s, then %q: %q", c.before, c.message, got)
		}
	}
}
