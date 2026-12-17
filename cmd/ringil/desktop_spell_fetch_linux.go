//go:build desktop && linux && cgo && !gtk3 && !purego

// desktop_spell_fetch_linux.go: a language picked in the menu without its
// dictionary is fetched (fetchDict), once at a time, into the user's own
// folder, where Enchant finds it; then it is the one in use. Apart from
// desktop_spell_linux.go: a file with an export may declare C, not
// define it.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

/*
#include <stdlib.h>
void ringil_lang_ready(char *code);
*/
import "C"

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// fetching: the languages on their way.
var fetching sync.Map

//export ringilFetchLang
func ringilFetchLang(c *C.char) {
	l, ok := spellLangOf(C.GoString(c))
	if !ok || l.path == "" {
		return
	}
	if _, busy := fetching.LoadOrStore(l.code, true); busy {
		return
	}
	go func() {
		defer fetching.Delete(l.code)
		cfg, err := os.UserConfigDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, "ringil: the", l.en, "dictionary was not fetched:", err)
			return
		}
		dir := filepath.Join(cfg, "enchant", "hunspell")
		if err := fetchDict(context.Background(), dictSource, l, dir); err != nil {
			fmt.Fprintln(os.Stderr, "ringil: the", l.en, "dictionary was not fetched:", err)
			return
		}
		application.InvokeAsync(func() {
			cc := C.CString(l.code)
			defer C.free(unsafe.Pointer(cc))
			C.ringil_lang_ready(cc)
		})
	}()
}
