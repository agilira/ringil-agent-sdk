// tongue.go: the language the user writes in
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package tongue tells the language the user writes in, for the model to
// answer in it.
package tongue

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// common are the words said most in the languages known by name here. One that
// is of more of them counts less.
var common = map[string][]string{
	"Italian": strings.Fields(`mai nei tra dei alle si niente riprova prossimo me foto riassumi correggi rispondi traducilo traduci no uno
		fai mio secondo te creiamo mettigli meglio anzi vedo ma non alleggerisci aggiungi scrivimi creami inizia
		andiamo e in a di da una un la le se al come tutto tutti dove quando chi allora invece solo ancora prima dopo
		pesa il lo gli della dello delle degli nella nel sono che questo questa questi queste ciao grazie più è perché
		però anche fammi dimmi fammelo rendi rendila crea scrivi trova guarda leggi metti togli cambia apri mandarlo
		mandarla vorrei puoi devo ho hai mi ti ci con per dal dalla alla ai adesso ora cosa quanto quanti quale voglio
		mia sì bene nello ed`),
	"English": strings.Fields(`no in a as if when but so just also only more all the this that these those is are was were be been of to for
		with and you your my it its please make let can could would should what how which where why hello hi thanks
		thank yes from into there here now have has do does not don't want need an find write read open give send tell
		show me on`),
	"French": strings.Fields(`non me que un la de en se à le les des du est sont et pour avec dans une cette ces mon ma mes votre vous je tu
		nous il elle bonjour merci oui s'il plaît peux pouvez veux voudrais fais faites rends crée écris trouve
		regarde plus qui quoi où pas sur au aux ce c'est j'ai besoin moi`),
	"Spanish": strings.Fields(`me gusta gustan foto cambia los no un la de a e se una el las está están es son y para con este esta estos
		estas mi tu usted hola gracias sí por favor puedes quiero necesito tengo hazme haz hazlo dime escribe crea
		busca mira más pero qué cómo dónde cuál cuánto en del al que muy ahora enviar enviarlo carpeta hay`),
	"Portuguese": strings.Fields(`me no foto a de se um o os as uma este esta isto é são está e para com não você meu minha olá obrigado
		obrigada sim por favor pode quero preciso tenho faça faz diga escreva crie mais mas que como onde qual quanto
		em do da dos das na nos nas agora enviar há`),
	"German": strings.Fields(`also so der die das den dem ein eine einen ist sind und für mit nicht ich du sie wir mein meine dein hallo
		danke ja bitte kannst können möchte will muss mach mache schreib finde schau mehr aber was wie wo wann warum
		im in auf zu zum zur von es diese dieser dieses jetzt schicken gibt`),
	"Dutch": strings.Fields(`te lang in de het een is zijn en voor met niet ik je jij wij mijn hallo bedankt dank ja graag kun kunt wil
		moet maak schrijf vind kijk meer maar wat hoe waar wanneer waarom op naar van dit deze dat nu sturen er`),
}

// told is the tag of each language, in it, with a line as it is to be: without
// one, a third of the lines before the tool calls came in English. The
// other says how it is not to be: its tools are not the user's business.
var told = map[string]string{
	"Italian":    `Parla con l'utente in italiano, dalla prima riga, anche in quelle brevi mentre lavori: "Guardo il file", "Alleggerisco il PDF", non "I'll take a look at the file" o "Uso lo strumento per i PDF".`,
	"English":    `Talk to the user in English, from the first line, also in the short ones while you work: "I'll take a look at the file", "I'll make the PDF lighter", not "I'll use the PDF tool".`,
	"French":     `Parle à l'utilisateur en français, dès la première ligne, même dans les courtes pendant que tu travailles : "Je regarde le fichier", "J'allège le PDF", pas "I'll take a look at the file" ni "J'utilise l'outil PDF".`,
	"Spanish":    `Habla con el usuario en español, desde la primera línea, también en las cortas mientras trabajas: "Miro el archivo", "Aligero el PDF", no "I'll take a look at the file" ni "Uso la herramienta de PDF".`,
	"Portuguese": `Fala com o utilizador em português, desde a primeira linha, também nas curtas enquanto trabalhas: "Vou ver o ficheiro", "Vou aligeirar o PDF", não "I'll take a look at the file" nem "Uso a ferramenta de PDF".`,
	"German":     `Sprich mit dem Nutzer Deutsch, von der ersten Zeile an, auch in den kurzen während der Arbeit: "Ich schaue mir die Datei an", "Ich mache das PDF kleiner", nicht "I'll take a look at the file" oder "Ich benutze das PDF-Werkzeug".`,
	"Dutch":      `Spreek met de gebruiker Nederlands, vanaf de eerste regel, ook in de korte terwijl je werkt: "Ik bekijk het bestand", "Ik maak de pdf lichter", niet "I'll take a look at the file" of "Ik gebruik het pdf-hulpmiddel".`,
}

