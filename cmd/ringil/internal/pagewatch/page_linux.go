//go:build desktop && linux && cgo && !gtk3 && !purego

// page_linux.go: the window's page watched by WebKitGTK
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pagewatch

/*
#cgo pkg-config: gtk4 webkitgtk-6.0
#include <gtk/gtk.h>
#include <webkit/webkit.h>

extern void ringilPageFell(void);
extern void ringilAsked(void);

static WebKitWebView *ringil_page;

static void ringil_page_fell(WebKitWebView *v, WebKitWebProcessTerminationReason why, gpointer d) {
	ringilPageFell();
}

static WebKitWebView *ringil_page_in(GtkWidget *w) {
	if (WEBKIT_IS_WEB_VIEW(w)) return WEBKIT_WEB_VIEW(w);
	for (GtkWidget *c = gtk_widget_get_first_child(w); c; c = gtk_widget_get_next_sibling(c)) {
		WebKitWebView *v = ringil_page_in(c);
		if (v) return v;
	}
	return NULL;
}

static void ringil_page_watch(void *window) {
	ringil_page = ringil_page_in(GTK_WIDGET(window));
	if (!ringil_page) return;
	g_object_add_weak_pointer(G_OBJECT(ringil_page), (gpointer *)&ringil_page);
	g_signal_connect(ringil_page, "web-process-terminated", G_CALLBACK(ringil_page_fell), NULL);
}

static gboolean ringil_asked(gpointer d) {
	ringilAsked();
	return G_SOURCE_REMOVE;
}

// before the window's drawing, which on a slow computer may never leave
// its turn to what merely waits for the thread to be idle
static void ringil_ask(void) {
	g_idle_add_full(G_PRIORITY_DEFAULT, ringil_asked, NULL, NULL);
}

static void ringil_page_end(void) {
	if (ringil_page) webkit_web_view_terminate_web_process(ringil_page);
}
*/
import "C"

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Watch has fell told, on the window's thread, when the process of the
// window's page ends: it returns at once.
func Watch(w *application.WebviewWindow, fell func()) {
	application.InvokeSync(func() {
		if p := w.NativeWindow(); p != nil {
			told = fell
			C.ringil_page_watch(unsafe.Pointer(p))
		}
	})
}

// End ends the page's process: fell follows.
func End() { application.InvokeSync(func() { C.ringil_page_end() }) }

// Ask has f called on the window's thread, as soon as it answers, and
// returns at once. One at a time.
func Ask(f func()) {
	asked.Store(&f)
	C.ringil_ask()
}
