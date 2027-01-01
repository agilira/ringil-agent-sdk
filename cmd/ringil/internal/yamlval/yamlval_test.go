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

func TestUnion(t *testing.T) {
	room := []string{"b", "a", "x"} // a list with room after it is not written past its end
	if got := Union(room[:2], []string{"a", "c", "c"}); !slices.Equal(got, []string{"b", "a", "c"}) || room[2] != "x" {
		t.Errorf("%q, from %q", got, room)
	}
}

func TestOrNil(t *testing.T) {
	if OrNil(nil) != nil || OrNil([]string{}) != nil {
		t.Error("none is written")
	}
	if got, ok := OrNil([]string{"a"}).([]string); !ok || !slices.Equal(got, []string{"a"}) {
		t.Errorf("%v", got)
	}
}
