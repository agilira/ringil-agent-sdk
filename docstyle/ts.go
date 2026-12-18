// ts.go: the style for the app, in TypeScript, from these types
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package docstyle

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

// TypeScript is the style's types, default, typeface and bounds for the
// app (app/src/docstyle.gen.ts): written from the Go types, never by
// hand, so that the two cannot drift (a test compares them); as the
// app's formatter writes it, so that it never flags it.
func TypeScript() string {
	var b strings.Builder
	b.WriteString("// Code generated from docstyle (go test ./docstyle -update). DO NOT EDIT.\n\n")
	writeInterface(&b, reflect.TypeFor[Style](), map[reflect.Type]bool{})
	def, _ := json.MarshalIndent(Default(), "", "  ")
	fmt.Fprintf(&b, "export const defaultStyle: Style = %s;\n\n", tsObject(string(def)))
	fmt.Fprintf(&b, "export const defaultTypeface = %q;\n", DefaultTypeface)
	fmt.Fprintf(&b, "export const codeTypeface = %q;\n\n", CodeTypeface)
	fmt.Fprintf(&b, "export const minContrast = %v;\nexport const minLargeContrast = %v;\nexport const minColumnMM = %v;\n", minContrast, minLarge, minColumn)
	return b.String()
}

// writeInterface writes t's interface after those of its fields' types.
func writeInterface(b *strings.Builder, t reflect.Type, done map[reflect.Type]bool) {
	if done[t] {
		return
	}
	done[t] = true
	for f := range t.Fields() {
		if f.Type.Kind() == reflect.Struct {
			writeInterface(b, f.Type, done)
		}
	}
	fmt.Fprintf(b, "export interface %s {\n", t.Name())
	for f := range t.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if d := bounds(f.Tag); d != "" {
			fmt.Fprintf(b, "  /** %s */\n", d)
		}
		fmt.Fprintf(b, "  %s?: %s;\n", name, tsType(f))
	}
	b.WriteString("}\n\n")
}

func tsType(f reflect.StructField) string {
	if enum, ok := f.Tag.Lookup("enum"); ok {
		return `"` + strings.ReplaceAll(enum, ",", `" | "`) + `"`
	}
	switch f.Type.Kind() {
	case reflect.Struct:
		return f.Type.Name()
	case reflect.Bool:
		return "boolean"
	case reflect.Float64, reflect.Int:
		return "number"
	default:
		return "string"
	}
}

// bounds is a field's description and bounds, as a doc comment.
func bounds(tag reflect.StructTag) string {
	parts := []string{}
	if d := tag.Get("desc"); d != "" {
		parts = append(parts, d)
	}
	lo, hasLo := tag.Lookup("min")
	hi, hasHi := tag.Lookup("max")
	switch {
	case hasLo && hasHi:
		parts = append(parts, "From "+lo+" to "+hi+".")
	case hasHi:
		parts = append(parts, "At most "+hi+".")
	}
	return strings.Join(parts, " ")
}

// tsObject is indented JSON written as the app's formatter writes an
// object: keys bare (they are all names) and a comma after every entry,
// the last one too.
func tsObject(json string) string {
	lines := strings.Split(json, "\n")
	for i, l := range lines {
		if k, rest, ok := strings.Cut(l, "\": "); ok {
			indent := l[:len(l)-len(strings.TrimLeft(l, " "))]
			lines[i] = indent + strings.TrimPrefix(strings.TrimLeft(k, " "), "\"") + ": " + rest
		}
		if i+1 < len(lines) && strings.HasPrefix(strings.TrimLeft(lines[i+1], " "), "}") &&
			!strings.HasSuffix(lines[i], "{") && !strings.HasSuffix(lines[i], ",") {
			lines[i] += ","
		}
	}
	return strings.Join(lines, "\n")
}
