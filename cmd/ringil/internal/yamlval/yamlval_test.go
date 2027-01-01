// yamlval_test.go: a file written by hand may hold anything
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package yamlval

import (
	"slices"
	"testing"
)

func TestValues(t *testing.T) {
	section := map[string]interface{}{"a": 1}
	for _, c := range []struct {
		v     interface{}
		size  int
		text  string
		texts []string
	}{
		{nil, 0, "", nil}, {"a", 0, "a", nil}, {3, 0, "", nil}, {true, 0, "", nil}, {section, 1, "", nil},
		{[]interface{}{"a", 111, int64(222), uint64(333), true, 1.5, nil, section, ""}, 0, "", []string{"a", "111", "222", "333", ""}},
	} {
		if m, s, l := Map(c.v), Text(c.v), Texts(c.v); len(m) != c.size || s != c.text || !slices.Equal(l, c.texts) {
			t.Errorf("%v: %v %q %q", c.v, m, s, l)
		}
	}
}
