//go:build desktop && linux && cgo && !gtk3 && !purego

// desktop_frame_linux.go: the window's frame on Linux
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

/*
#cgo pkg-config: gtk4
#include <gtk/gtk.h>

// ringil_empty_titlebar gives the window an empty titlebar: GTK still
// draws its frame (the shadow, and the borders that resize it), and the app
// draws the title bar inside.
static void ringil_empty_titlebar(void *window) {
	GtkWidget *bar = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 0);
	gtk_widget_set_visible(bar, FALSE); // no room for it: the theme gives a titlebar a height
	gtk_window_set_titlebar(GTK_WINDOW(window), bar);
	// the four corners alike, as GNOME's own apps (the theme rounds only
	// the top ones of a window with a titlebar): the content cut to them
	GtkCssProvider *css = gtk_css_provider_new();
	gtk_css_provider_load_from_string(css,
		"window.ringil-window:not(.maximized):not(.fullscreen):not(.tiled):not(.tiled-top):not(.tiled-bottom):not(.tiled-left):not(.tiled-right),"
		"window.ringil-window:not(.maximized):not(.fullscreen):not(.tiled):not(.tiled-top):not(.tiled-bottom):not(.tiled-left):not(.tiled-right) > *"
		" { border-radius: 12px; }"); // square when it fills the screen or a side of it
	gtk_style_context_add_provider_for_display(gtk_widget_get_display(GTK_WIDGET(window)),
		GTK_STYLE_PROVIDER(css), GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);
	g_object_unref(css);
	gtk_widget_add_css_class(GTK_WIDGET(window), "ringil-window");
	gtk_widget_set_overflow(GTK_WIDGET(window), GTK_OVERFLOW_HIDDEN);
}
*/
import "C"

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// framelessOption: on Linux the window keeps GTK's frame (a frameless
// one has no shadow, and is lost on the screen), with an empty titlebar.
const framelessOption = false

// ownTitleBar empties the window's titlebar, before it is shown (GTK
// takes a titlebar only then): on the main thread. False while GTK has
// not made the window yet.
func ownTitleBar(w *application.WebviewWindow) bool {
	done := false
	application.InvokeSync(func() {
		if p := w.NativeWindow(); p != nil {
			C.ringil_empty_titlebar(unsafe.Pointer(p))
			done = true
		}
	})
	return done
}
