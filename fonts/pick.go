// pick.go: Google's families chosen by what they look like, in pairs
//
// A model names from memory the typefaces it has seen most, or some that do
// not exist (27/12, Antonio: never left to hope). It is given real ones
// instead: a title's and a text's that go together, by the character
// Google's own people gave each family.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package fonts

import (
	"cmp"
	"maps"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// moods are what may be asked for, by the tags of Google's that make each,
// and how much.
var moods = map[string]map[string]float64{
	"elegant":      {"sophisticated": 1, "serif didone": .95, "serif old style garalde": .9, "serif modern": .85, "script formal": .7},
	"professional": {"business": 1, "competent": .9},
	"calm":         {"calm": 1, "sincere": .8},
	"friendly":     {"sans rounded": .9, "happy": .8, "sincere": .8},
	"playful":      {"playful": .9, "childlike": .9, "cute": 1},
	"bold":         {"loud": .9, "serif fat face": .9, "excited": .8, "active": .8},
	"vintage":      {"vintage": .9, "art deco": 1, "woodtype": .9, "slab clarendon": .9},
	"classic":      {"serif transitional": .9, "serif old style garalde": 1, "serif scotch": 1, "serif humanist venetian": .9},
	"modern":       {"sans geometric": .95, "sans neo grotesque": .85, "innovative": 1},
	"futuristic":   {"futuristic": 1, "techno": .9},
	"rugged":       {"rugged": .9, "stencil": .9, "distressed": .8},
	"artistic":     {"artistic": 1, "fancy": .8},
	"handmade":     {"script handwritten": 1, "script informal": .9, "brush": .9},
}

// Moods are what may be asked for, in order.
func Moods() []string { return slices.Sorted(maps.Keys(moods)) }

// Scripts are the alphabets a family may be asked to have, most first.
func Scripts() []string {
	n := map[string]int{}
	for _, e := range entries() {
		for _, s := range e.Scripts {
			n[s]++
		}
	}
	maps.DeleteFunc(n, func(_ string, n int) bool { return n < 8 })
	return slices.SortedFunc(maps.Keys(n), func(a, b string) int { return cmp.Or(n[b]-n[a], strings.Compare(a, b)) })
}

// Pair is a title's family and a text's that go together: the page's
// <link> for both, and the CSS name of each with what stands in for it.
type Pair struct {
	Title, Text           Family
	Link                  string
	TitleStack, TextStack string
	// TitleWeights are those the link asks for the title, TitleWeight the
	// one its headings take: the bold a browser gives them, when it has none,
	// is made up from the regular, and smears it.
	TitleWeights []int
	TitleWeight  int
}

// Need is what a page is to look like.
type Need struct {
	Moods  []string // of Moods, the first counting most
	Script string   // of Scripts, "" latin
	Skip   int      // pairs already seen
}

// pairsAtOnce is how many pairs are given.
const pairsAtOnce = 6

// Pairs are the pairs that suit n best, no title twice.
func Pairs(n Need) []Pair {
	script := cmp.Or(n.Script, "latin")
	titles, texts := ranked(n, script, titleScore), ranked(n, script, textScore)
	if script != "latin" { // few have it: past those of the mood, the others
		for _, t := range ranked(Need{}, script, titleScore) {
			if !slices.ContainsFunc(titles, func(x scoredEntry) bool { return x.Family == t.Family }) {
				t.score -= 100
				titles = append(titles, t)
			}
		}
	}
	if len(texts) == 0 {
		return nil
	}
	used := map[string]int{}
	var out []Pair
	want := max(n.Skip, 0) + pairsAtOnce
	for _, t := range mixed(titles, want) {
		text := beside(t, texts, used)
		used[text.Family]++
		out = append(out, pairOf(t, text))
	}
	return out[min(max(n.Skip, 0), len(out)):]
}

// scoredEntry is a family and how much it suits.
type scoredEntry struct {
	entry
	score float64
}

// mostUsed is how many families, the most used, are chosen among: past
// them many are drawn badly, or cannot be read.
const mostUsed = 1200

// ranked are the families that have script, those that suit most first.
func ranked(n Need, script string, score func(e entry, mood float64) float64) []scoredEntry {
	var out []scoredEntry
	all := entries()
	for i, e := range all[:min(mostUsed, len(all))] {
		if !slices.Contains(e.Scripts, script) || (script == "latin" && e.Of != "") || strings.HasPrefix(e.Family, "Noto ") && script == "latin" {
			continue
		}
		s := score(e, suits(e, n.Moods))
		if s <= 0 {
			continue
		}
		// what is used more is better made: gently, or all pages would
		// have the same five
		out = append(out, scoredEntry{e, s - 5*math.Log2(1+float64(i)/60)})
	}
	slices.SortStableFunc(out, func(a, b scoredEntry) int { return cmp.Compare(b.score, a.score) })
	return out
}

// suits is how much a family has of the moods, of 100: the first counts
// twice the others.
func suits(e entry, asked []string) float64 {
	var sum, of float64
	for i, m := range asked {
		weight, best := 1.0, 0.0
		if i == 0 {
			weight = 2
		}
		for tag, much := range moods[m] {
			best = max(best, float64(e.Tags[tag])*much)
		}
		sum, of = sum+best*weight, of+weight
	}
	if of == 0 {
		return 50
	}
	return sum / of
}

// cuts are the families cut for one use, a caption or a narrow column.
var cuts = []string{" Caption", " Condensed", " Narrow", " Text", " Subhead", " Decorative", " Guides", " Mono", " Quran"}

func isCut(e entry) bool {
	if e.Of == "" && strings.HasSuffix(e.Family, " SC") { // small capitals; of a Chinese one, its alphabet
		return true
	}
	return slices.ContainsFunc(cuts, func(c string) bool { return strings.Contains(e.Family+" ", c+" ") })
}

// titleScore: of the mood asked, or it is no title of it.
func titleScore(e entry, mood float64) float64 {
	if mood < 40 || len(e.Upright) == 0 || (isCut(e) && !strings.HasSuffix(e.Family, " Condensed")) {
		return 0
	}
	return mood
}

// textScore: a text is read long, so its family is a plain one with a
// true bold, an italic if it can; the mood only leans it.
func textScore(e entry, mood float64) float64 {
	if (e.Kind != "sans" && e.Kind != "serif") || isCut(e) || !e.has(textLow) || !e.has(textHigh) {
		return 0
	}
	for _, tiring := range []string{"loud", "rugged", "futuristic", "vintage", "serif didone", "serif fat face", "sans glyphic"} {
		if e.Tags[tiring] > 50 {
			return 0
		}
	}
	s := 45 + mood/4
	if len(e.Italic) > 0 {
		s += 12
	}
	return s + float64(max(e.Tags["calm"], e.Tags["competent"], e.Tags["easy reading"]))/8
}

// has: the family has that upright weight, drawn.
func (e entry) has(weight int) bool {
	return slices.Contains(e.Upright, weight) || (len(e.Axis) == 2 && e.Axis[0] <= weight && weight <= e.Axis[1])
}

// mixed are the first n titles, no more than half of a kind in each lot
// while others are there.
func mixed(titles []scoredEntry, n int) []entry {
	var out []entry
	left := slices.Clone(titles)
	for len(out) < n && len(left) > 0 {
		lot := out[len(out)/pairsAtOnce*pairsAtOnce:]
		i := slices.IndexFunc(left, func(t scoredEntry) bool {
			same := 0
			for _, o := range lot {
				if o.Kind == t.Kind {
					same++
				}
			}
			return same < pairsAtOnce/2 && t.score > left[0].score-12
		})
		i = max(i, 0)
		out = append(out, left[i].entry)
		left = slices.Delete(left, i, i+1)
	}
	return out
}

// beside is the text's family for title: of the other kind when the title
// is a serif or a sans, never one given already twice while others are.
func beside(title entry, texts []scoredEntry, used map[string]int) entry {
	best, top := texts[0].entry, math.Inf(-1)
	for _, t := range texts {
		s := t.score - float64(used[t.Family])*9
		if t.Family == title.Family {
			continue
		}
		if t.Kind == title.Kind {
			s -= 40
		}
		if s > top {
			best, top = t.entry, s
		}
	}
	return best
}

func pairOf(title, text entry) Pair {
	weights := title.titleWeights()
	heading := weights[0]
	if slices.Contains(weights, textHigh) {
		heading = textHigh
	}
	return Pair{
		Title: Family{title.Family, title.Kind, SourceGoogle}, Text: Family{text.Family, text.Kind, SourceGoogle},
		Link:       `<link href="https://fonts.googleapis.com/css2?family=` + inLink(title.styled(numbers(weights), false, nil)) + "&family=" + inLink(text.bodyRequest()) + `&display=swap" rel="stylesheet">`,
		TitleStack: stack(title), TextStack: stack(text), TitleWeights: weights, TitleWeight: heading,
	}
}

// inLink is a family's request in an address, as Google's pages write it.
func inLink(request string) string {
	return strings.NewReplacer("%3A", ":", "%2C", ",", "%40", "@", "%3B", ";").Replace(url.QueryEscape(request))
}

// titleWeights are the regular, the bold and the heaviest a title has.
func (e entry) titleWeights() []int {
	var out []int
	for _, w := range []int{textLow, textHigh, 900} {
		if e.has(w) {
			out = append(out, w)
		}
	}
	if len(out) == 0 {
		out = []int{nearest(e.Upright)}
	}
	return out
}

// bodyRequest is a text's request: regular and bold, and an italic.
func (e entry) bodyRequest() string {
	up := []string{strconv.Itoa(textLow), strconv.Itoa(textHigh)}
	return e.styled(up, slices.Contains(e.Italic, textLow), up[:1])
}

var standIns = map[string]string{"serif": "Georgia, serif", "sans": "system-ui, sans-serif", "mono": "ui-monospace, monospace", "handwriting": "cursive", "display": "system-ui, sans-serif"}

func stack(e entry) string { return "'" + e.Family + "', " + standIns[e.Kind] }
