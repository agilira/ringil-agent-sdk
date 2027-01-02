// found.go: what is done in a page, and what came of it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package camera

import (
	"fmt"
	"strings"
)

// maxSaid bounds each list a page answers with.
const maxSaid = 16

// Step is one thing the user of a page does.
type Step struct {
	Do    string `json:"do" enum:"click,type,press,scroll,wait" desc:"click on something; type in a field, in place of what it has (or choose in a list, or set a slider or a date); press a key, or keys held together (Ctrl+z); scroll; wait"`
	On    string `json:"on,omitempty" desc:"What on: its words as the user reads them (Save, or a field's label) or a CSS selector (#total). None for wait, for scroll to a place, or for a key given to what has the focus"`
	Value string `json:"value,omitempty" desc:"For type, the text; for press, the key (a letter, Enter, Tab, Escape, Space, ArrowLeft, ...); for scroll, top, bottom or pixels; for wait, milliseconds, up to 600000: they pass at once"`
}

// pageFound is what camera_try.js says of a page: the errors of its
// scripts, what it asked the web for, what is hard to read, and what each
// step did.
type pageFound struct {
	Errors, Asked, Seems []string
	Did                  []stepDid
	// Pages is how many a page printed has, 0 when not known.
	Pages int
	// Softened are the things whose filter (blur, shadow) is not in the print.
	Softened int
	// Columns are the texts in columns (CSS columns) printed in one.
	Columns int
	// Cut is what a page printed has past its paper, in a part that scrolls, or
	// closed.
	Cut []string
	// Sizes are those of an Office file's pages, in points, each at the top
	// left of its sheet.
	Sizes [][2]float64
}

type stepDid struct {
	Failed, Told      string
	Now, Gone, Errors []string
	More              int
}

// wrong is what of the page has to be corrected.
func (p pageFound) wrong() string {
	said := ""
	for _, x := range []struct {
		what string
		list []string
	}{
		{"Errors of its scripts", p.Errors},
		{"It asks for what it does not get here (nothing comes from the web: put it in the page, or in a file of its folder; Google Fonts by the <link> their site gives)", p.Asked},
		{"To look at", p.Seems},
	} {
		if len(x.list) > 0 {
			said += "\n" + x.what + ":\n- " + few(x.list, "\n- ")
		}
	}
	return said
}

// few is list joined by sep: a page may answer in the place of the script
// that looks at it, so what it says is bounded here (audit 27/12: two
// megabytes went to the model).
func few(list []string, sep string) string {
	out := make([]string, 0, maxSaid)
	for _, s := range list[:min(len(list), maxSaid)] {
		out = append(out, clipped(s, 400))
	}
	return strings.Join(out, sep)
}

// clipped is s, of most letters at most.
func clipped(s string, most int) string {
	if len(s) <= most {
		return s
	}
	if r := []rune(s); len(r) > most {
		return string(r[:most]) + "…"
	}
	return s
}

// did is what came of steps, one by one.
func (p pageFound) did(steps []Step) string {
	if len(steps) == 0 {
		return ""
	}
	said := "\nThe steps, and what each changed in the page:"
	for i, d := range p.Did[:min(len(p.Did), len(steps))] {
		said += fmt.Sprintf("\n%d. %s: %s", i+1, steps[i], d)
	}
	if n := len(p.Did); n < len(steps) {
		said += fmt.Sprintf("\nThe steps from %d on were not done.", n+1)
	}
	return said
}

func (s Step) String() string {
	out := s.Do
	if s.On != "" {
		out += fmt.Sprintf(" on %q", clipped(s.On, 80))
	}
	if s.Value != "" {
		out += fmt.Sprintf(" %q", clipped(s.Value, 80))
	}
	return out
}

func (d stepDid) String() string {
	if d.Failed != "" {
		failed := "NOT DONE, " + clipped(d.Failed, 1200)
		if len(d.Errors) > 0 {
			failed += "; ERROR " + few(d.Errors, " | ")
		}
		return failed
	}
	var said []string
	if len(d.Now) > 0 {
		now := "now " + few(d.Now, " | ")
		if d.More > 0 {
			now += fmt.Sprintf(" (and %d more lines)", d.More)
		}
		said = append(said, now)
	}
	if len(d.Gone) > 0 {
		said = append(said, "no more "+few(d.Gone, " | "))
	}
	if d.Told != "" {
		said = append(said, clipped(d.Told, 600))
	}
	if len(d.Errors) > 0 {
		said = append(said, "ERROR "+few(d.Errors, " | "))
	}
	if len(said) == 0 {
		return "no words changed"
	}
	return strings.Join(said, "; ")
}
