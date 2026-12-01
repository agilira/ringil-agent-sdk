// modelname.go: one model under the names vendors and routers give it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package modelname matches a model's name as its provider writes it to
// the name a list keeps it under: OpenRouter's "anthropic/claude-opus-5.5"
// is Anthropic's "claude-opus-5-5".
package modelname

import "strings"

// Normal is the form a list stores names in: lower case, dots as dashes
// ("grok-4.7" is "grok-4-7").
func Normal(name string) string {
	return strings.ReplaceAll(strings.ToLower(name), ".", "-")
}

// Own is name without a router's vendor prefix ("anthropic/x" is "x").
func Own(name string) string {
	return name[strings.LastIndexByte(name, '/')+1:]
}

// Candidates are the names to look name up under, in order: as it is,
// without a date suffix ("x-ai/grok-4-20250709" is "x-ai/grok-4"), then
// the same without a router's vendor prefix; each also in normal form.
func Candidates(name string) []string {
	out := withoutDate(name, nil)
	if own := Own(name); own != name {
		out = withoutDate(own, out)
	}
	return out
}

// withoutDate appends name and, when it ends in a date, name without it,
// each as it is and normal.
func withoutDate(name string, out []string) []string {
	out = append(out, name, Normal(name))
	if base, ok := strings.CutSuffix(name, DateSuffix(Own(name))); ok && base != name && Own(base) != "" {
		out = append(out, base, Normal(base))
	}
	return out
}

// DateSuffix returns the "-YYYYMMDD" or "-YYYY-MM-DD" at the end of name,
// or "".
func DateSuffix(name string) string {
	for _, shape := range []string{"-dddddddd", "-dddd-dd-dd"} {
		if len(name) <= len(shape) {
			continue
		}
		if tail := name[len(name)-len(shape):]; matches(tail, shape) {
			return tail
		}
	}
	return ""
}

func matches(s, shape string) bool {
	for i := range len(shape) {
		if shape[i] == 'd' && (s[i] < '0' || s[i] > '9') || shape[i] == '-' && s[i] != '-' {
			return false
		}
	}
	return true
}
