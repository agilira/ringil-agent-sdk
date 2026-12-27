// unlisted.go: what Google Fonts gives and its catalog does not list
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package fonts

import "slices"

// kindIcon is a font of icons: each drawn by its name, in an element of
// the family's class.
const kindIcon = "icon"

var (
	regular  = []int{400}
	sources  = []int{200, 300, 400, 600, 700, 900}
	symbols  = []string{"FILL", "GRAD", "opsz"}
	unlisted = []entry{
		// the older families, under the name they had: pages ask for them
		{Family: "Open Sans Condensed", Kind: "sans", Upright: []int{300, 700}, Italic: []int{300}},
		{Family: "Source Sans Pro", Kind: "sans", Upright: sources, Italic: sources},
		{Family: "Source Serif Pro", Kind: "serif", Upright: sources, Italic: sources},
		{Family: "Muli", Kind: "sans", Upright: []int{200, 300, 400, 500, 600, 700, 800, 900}, Italic: []int{200, 300, 400, 500, 600, 700, 800, 900}, Axis: []int{200, 900}},
		{Family: "Droid Sans", Kind: "sans", Upright: []int{400, 700}},
		{Family: "Droid Serif", Kind: "serif", Upright: []int{400, 700}, Italic: []int{400, 700}},
		{Family: "Droid Sans Mono", Kind: "mono", Upright: regular},
		{Family: "Baloo", Kind: "display", Upright: regular},
		{Family: "Material Icons", Kind: kindIcon, Upright: regular},
		{Family: "Material Icons Outlined", Kind: kindIcon, Upright: regular},
		{Family: "Material Icons Round", Kind: kindIcon, Upright: regular},
		{Family: "Material Icons Sharp", Kind: kindIcon, Upright: regular},
		{Family: "Material Icons Two Tone", Kind: kindIcon, Upright: regular},
		{Family: "Material Symbols", Kind: kindIcon, Upright: regular, Axis: []int{100, 700}, Axes: symbols},
		{Family: "Material Symbols Outlined", Kind: kindIcon, Upright: regular, Axis: []int{100, 700}, Axes: symbols},
		{Family: "Material Symbols Rounded", Kind: kindIcon, Upright: regular, Axis: []int{100, 700}, Axes: symbols},
		{Family: "Material Symbols Sharp", Kind: kindIcon, Upright: regular, Axis: []int{100, 700}, Axes: symbols},
	}
)

// lookupUnlisted is the unlisted family of that name, or folder.
func lookupUnlisted(name string) (entry, bool) {
	i := slices.IndexFunc(unlisted, func(e entry) bool { return e.Family == name || slugOf(e.Family) == name })
	if i < 0 {
		return entry{}, false
	}
	return unlisted[i], true
}

// class is the CSS of an icon family's class, as Google gives it with the
// font; "" of the others.
func (e entry) class() string {
	if e.Kind != kindIcon {
		return ""
	}
	return "." + slugOf(e.Family) + "{font-family:'" + e.Family + "';font-weight:normal;font-style:normal;font-size:24px;line-height:1;letter-spacing:normal;text-transform:none;display:inline-block;white-space:nowrap;word-wrap:normal;direction:ltr;-webkit-font-feature-settings:'liga';-webkit-font-smoothing:antialiased}\n"
}