// weights are the languages of each of those words.
var weights = func() map[string][]string {
	out := map[string][]string{}
	for tongue, words := range common {
		for _, w := range words {
			out[w] = append(out[w], tongue)
		}
	}
	return out
}()

// given is what a message gives to work on, or names, and is not said in the
// user's own words: code, quotes, addresses and files.
var given = regexp.MustCompile("(?s)\\[the user sent [^\\]]*\\]|```.*?```|`[^`]*`|«[^»]*»|“[^”]*”|\"[^\"]*\"|\\S*[/@\\\\]\\S*|\\S+\\.\\w+")

// Told is the tag that goes with each message, was the one before it;
// "" when message is too short to say and was goes on. A model answered in Italian
// and told what it was doing in English; told in general words to follow the
// user, it followed the words' own examples (31/12).
func Told(message, was string) string {
	message = strings.TrimSpace(message)
	if message == "" || message[0] == '<' { // a notice of ours
		return ""
	}
	lines := askedIn(message)
	if len(lines) == 0 {
		return ""
	}
	first := spokenIn(lines[0])
	tongue := agreed(first, spokenIn(lines[len(lines)-1]), toldIn(was))
	if tongue == "" && was != "" && len(lines) == 1 && first.words < 3 {
		return ""
	}
	return "<language>" + cmp.Or(told[tongue], "Talk to the user in the language they ask in, from your first line, also in the short ones while you work.") + "</language>"
}

// toldIn is the language the tag was tells, "" for none.
func toldIn(was string) string {
	for tongue, tag := range told {
		if strings.Contains(was, tag) {
			return tongue
		}
	}
	return ""
}

// askedIn are the lines of message with words of the user's own. What is asked
// is said first or last: between them, or after a word or two and a colon, may
// be a text to work on.
func askedIn(message string) []string {
	lines := strings.Split(strings.TrimSpace(given.ReplaceAllString(message, " ")), "\n")
	if order, text, cut := strings.Cut(lines[0], ":"); cut && len(wordsIn(order)) < 4 {
		lines = append([]string{order, text}, lines[1:]...)
	}
	return slices.DeleteFunc(lines, func(l string) bool { return len(wordsIn(l)) == 0 })
}

// agreed is the language of the first line and the last, "" when they are of
// two.
func agreed(first, last spoken, before string) string {
	tongue, other := first.tongue(before), last.tongue(before)
	switch {
	case tongue == other:
		return tongue
	case tongue == "" && first.score[other] > 0:
		return other
	case other == "" && last.score[tongue] > 0:
		return tongue
	}
	return ""
}

// spoken is how much a line is of each language, and how many words it has.
type spoken struct {
	score map[string]float64
	words int
}

func wordsIn(line string) []string {
	return strings.FieldsFunc(strings.ToLower(line), func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' && r != '’' })
}

func spokenIn(line string) spoken {
	h := spoken{score: map[string]float64{}}
	for _, w := range wordsIn(line) {
		h.words++
		w = strings.ReplaceAll(w, "’", "'")
		of := weights[w]
		if len(of) == 0 { // c'è, l'email, dell'anno
			if start, _, cut := strings.Cut(w, "'"); cut {
				of = elided[start]
			}
		}
		for _, t := range of {
			h.score[t] += 1 / float64(len(of))
		}
	}
	return h
}

// tongue is the language of the line, "" when it is not clear: one word of
// many, such as a name, says nothing. In doubt it is the one before, when the
// line may well be in it; never against what the line says.
func (h spoken) tongue(before string) string {
	tongue, best, next := "", 0.0, 0.0
	for t, n := range h.score {
		if n > best {
			tongue, best, next = t, n, best
		} else {
			next = max(next, n)
		}
	}
	if mine := h.score[before]; mine > 0 && best < 2 && mine*2 >= best {
		return before
	}
	if best < max(1, float64(h.words)/7) || best < 1.5*next {
		return ""
	}
	return tongue
}

// elided are the languages of what comes before an apostrophe.
var elided = map[string][]string{
	"dell": {"Italian"}, "all": {"Italian"}, "nell": {"Italian"}, "dall": {"Italian"}, "sull": {"Italian"}, "un": {"Italian"}, "quest": {"Italian"}, "cos": {"Italian"}, "com": {"Italian"}, "dov": {"Italian"},
	"l": {"Italian", "French"}, "c": {"Italian", "French"}, "d": {"Italian", "French"}, "j": {"French"}, "n": {"French"}, "qu": {"French"}, "s": {"French", "Italian"}, "m": {"French", "Italian"},
	"i": {"English"}, "it": {"English"}, "that": {"English"}, "what": {"English"}, "let": {"English"}, "you": {"English"}, "we": {"English"}, "can": {"English"},
}
