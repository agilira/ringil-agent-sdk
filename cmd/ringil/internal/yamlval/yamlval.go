// yamlval.go: what ringil.yaml holds, before it has a type
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package yamlval reads the values of ringil.yaml as its writer gives them,
// before they have a type: what is not of the kind asked for is none.
package yamlval

import (
	"fmt"
	"slices"
)

// Map is v when it is a section, else an empty one.
func Map(v interface{}) map[string]interface{} {
	m, _ := v.(map[string]interface{})
	return m
}

// Text is v when it is text, else "".
func Text(v interface{}) string {
	s, _ := v.(string)
	return s
}

// Texts is a list of strings as the writer gives it; numbers are
// their text (owners: [111, 222], as the loader accepts them: dropped, the
// setup lost them, audit 22/11).
func Texts(v interface{}) []string {
	items, _ := v.([]interface{})
	var out []string
	for _, item := range items {
		switch x := item.(type) {
		case string:
			out = append(out, x)
		case int, int64, uint64:
			out = append(out, fmt.Sprint(x))
		}
	}
	return out
}

// Union is a with what b has more, in order.
func Union(a, b []string) []string {
	out := append([]string(nil), a...)
	for _, v := range b {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// OrNil is list as it is written: none removes the key.
func OrNil(list []string) interface{} {
	if len(list) == 0 {
		return nil
	}
	return list
}
