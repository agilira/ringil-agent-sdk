// paper_test.go: the paper a page asks for
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package camera

import (
	"fmt"
	"testing"
)

func TestPaperOf(t *testing.T) {
	const unsaid = "210x297 10 10 10 10"
	for css, want := range map[string]string{
		"":               unsaid,
		"body{margin:0}": unsaid,
		"@page{size:A5}": "148x210 10 10 10 10 asked",
		"@page { size : a4 landscape; margin: 0 }":      "297x210 0 0 0 0 asked",
		"@page{size:landscape A5;margin:1cm 20mm}":      "210x148 10 20 10 20 asked",
		"@page{size:landscape}":                         "297x210 10 10 10 10 asked",
		"@page{size:100mm 210mm;margin:3mm 4mm 5mm}":    "100x210 3 4 5 4 asked",
		"@page{size:8.5in 11in;margin:1in 2in 3in 4in}": "215.9x279.4 25.4 50.8 76.2 101.6 asked",
		"@page{size:letter;margin-left:5mm}":            "215.9x279.4 10 10 10 5 asked",
		"@page{size:10cm}":                              "100x100 10 10 10 10 asked",
		"@page{size:360px 720px;margin:10%}":            "95.25x190.5 19.05 9.525 19.05 9.525 asked",
		"@page{margin:-5mm}":                            "210x297 0 0 0 0",
		"@page{size:A5}@page{size:A3;margin:0}":         "297x420 0 0 0 0 asked",
		"@page{size:A5!important}@page{size:A3}":        "148x210 10 10 10 10 asked",
		"@page{size:A5;size:sbagliata}":                 "148x210 10 10 10 10 asked",
		"@page{size:A5 100mm}":                          unsaid,
		"@page{size:100mm 200mm landscape}":             unsaid,
		"@page{size:0 0}":                               unsaid,
		"@page{size:NaNmm Infmm}":                       unsaid,
		"@page{margin:NaN%}":                            unsaid,
		"@page{margin:Inf%}":                            unsaid,
		"@page{margin:1e308%}":                          unsaid,
		"@page{size:A5":                                 "148x210 10 10 10 10 asked",
		"@page{size:1mm 99999mm}":                       "20x2000 10 5 10 5 asked",
		"@page{size:A5;margin:200mm}":                   "148x210 100 69 100 69 asked",
		"/* @page{size:A3} */ b::after{content:'@page{size:A3}'} @page{/*x*/size:A5}": "148x210 10 10 10 10 asked",
		"@import url('x');\n@page{size:A5}":                                           "148x210 10 10 10 10 asked",
		"}@page{size:A5}":                                                             "148x210 10 10 10 10 asked",
		"@media screen{@page{size:A3}}":                                               unsaid,
		"@media print{@page{size:A5}}":                                                "148x210 10 10 10 10 asked",
		"@media only screen, print{@page{size:A5}}":                                   "148x210 10 10 10 10 asked",
		"@media not print{@page{size:A5}}":                                            unsaid,
		"@layer a{@supports (x:y){@page{size:A5}}}":                                   "148x210 10 10 10 10 asked",
		"@page :first{margin:0}@page{size:A5}":                                        "148x210 10 10 10 10 asked more",
		"@page:first{margin:0}":                                                       unsaid + " more",
		"@page copertina{size:A3}":                                                    unsaid + " more",
		"@page{@top-center{content:'x;y'}size:A5;@bottom-left{}margin:0}":             "148x210 0 0 0 0 asked more",
	} {
		p := PaperOf([]byte("<!doctype html><style>" + css + "</style><p>x"))
		got := fmt.Sprintf("%.5gx%.5g %.4g %.4g %.4g %.4g", p.Wide, p.High, p.Top, p.Right, p.Bottom, p.Left)
		if p.Asked {
			got += " asked"
		}
		if p.More {
			got += " more"
		}
		if got != want {
			t.Errorf("%s: %s, not %s", css, got, want)
		}
	}
	for page, asked := range map[string]bool{
		`<style media=screen>@page{size:A5}</style>`:         false,
		`<style media="print">@page{size:A5}</style>`:        true,
		`<style>b{}</style><p><style>@page{size:A5}</style>`: true,
		`<!-- <style>@page{size:A5}</style> -->`:             false,
		`<script>"<style>@page{size:A5}</style>"</script>`:   false,
		`<style></style><STYLE>@PAGE{SIZE:A5}</STYLE>`:       true,
	} {
		if PaperOf([]byte(page)).Asked != asked {
			t.Error(page)
		}
	}
}

func FuzzPaperOf(f *testing.F) {
	f.Add("@page{size:A5;@top-left{}margin:1%}")
	f.Add("@media print{@page:first{'\\")
	f.Fuzz(func(t *testing.T, css string) {
		p := PaperOf([]byte("<style>" + css))
		if !(p.Wide >= minPaper && p.Wide <= maxPaper && p.High >= minPaper && p.High <= maxPaper && p.Wide-p.Left-p.Right > minInside-1 && p.High-p.Top-p.Bottom > minInside-1) {
			t.Errorf("%+v", p)
		}
	})
}

func TestDrawingPaper(t *testing.T) {
	for root, want := range map[string]string{
		`width="210mm" height="297mm" viewBox="0 0 100 100"`: "210x297",
		`viewBox="0 0 960 480"`:                              "254x127",
		`viewBox="0,0,960,480" width="100%"`:                 "254x127",
		`viewBox="0 0 2 1" width="10cm"`:                     "100x50",
		`viewBox="0 0 2 1" height="960"`:                     "508x254",
		`width="960" height="480px"`:                         "254x127",
		`viewBox="0 0 24 24"`:                                "20x20",
		`viewBox="0 0 96000 48000"`:                          "2000x1000",
		`viewBox="0 0 1 100000"`:                             "20x2000",
		`viewBox="0 0 0 -1" width="NaN" height="Inf"`:        "79.375x39.688",
		`width="1e-308" height="100"`:                        "79.375x26.458",
		`width="1e5" viewBox="0 0 1e-308 1"`:                 "2000x20",
		``:                                                   "79.375x39.688",
	} {
		p := drawingPaper([]byte(`<?xml version="1.0" encoding="latin1"?><!DOCTYPE svg><!-- <b width="1"> --><svg ` + root + `><g width="5" height="5"/>`))
		if got := fmt.Sprintf("%.5gx%.5g", p.Wide, p.High); got != want || !p.Asked || p.Top+p.Left != 0 {
			t.Errorf("%s: %s, not %s", root, got, want)
		}
	}
}
