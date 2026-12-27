// check_test.go: tests of check.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package fonts

import (
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	const at = `<link rel=stylesheet href="https://fonts.googleapis.com/css2?`
	for page, want := range map[string]string{
		at + `family=Lora:ital,wght@0,400;0,700;1,400&amp;family=Inter:wght@300..800&display=swap"><style>body{font-family:'Inter',sans-serif}h1{font:700 3rem/1.1 "Lora",serif}</style>`: "",
		at + `family=Playfair+Dispaly:wght@700">`:                                        "did you mean Playfair Display?",
		at + `family=Zzyzx+Qwrt+Nonna">`:                                                 "choose one with pick_fonts",
		at + `family=Pacifico:wght@400;700">`:                                            "Pacifico has no 700: it has 400, no italic.",
		at + `family=Oswald:ital,wght@0,400;1,400">`:                                     "Oswald has no italic 400: it has 200..700, no italic.",
		at + `family=Oswald:ital@0;1">`:                                                  "Oswald has no italic.",
		at + `family=Inter:wght@300..950">`:                                              "Inter has no 300..950",
		at + `family=Inter%3awght%40400%3b700"><style>body{font-family:'Inter'}</style>`: "",
		at + `family=Lora:wght@700;400">`:                                                "",
		at + `family=Lora:wght@400;400">`:                                                "400 twice",
		at + `family=Lora:400,700">`:                                                     "the old way",
		at + `family=Lora:ital,wght@400;700">`:                                           "each has 2 values",
		at + `family=Lora:opsz,wght@8..60,400">`:                                         "no axis opsz",
		at + `family=Fraunces:opsz,wght@9..144,400">`:                                    "",
		at + `family=Source+Sans+Pro:wght@300">`:                                         "",
		at + `family=Material+Symbols+Outlined:opsz,wght,FILL,GRAD@24,400,0,0"><i class="material-symbols-outlined">home</i>`: "",
		`<link href="https://fonts.googleapis.com/icon?family=Material+Icons"><i class="x material-icons">home</i>`:           "",
		`<i class="material-icons md-18">home</i>`:                                                                                                 "Material Icons is used and never asked for",
		at + `family=Open+Sans+Condensed:wght@300">`:                                                                                               "",
		`<link href="https://fonts.googleapis.com/css?family=Lora:400,700|Intre">`:                                                                 "did you mean Inter?",
		"<link href=\"https://fonts.googleapis.com/css2?family=Lora&\n  family=Inter\"><p style='font-family:Inter'>":                              "",
		`<style>@import url("https://fonts.googleapis.com/css2?family=Lora");h1{font-family:Lora}</style>`:                                         "",
		`<style>h1{font-family:"Playfair Display",serif}</style>`:                                                                                  "Playfair Display is used and never asked for",
		`<style>:root{--font-title:'Lora',serif}</style>`:                                                                                          "Lora is used",
		`<style>:root{--heading:'Lora',serif;--name:Inter}</style>`:                                                                                "Lora is used",
		`<style>h1{font:italic 700 clamp(2rem,5vw,4rem)/1 lora,serif}</style>`:                                                                     "Lora is used",
		`<style>h1{font-family:Lora !important}</style>`:                                                                                           "Lora is used",
		`<style>h1{font-family:var(--x,'Lora',serif)}</style>`:                                                                                     "Lora is used",
		`<p style="font-family:Lora" class="x">`:                                                                                                   "Lora is used",
		`<svg><text font-family="Lora">x</text></svg>`:                                                                                             "Lora is used",
		`<style>@font-face{font-family:"Lora";src:url(a.woff2)}h1{font-family:Lora}</style>`:                                                       "",
		`<style>body{font-family:system-ui,Inter,sans-serif}p{font-family:Georgia,serif}</style>`:                                                  "",
		`<style>body{font-family:var(--x)}</style><p>Lora is a font: Inter too`:                                                                    "",
		`<style>/* h1{font-family:'Lora',serif} */</style><!-- ` + at + `family=Zz"> -->`:                                                          "",
		`<pre><code>body{font-family:'Lora',serif}</code></pre><p>Font: 12px Lora, or not`:                                                         "",
		"<style>h1{font-family:Lora}</style><script>l.href=`https://fonts.googleapis.com/css2?family=${n}`;new FontFace('Lora','url(a)')</script>": "",
	} {
		got := strings.Join(Check(page), "\n")
		if (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%s\n\tsays %q, not %q", page, got, want)
		}
	}
	if n := len(Check(strings.Repeat(at+`family=Aaa">`, 3) + at + "family=B1&family=B2&family=B3&family=B4&family=B5&family=B6&family=B7&family=B8&family=B9\">")); n != maxWrong {
		t.Errorf("%d said, not %d", n, maxWrong)
	}
}
