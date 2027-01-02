//go:build desktop && linux && cgo && !gtk3 && !purego

// browser_linux.go: a page's picture and its print by WebKitGTK, never shown
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package camera

/*
#cgo CFLAGS: -D_GNU_SOURCE
#cgo pkg-config: gtk4 gtk4-unix-print webkitgtk-6.0
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <gtk/gtk.h>
#include <gtk/gtkunixprint.h>
#include <webkit/webkit.h>

extern void ringilShot(uint64_t id, char *title, void *pixels, int width, int height, char *failed);
extern void ringilPrinted(uint64_t id, char *said, char *links);

// the paper, in millimetres, and where the print goes
typedef struct {
	double wide, high, top, right, bottom, left;
	gchar *plain, *marked; // files, as addresses; none: a picture is taken
	gchar *mark;           // what is run between the two, and says the links
} ringil_sheet;

// the page being drawn (one at a time: camera.go)
typedef struct {
	guint64 id;
	WebKitWebView *view;
	gchar *link, *ready, *said;
	gboolean asked; // its picture is on its way
	ringil_sheet sheet;
	gchar *links; // found: it is being printed again, marked
	gboolean bad; // the print failed, and says it is finished too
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

static gboolean ringil_print_to_file(GtkPrinter *p, gpointer name) {
	if (!gtk_printer_is_virtual(p) || !gtk_printer_accepts_pdf(p)) return FALSE;
	*(gchar **)name = g_strdup(gtk_printer_get_name(p));
	return TRUE;
}

static void ringil_print(void);

static void ringil_print_marked(GObject *v, GAsyncResult *res, gpointer id) {
	GError *err = NULL;
	JSCValue *links = webkit_web_view_evaluate_javascript_finish(WEBKIT_WEB_VIEW(v), res, &err);
	if (ringil_now && ringil_now->id == GPOINTER_TO_UINT(id)) {
		gchar *s = links ? jsc_value_to_string(links) : NULL;
		ringil_now->links = s ? s : g_strdup("[]");
		if (strcmp(ringil_now->links, "[]") == 0) ringilPrinted(ringil_now->id, ringil_now->said, ringil_now->links);
		else ringil_print();
	}
	g_clear_object(&links);
	g_clear_error(&err);
}

static void ringil_print_done(WebKitPrintOperation *o, gpointer id) {
	if (ringil_now && ringil_now->id == GPOINTER_TO_UINT(id) && !ringil_now->bad) {
		if (ringil_now->links) ringilPrinted(ringil_now->id, ringil_now->said, ringil_now->links);
		else webkit_web_view_evaluate_javascript(ringil_now->view, ringil_now->sheet.mark, -1, NULL, NULL, NULL, ringil_print_marked, id);
	}
	g_object_unref(o);
}

static void ringil_print_failed(WebKitPrintOperation *o, GError *err, gpointer id) {
	if (!ringil_now || ringil_now->id != GPOINTER_TO_UINT(id)) return;
	ringil_now->bad = TRUE;
	ringil_shot_failed(err->message);
}

// ringil_print prints the page, no dialog shown. The printer that writes files
// has a name in the user's language: it is looked for by what it does.
static void ringil_print(void) {
	gchar *name = NULL;
	guint64 current = ringil_now->id;
	gtk_enumerate_printers(ringil_print_to_file, &name, NULL, TRUE);
	if (!ringil_now || ringil_now->id != current) {
		g_free(name);
		return;
	}
	if (!name) {
		ringil_shot_failed("this computer has no way to print to a file");
		return;
	}
	ringil_sheet *s = &ringil_now->sheet;
	gpointer id = GUINT_TO_POINTER((guint)ringil_now->id);
	WebKitPrintOperation *o = webkit_print_operation_new(ringil_now->view);
	GtkPrintSettings *how = gtk_print_settings_new();
	gtk_print_settings_set_printer(how, name);
	gtk_print_settings_set(how, GTK_PRINT_SETTINGS_OUTPUT_FILE_FORMAT, "pdf");
	gtk_print_settings_set(how, GTK_PRINT_SETTINGS_OUTPUT_URI, ringil_now->links ? s->marked : s->plain);
	GtkPaperSize *paper = gtk_paper_size_new_custom("ringil", "ringil", s->wide, s->high, GTK_UNIT_MM);
	GtkPageSetup *page = gtk_page_setup_new();
	gtk_page_setup_set_paper_size(page, paper);
	gtk_page_setup_set_top_margin(page, s->top, GTK_UNIT_MM);
	gtk_page_setup_set_right_margin(page, s->right, GTK_UNIT_MM);
	gtk_page_setup_set_bottom_margin(page, s->bottom, GTK_UNIT_MM);
	gtk_page_setup_set_left_margin(page, s->left, GTK_UNIT_MM);
	webkit_print_operation_set_print_settings(o, how);
	webkit_print_operation_set_page_setup(o, page);
	g_signal_connect(o, "finished", G_CALLBACK(ringil_print_done), id);
	g_signal_connect(o, "failed", G_CALLBACK(ringil_print_failed), id);
	webkit_print_operation_print(o);
	g_object_unref(page);
	gtk_paper_size_free(paper);
	g_object_unref(how);
	g_free(name);
}

static void ringil_shot_said(WebKitUserContentManager *m, JSCValue *value, gpointer d) {
	if (!ringil_now || ringil_now->asked || webkit_web_view_get_user_content_manager(ringil_now->view) != m) return;
	gchar *said = jsc_value_to_string(value);
	if (said && g_str_has_prefix(said, ringil_now->ready)) {
		ringil_now->asked = TRUE;
		ringil_now->said = g_strdup(said + strlen(ringil_now->ready));
		if (ringil_now->sheet.plain) ringil_print();
		else webkit_web_view_get_snapshot(ringil_now->view, WEBKIT_SNAPSHOT_REGION_FULL_DOCUMENT, WEBKIT_SNAPSHOT_OPTIONS_NONE, NULL,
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

static void ringil_shot_start(guint64 id, char *link, char *ready, int width, int height, const ringil_sheet *sheet) {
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
	if (sheet) {
		ringil_now->sheet = *sheet;
		ringil_now->sheet.plain = g_filename_to_uri(sheet->plain, NULL, NULL);
		ringil_now->sheet.marked = g_filename_to_uri(sheet->marked, NULL, NULL);
		ringil_now->sheet.mark = g_strdup(sheet->mark);
	}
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
	g_free(s->links);
	g_free(s->sheet.plain);
	g_free(s->sheet.marked);
	g_free(s->sheet.mark);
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

// Browser takes pages' pictures with the window's browser.
func Browser() Shooter { return windowShot }

// Press prints pages with the window's browser.
func Press() Printer { return windowPrint }

// windowPrint prints a page (Printer).
func windowPrint(ctx context.Context, s Sheet) (Printout, error) {
	t := inWindow(ctx, s.Shot, &s)
	return Printout{Said: t.said, Links: t.links}, t.err
}

// inWindow opens the page in a window never shown, and takes its picture, or
// prints it on sheet.
func inWindow(ctx context.Context, s Shot, sheet *Sheet) taken {
	return awaitShot(ctx, func(id uint64) {
		application.InvokeAsync(func() {
			var all []*C.char
			text := func(s string) *C.char {
				all = append(all, C.CString(s))
				return all[len(all)-1]
			}
			var on *C.ringil_sheet
			if sheet != nil {
				p := sheet.Paper
				on = (*C.ringil_sheet)(C.calloc(1, C.sizeof_ringil_sheet))
				defer C.free(unsafe.Pointer(on))
				*on = C.ringil_sheet{
					wide: C.double(p.Wide), high: C.double(p.rounded()), top: C.double(p.Top), right: C.double(p.Right), bottom: C.double(p.Bottom), left: C.double(p.Left),
					plain: text(sheet.Plain), marked: text(sheet.Marked), mark: text(sheet.Mark),
				}
			}
			C.ringil_shot_start(C.guint64(id), text(s.Link), text(s.Ready), C.int(s.Width), C.int(s.Height), on)
			for _, one := range all {
				C.free(unsafe.Pointer(one))
			}
		})
	}, func(id uint64) {
		application.InvokeAsync(func() { C.ringil_shot_end(C.guint64(id)) })
	})
}

// windowShot takes a page's picture (Shooter).
func windowShot(ctx context.Context, s Shot) (image.Image, string, error) {
	t := inWindow(ctx, s, nil)
	if t.err != nil {
		return nil, "", t.err
	}
	img, said := t.img, t.said
	// WebKit gives what is past the window's side too
	page := readPage(said)
	b, all := img.Bounds(), max(page.wide, s.Width)
	if page.wide*min(page.tall, MaxTall) > maxPixels { // cut by camera.js already
		all = s.Width
	}
	b.Max.X = b.Min.X + max(1, b.Dx()*s.Width/all)
	return img.SubImage(b), said, nil
}
