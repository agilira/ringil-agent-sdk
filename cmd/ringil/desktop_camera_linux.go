//go:build desktop && linux && cgo && !gtk3 && !purego

// desktop_camera_linux.go: a page's picture by WebKitGTK, never shown
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

/*
#cgo CFLAGS: -D_GNU_SOURCE
#cgo pkg-config: gtk4 webkitgtk-6.0
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <gtk/gtk.h>
#include <webkit/webkit.h>

extern void ringilShot(uint64_t id, char *title, void *pixels, int width, int height, char *failed);

// the page being drawn (one at a time: camera.go)
typedef struct {
	guint64 id;
	WebKitWebView *view;
	gchar *link, *ready, *said;
	gboolean asked; // its picture is on its way
} ringil_shot;
static ringil_shot *ringil_now;

static void ringil_shot_failed(const char *why) {
	if (ringil_now) ringilShot(ringil_now->id, "", NULL, 0, 0, (char *)why);
}

// a picture on its way out: its pixels are read beside the window's
// thread, which draws meanwhile
typedef struct { guint64 id; GdkTexture *t; gchar *said; } ringil_picture;

static gpointer ringil_shot_read(gpointer data) {
	ringil_picture *r = data;
	int w = gdk_texture_get_width(r->t), h = gdk_texture_get_height(r->t);
	if (w <= 0 || h <= 0) {
		ringilShot(r->id, "", NULL, 0, 0, "no picture");
		g_object_unref(r->t);
		g_free(r->said);
		g_free(r);
		return NULL;
	}
	guchar *p = g_try_malloc((gsize)w * h * 4);
	if (p) {
		GdkTextureDownloader *d = gdk_texture_downloader_new(r->t);
		gdk_texture_downloader_set_format(d, GDK_MEMORY_R8G8B8A8);
		gdk_texture_downloader_download_into(d, p, (gsize)w * 4);
		gdk_texture_downloader_free(d);
		ringilShot(r->id, r->said, p, w, h, NULL);
		g_free(p);
	} else ringilShot(r->id, "", NULL, 0, 0, "its picture is too large");
	g_object_unref(r->t);
	g_free(r->said);
	g_free(r);
	return NULL;
}

static void ringil_shot_taken(GObject *v, GAsyncResult *res, gpointer id) {
	GError *err = NULL;
	GdkTexture *t = webkit_web_view_get_snapshot_finish(WEBKIT_WEB_VIEW(v), res, &err);
	gboolean ours = ringil_now && ringil_now->id == GPOINTER_TO_UINT(id);
	if (t && ours) {
		ringil_picture *r = g_new(ringil_picture, 1);
		*r = (ringil_picture){.id = ringil_now->id, .t = g_object_ref(t), .said = g_strdup(ringil_now->said)};
		g_thread_unref(g_thread_new("ringil-picture", ringil_shot_read, r));
	} else if (ours) ringil_shot_failed(err ? err->message : "no picture");
	if (t) g_object_unref(t);
	g_clear_error(&err);
}

static void ringil_shot_said(WebKitUserContentManager *m, JSCValue *value, gpointer d) {
	if (!ringil_now || ringil_now->asked || webkit_web_view_get_user_content_manager(ringil_now->view) != m) return;
	gchar *said = jsc_value_to_string(value);
	if (said && g_str_has_prefix(said, ringil_now->ready)) {
		ringil_now->asked = TRUE;
		ringil_now->said = g_strdup(said + strlen(ringil_now->ready));
		webkit_web_view_get_snapshot(ringil_now->view, WEBKIT_SNAPSHOT_REGION_FULL_DOCUMENT, WEBKIT_SNAPSHOT_OPTIONS_NONE, NULL,
			ringil_shot_taken, GUINT_TO_POINTER((guint)ringil_now->id));
	}
	g_free(said);
}

// the page's own link, or a place in it
static gboolean ringil_shot_own(const char *to) {
	size_t n = strlen(ringil_now->link);
	return to && strncmp(to, ringil_now->link, n) == 0 && (to[n] == 0 || to[n] == '#');
}

// the page's own link and no other: it goes nowhere, opens nothing
static gboolean ringil_shot_policy(WebKitWebView *v, WebKitPolicyDecision *d, WebKitPolicyDecisionType type, gpointer u) {
	if (type == WEBKIT_POLICY_DECISION_TYPE_RESPONSE) return FALSE;
	WebKitNavigationAction *a = webkit_navigation_policy_decision_get_navigation_action(WEBKIT_NAVIGATION_POLICY_DECISION(d));
	const char *to = webkit_uri_request_get_uri(webkit_navigation_action_get_request(a));
	if (type == WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION && ringil_now && ringil_now->view == v &&
	    (ringil_shot_own(to) || g_strcmp0(to, "about:srcdoc") == 0))
		webkit_policy_decision_use(d);
	else
		webkit_policy_decision_ignore(d);
	return TRUE;
}

static gboolean ringil_shot_denied(WebKitWebView *v, WebKitPermissionRequest *r, gpointer d) {
	webkit_permission_request_deny(r);
	return TRUE;
}

static void ringil_shot_died(WebKitWebView *v, WebKitWebProcessTerminationReason r, gpointer d) {
	if (ringil_now && ringil_now->view == v) ringil_shot_failed("the page stopped the browser");
}

static gboolean ringil_shot_not_loaded(WebKitWebView *v, WebKitLoadEvent e, char *uri, GError *err, gpointer d) {
	if (g_error_matches(err, WEBKIT_POLICY_ERROR, WEBKIT_POLICY_ERROR_FRAME_LOAD_INTERRUPTED_BY_POLICY_CHANGE)) return TRUE; // asked for anew, answered that it stays (camera.go)
	if (ringil_now && ringil_now->view == v && g_strcmp0(uri, ringil_now->link) == 0) ringil_shot_failed(err->message);
	return TRUE;
}

static void ringil_shot_end(guint64 id);

static void ringil_shot_start(guint64 id, char *link, char *ready, int width, int height) {
	if (ringil_now) ringil_shot_end(ringil_now->id);
	WebKitNetworkSession *none = webkit_network_session_new_ephemeral(); // nothing kept, nothing of the app's
	// all but the page's own address goes to a proxy that is not there: a
	// page's policy does not stop a connection made ahead (preconnect), nor
	// a name looked up (audit 26/12)
	gchar *own = g_strdup(strstr(link, "//") + 2);
	*strchrnul(own, '/') = 0;
	const gchar *here[] = {own, NULL};
	WebKitNetworkProxySettings *nowhere = webkit_network_proxy_settings_new("http://127.0.0.1:1", here);
	webkit_network_session_set_proxy_settings(none, WEBKIT_NETWORK_PROXY_MODE_CUSTOM, nowhere);
	webkit_network_proxy_settings_free(nowhere);
	g_free(own);
	WebKitWebView *v = g_object_new(WEBKIT_TYPE_WEB_VIEW, "network-session", none, NULL);
	g_object_ref_sink(v);
	g_object_unref(none);
	ringil_now = g_new0(ringil_shot, 1);
	*ringil_now = (ringil_shot){.id = id, .view = v, .link = g_strdup(link), .ready = g_strdup(ready)};
	webkit_web_view_set_is_muted(v, TRUE);
	g_signal_connect(v, "decide-policy", G_CALLBACK(ringil_shot_policy), ringil_now);
	g_signal_connect(v, "permission-request", G_CALLBACK(ringil_shot_denied), ringil_now);
	WebKitUserContentManager *m = webkit_web_view_get_user_content_manager(v);
	g_signal_connect(m, "script-message-received::ringil", G_CALLBACK(ringil_shot_said), ringil_now);
	webkit_user_content_manager_register_script_message_handler(m, "ringil", NULL);
	g_signal_connect(v, "web-process-terminated", G_CALLBACK(ringil_shot_died), ringil_now);
	g_signal_connect(v, "load-failed", G_CALLBACK(ringil_shot_not_loaded), ringil_now);
	// no window: its size given by hand (GTK asks to measure first)
	GtkWidget *w = GTK_WIDGET(v);
	gtk_widget_set_size_request(w, width, height);
	gtk_widget_measure(w, GTK_ORIENTATION_HORIZONTAL, -1, NULL, NULL, NULL, NULL);
	gtk_widget_measure(w, GTK_ORIENTATION_VERTICAL, width, NULL, NULL, NULL, NULL);
	gtk_widget_allocate(w, width, height, -1, NULL);
	webkit_web_view_load_uri(v, link);
}

static void ringil_shot_end(guint64 id) {
	if (!ringil_now || ringil_now->id != id) return;
	ringil_shot *s = ringil_now;
	ringil_now = NULL;
	g_signal_handlers_disconnect_by_data(s->view, s);
	g_signal_handlers_disconnect_by_data(webkit_web_view_get_user_content_manager(s->view), s);
	webkit_web_view_terminate_web_process(s->view); // a script may never end
	g_object_unref(s->view);
	g_free(s->link);
	g_free(s->ready);
	g_free(s->said);
	g_free(s);
}
*/
import "C"

import (
	"context"
	"image"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// windowCamera takes pages' pictures with the window's browser.
func windowCamera() shooter { return windowShot }

// windowShot takes a page's picture (shooter).
func windowShot(ctx context.Context, s shot) (image.Image, string, error) {
	img, said, err := awaitShot(ctx, func(id uint64) {
		application.InvokeAsync(func() {
			link, ready := C.CString(s.Link), C.CString(s.Ready)
			defer C.free(unsafe.Pointer(link))
			defer C.free(unsafe.Pointer(ready))
			C.ringil_shot_start(C.guint64(id), link, ready, C.int(s.Width), C.int(s.Height))
		})
	}, func(id uint64) {
		application.InvokeAsync(func() { C.ringil_shot_end(C.guint64(id)) })
	})
	if err != nil {
		return nil, "", err
	}
	// WebKit gives what is past the window's side too
	page := readPage(said)
	b, all := img.Bounds(), max(page.wide, s.Width)
	if page.wide*min(page.tall, maxTall) > maxPixels { // cut by camera.js already
		all = s.Width
	}
	b.Max.X = b.Min.X + max(1, b.Dx()*s.Width/all)
	return img.SubImage(b), said, nil
}
