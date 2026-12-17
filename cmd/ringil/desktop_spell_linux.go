//go:build desktop && linux && cgo && !gtk3 && !purego

// desktop_spell_linux.go: the system's spell checker in the window
// (WebKitGTK, which checks with Enchant's dictionaries), and its
// right-click menu made as a desktop app's: WebKit's own lists every
// action of a browser, the suggestions of one language after another's,
// in the system's language, with its submenus in its place.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

/*
#cgo pkg-config: gtk4 webkitgtk-6.0
#include <stdlib.h>
#include <string.h>
#include <gtk/gtk.h>
#include <webkit/webkit.h>
#include <dlfcn.h>
#cgo LDFLAGS: -ldl

// the actions kept of WebKit's menu
static gboolean ringil_menu_keep(WebKitContextMenuAction a) {
	switch (a) {
	case WEBKIT_CONTEXT_MENU_ACTION_SPELLING_GUESS:
	case WEBKIT_CONTEXT_MENU_ACTION_NO_GUESSES_FOUND:
	case WEBKIT_CONTEXT_MENU_ACTION_CUT:
	case WEBKIT_CONTEXT_MENU_ACTION_COPY:
	case WEBKIT_CONTEXT_MENU_ACTION_PASTE:
	case WEBKIT_CONTEXT_MENU_ACTION_PASTE_AS_PLAIN_TEXT:
	case WEBKIT_CONTEXT_MENU_ACTION_SELECT_ALL:
	case WEBKIT_CONTEXT_MENU_ACTION_COPY_LINK_TO_CLIPBOARD:
		return TRUE;
	default:
		return FALSE;
	}
}

static void ringil_add_spell_menu(WebKitContextMenu *menu);

static const char *ringil_w(const char *en, const char *it);

// WebKit's own items speak the system's language: said again in the
// app's, as our actions running the same editing command, each as
// enabled as WebKit made it (its own actions cannot be changed)
static WebKitWebView *ringil_wv;

static const char *ringil_stock(WebKitContextMenuAction a, const char **cmd) {
	switch (a) {
	case WEBKIT_CONTEXT_MENU_ACTION_CUT: *cmd = WEBKIT_EDITING_COMMAND_CUT; return ringil_w("Cut", "Taglia");
	case WEBKIT_CONTEXT_MENU_ACTION_COPY: *cmd = WEBKIT_EDITING_COMMAND_COPY; return ringil_w("Copy", "Copia");
	case WEBKIT_CONTEXT_MENU_ACTION_PASTE: *cmd = WEBKIT_EDITING_COMMAND_PASTE; return ringil_w("Paste", "Incolla");
	case WEBKIT_CONTEXT_MENU_ACTION_PASTE_AS_PLAIN_TEXT:
		*cmd = WEBKIT_EDITING_COMMAND_PASTE_AS_PLAIN_TEXT;
		return ringil_w("Paste as Plain Text", "Incolla senza formattazione");
	case WEBKIT_CONTEXT_MENU_ACTION_SELECT_ALL: *cmd = WEBKIT_EDITING_COMMAND_SELECT_ALL; return ringil_w("Select All", "Seleziona tutto");
	default: return NULL;
	}
}

static void ringil_on_edit(GSimpleAction *a, GVariant *p, gpointer cmd) {
	if (ringil_wv) webkit_web_view_execute_editing_command(ringil_wv, cmd);
}

// Copy Link: the link the pointer is on, to the clipboard
static void ringil_on_copy_link(GSimpleAction *a, GVariant *p, gpointer uri) {
	if (ringil_wv)
		gdk_clipboard_set_text(gtk_widget_get_clipboard(GTK_WIDGET(ringil_wv)), uri);
}

static void ringil_relabel(WebKitContextMenu *menu, WebKitHitTestResult *hit) {
	GList *items = g_list_copy(webkit_context_menu_get_items(menu));
	int pos = 0;
	for (GList *l = items; l; l = l->next, pos++) {
		WebKitContextMenuItem *it = l->data;
		const char *cmd = NULL;
		WebKitContextMenuAction stock = webkit_context_menu_item_get_stock_action(it);
		if (stock == WEBKIT_CONTEXT_MENU_ACTION_COPY_LINK_TO_CLIPBOARD && webkit_hit_test_result_get_link_uri(hit)) {
			GSimpleAction *act = g_simple_action_new("ringil-copy-link", NULL);
			g_signal_connect_data(act, "activate", G_CALLBACK(ringil_on_copy_link),
				g_strdup(webkit_hit_test_result_get_link_uri(hit)), (GClosureNotify)g_free, 0);
			WebKitContextMenuItem *now = webkit_context_menu_item_new_from_gaction(G_ACTION(act),
				ringil_w("Copy Link", "Copia link"), NULL);
			g_object_unref(act);
			webkit_context_menu_remove(menu, it);
			webkit_context_menu_insert(menu, now, pos);
			continue;
		}
		const char *label = webkit_context_menu_item_is_separator(it) ? NULL : ringil_stock(stock, &cmd);
		if (!label) continue;
		GAction *was = webkit_context_menu_item_get_gaction(it);
		gchar *name = g_strdup_printf("ringil-edit-%d", pos);
		GSimpleAction *act = g_simple_action_new(name, NULL);
		g_free(name);
		g_signal_connect(act, "activate", G_CALLBACK(ringil_on_edit), (gpointer)cmd);
		gboolean on = !was || g_action_get_enabled(was);
		if (stock == WEBKIT_CONTEXT_MENU_ACTION_PASTE || stock == WEBKIT_CONTEXT_MENU_ACTION_PASTE_AS_PLAIN_TEXT) {
			// WebKit keeps Paste on in any editable place: on only
			// with something to paste, as Chromium
			GdkContentFormats *f = ringil_wv ? gdk_clipboard_get_formats(gtk_widget_get_clipboard(GTK_WIDGET(ringil_wv))) : NULL;
			gsize n = 0;
			if (f) gdk_content_formats_get_mime_types(f, &n);
			on = on && n > 0;
		}
		g_simple_action_set_enabled(act, on);
		WebKitContextMenuItem *now = webkit_context_menu_item_new_from_gaction(G_ACTION(act), label, NULL);
		g_object_unref(act);
		webkit_context_menu_remove(menu, it);
		webkit_context_menu_insert(menu, now, pos);
	}
	g_list_free(items);
}

static GtkWidget *ringil_find_popover(GtkWidget *w) {
	if (GTK_IS_POPOVER_MENU(w)) return w;
	for (GtkWidget *c = gtk_widget_get_first_child(w); c; c = gtk_widget_get_next_sibling(c)) {
		GtkWidget *f = ringil_find_popover(c);
		if (f) return f;
	}
	return NULL;
}

// submenus beside the menu, as a desktop app's, not in its place with a
// Back row: GTK takes the flag as the model is set, so it is set again
static gboolean ringil_nest(gpointer wv) {
	GtkWidget *p = ringil_find_popover(GTK_WIDGET(wv));
	if (p && gtk_popover_menu_get_flags(GTK_POPOVER_MENU(p)) != GTK_POPOVER_MENU_NESTED) {
		GMenuModel *m = gtk_popover_menu_get_menu_model(GTK_POPOVER_MENU(p));
		if (m) g_object_ref(m);
		gtk_popover_menu_set_flags(GTK_POPOVER_MENU(p), GTK_POPOVER_MENU_NESTED);
		gtk_popover_menu_set_menu_model(GTK_POPOVER_MENU(p), NULL);
		gtk_popover_menu_set_menu_model(GTK_POPOVER_MENU(p), m);
		if (m) g_object_unref(m);
	}
	return G_SOURCE_REMOVE;
}

static const gchar *const *ringil_active_langs(void);

// Enchant, the dictionaries WebKit checks with, taken from the process
// (WebKit loaded it): which language a suggestion is a word of.
typedef void *(*ringil_broker_init_fn)(void);
typedef void *(*ringil_request_dict_fn)(void *, const char *);
typedef int (*ringil_dict_check_fn)(void *, const char *, ssize_t);
static void *ringil_broker;
static ringil_request_dict_fn ringil_request_dict;
static ringil_dict_check_fn ringil_dict_check;
static GHashTable *ringil_dicts; // code: dict
static gboolean ringil_enchant_tried;

static void *ringil_dict(const char *code) {
	if (!ringil_enchant_tried) {
		ringil_enchant_tried = TRUE;
		void *lib = dlopen("libenchant-2.so.2", RTLD_LAZY | RTLD_LOCAL);
		if (!lib) return NULL;
		ringil_broker_init_fn init = (ringil_broker_init_fn)dlsym(lib, "enchant_broker_init");
		ringil_request_dict = (ringil_request_dict_fn)dlsym(lib, "enchant_broker_request_dict");
		ringil_dict_check = (ringil_dict_check_fn)dlsym(lib, "enchant_dict_check");
		if (!init || !ringil_request_dict || !ringil_dict_check) return NULL;
		ringil_broker = init();
		if (ringil_broker)
			ringil_dicts = g_hash_table_new_full(g_str_hash, g_str_equal, g_free, NULL);
	}
	if (!ringil_broker) return NULL;
	void *d = g_hash_table_lookup(ringil_dicts, code);
	if (!d && (d = ringil_request_dict(ringil_broker, code)))
		g_hash_table_insert(ringil_dicts, g_strdup(code), d);
	return d;
}

// ringil_interleave: with more languages in use, WebKit lists the first
// one's suggestions, then the next's: they take turns instead, one of
// each in order (as Chromium), so a word of either is among the first.
static void ringil_interleave(WebKitContextMenu *menu) {
	const gchar *const *langs = ringil_active_langs();
	int n = 0;
	while (langs[n]) n++;
	if (n < 2) return;
	GList *all = webkit_context_menu_get_items(menu);
	GPtrArray *guesses = g_ptr_array_new_with_free_func(g_object_unref);
	int at = -1, pos = 0;
	for (GList *l = all; l; l = l->next, pos++)
		if (webkit_context_menu_item_get_stock_action(l->data) == WEBKIT_CONTEXT_MENU_ACTION_SPELLING_GUESS) {
			if (at < 0) at = pos;
			g_ptr_array_add(guesses, g_object_ref(l->data));
		}
	if (guesses->len < 2) { g_ptr_array_free(guesses, TRUE); return; }
	// each suggestion's language: the first one it is a word of
	GPtrArray **byLang = g_new0(GPtrArray *, n + 1);
	for (int i = 0; i <= n; i++) byLang[i] = g_ptr_array_new();
	for (unsigned j = 0; j < guesses->len; j++) {
		const char *w = webkit_context_menu_item_get_title(guesses->pdata[j]);
		int k = n; // none: last
		for (int i = 0; i < n && w; i++) {
			void *d = ringil_dict(langs[i]);
			if (d && ringil_dict_check(d, w, -1) == 0) { k = i; break; }
		}
		g_ptr_array_add(byLang[k], guesses->pdata[j]);
	}
	for (unsigned j = 0; j < guesses->len; j++) webkit_context_menu_remove(menu, guesses->pdata[j]);
	unsigned put = 0; // the languages take turns; a word of none comes after
	for (unsigned turn = 0; put < guesses->len - byLang[n]->len; turn++)
		for (int i = 0; i < n; i++)
			if (turn < byLang[i]->len)
				webkit_context_menu_insert(menu, byLang[i]->pdata[turn], at + put++);
	for (unsigned j = 0; j < byLang[n]->len; j++)
		webkit_context_menu_insert(menu, byLang[n]->pdata[j], at + put++);
	for (int i = 0; i <= n; i++) g_ptr_array_free(byLang[i], TRUE);
	g_free(byLang);
	g_ptr_array_free(guesses, TRUE);
}

static gboolean ringil_on_menu(WebKitWebView *v, WebKitContextMenu *menu, WebKitHitTestResult *hit, gpointer d) {
	ringil_interleave(menu);
	GList *items = g_list_copy(webkit_context_menu_get_items(menu));
	int guesses = 0;
	for (GList *l = items; l; l = l->next) {
		WebKitContextMenuItem *it = l->data;
		if (webkit_context_menu_item_is_separator(it)) continue;
		WebKitContextMenuAction a = webkit_context_menu_item_get_stock_action(it);
		if (!ringil_menu_keep(a) ||
		    (a == WEBKIT_CONTEXT_MENU_ACTION_SPELLING_GUESS && ++guesses > 5))
			webkit_context_menu_remove(menu, it);
	}
	g_list_free(items);
	// separators: none at the ends, never two in a row
	gboolean prevSep = TRUE;
	items = g_list_copy(webkit_context_menu_get_items(menu));
	WebKitContextMenuItem *last = NULL;
	for (GList *l = items; l; l = l->next) {
		WebKitContextMenuItem *it = l->data;
		gboolean sep = webkit_context_menu_item_is_separator(it);
		if (sep && prevSep) { webkit_context_menu_remove(menu, it); continue; }
		prevSep = sep;
		last = it;
	}
	g_list_free(items);
	if (last && webkit_context_menu_item_is_separator(last))
		webkit_context_menu_remove(menu, last);
	ringil_relabel(menu, hit);
	if (webkit_hit_test_result_context_is_editable(hit)) {
		ringil_add_spell_menu(menu);
		g_idle_add_full(G_PRIORITY_DEFAULT_IDLE, ringil_nest, g_object_ref(v), g_object_unref);
	}
	return webkit_context_menu_get_n_items(menu) == 0; // nothing left: no menu
}

static GtkWidget *ringil_find_webview(GtkWidget *w) {
	if (WEBKIT_IS_WEB_VIEW(w)) return w;
	for (GtkWidget *c = gtk_widget_get_first_child(w); c; c = gtk_widget_get_next_sibling(c)) {
		GtkWidget *f = ringil_find_webview(c);
		if (f) return f;
	}
	return NULL;
}

static GSimpleAction *ringil_spell_toggle, *ringil_undo, *ringil_redo;

static void ringil_on_undo(GSimpleAction *a, GVariant *p, gpointer d) {
	if (ringil_wv) webkit_web_view_execute_editing_command(ringil_wv, WEBKIT_EDITING_COMMAND_UNDO);
}
static void ringil_on_redo(GSimpleAction *a, GVariant *p, gpointer d) {
	if (ringil_wv) webkit_web_view_execute_editing_command(ringil_wv, WEBKIT_EDITING_COMMAND_REDO);
}

static int ringil_it; // the app speaks Italian

static const char *ringil_w(const char *en, const char *it) { return ringil_it ? it : en; }

static gchar *ringil_mode;               // "auto", or a dictionary
static gchar *ringil_auto[3];             // the automatic choice

static const gchar *const *ringil_active_langs(void) {
	static const gchar *one[2];
	const gchar *mode = ringil_mode ? ringil_mode : "auto";
	if (g_str_equal(mode, "auto")) return (const gchar *const *)ringil_auto;
	one[0] = mode;
	return one;
}

static void ringil_apply_langs(void) {
	const gchar *mode = ringil_mode ? ringil_mode : "auto";
	const gchar *one[] = {mode, NULL};
	webkit_web_context_set_spell_checking_languages(webkit_web_context_get_default(),
		g_str_equal(mode, "auto") ? (const gchar * const *)ringil_auto : one);
}

// ringil_set_langs: the automatic dictionaries, the one the person writes
// in first (its suggestions lead), the app's language after it.
void ringil_set_app_it(int it) { ringil_it = it; }

static void ringil_set_langs(char *first, char *second) {
	if (!first[0]) return;
	g_free(ringil_auto[0]);
	g_free(ringil_auto[1]);
	ringil_auto[0] = g_strdup(first);
	ringil_auto[1] = second[0] ? g_strdup(second) : NULL;
	ringil_apply_langs();
}

// the languages one can pick (ringil_lang_add, from Go), each with its
// name in English and in Italian
typedef struct { gchar *code, *en, *it; } ringil_lang;
static GPtrArray *ringil_langs;

void ringil_lang_add(char *code, char *en, char *it) {
	if (!ringil_langs) ringil_langs = g_ptr_array_new();
	ringil_lang *l = g_new(ringil_lang, 1);
	l->code = g_strdup(code); l->en = g_strdup(en); l->it = g_strdup(it);
	g_ptr_array_add(ringil_langs, l);
}

static GPtrArray *ringil_dict_dirs; // spellDirs, from Go

void ringil_dict_dir_add(char *dir) {
	if (!ringil_dict_dirs) ringil_dict_dirs = g_ptr_array_new();
	g_ptr_array_add(ringil_dict_dirs, g_strdup(dir));
}

static gboolean ringil_installed(const char *code) {
	for (unsigned i = 0; ringil_dict_dirs && i < ringil_dict_dirs->len; i++) {
		gchar *f = g_strdup_printf("%s/%s.dic", (char *)ringil_dict_dirs->pdata[i], code);
		gboolean ok = g_file_test(f, G_FILE_TEST_EXISTS);
		g_free(f);
		if (ok) return TRUE;
	}
	return FALSE;
}

extern void ringilFetchLang(char *code);

// ringil_lang_ready: a dictionary is there, fetched or installed: it is
// the one in use.
static gchar *ringil_wanted; // the last pick

void ringil_lang_ready(char *code) {
	if (ringil_wanted && !g_str_equal(ringil_wanted, code)) return; // another picked since
	g_free(ringil_mode);
	ringil_mode = g_strdup(code);
	ringil_apply_langs();
}

static void ringil_on_lang(GSimpleAction *a, GVariant *p, gpointer code) {
	g_free(ringil_wanted);
	ringil_wanted = g_strdup(code);
	if (g_str_equal(code, "auto") || ringil_installed(code))
		ringil_lang_ready(code);
	else
		ringilFetchLang(code); // it says ringil_lang_ready once fetched
}

// a language's item: ticked when it is the one in use (WebKit takes only
// actions with no state or a yes/no one)
static WebKitContextMenuItem *ringil_lang_item(const char *code, const char *label) {
	gboolean on = g_str_equal(ringil_mode ? ringil_mode : "auto", code);
	gchar *name = g_strdup_printf("ringil-lang-%s", code); // each its own name
	g_strdelimit(name, "_", '-');
	GSimpleAction *a = g_simple_action_new_stateful(name, NULL, g_variant_new_boolean(on));
	g_free(name);
	g_signal_connect_data(a, "activate", G_CALLBACK(ringil_on_lang), g_strdup(code),
		(GClosureNotify)g_free, 0);
	WebKitContextMenuItem *it = webkit_context_menu_item_new_from_gaction(G_ACTION(a), label, NULL);
	g_object_unref(a);
	return it;
}

static const char *ringil_name(ringil_lang *l) { return ringil_it ? l->it : l->en; }

static gint ringil_by_name(gconstpointer a, gconstpointer b) {
	return g_utf8_collate(ringil_name(*(ringil_lang **)a), ringil_name(*(ringil_lang **)b));
}

// the languages: Automatic, then each one, by its name in the app's
// language (one not installed is fetched once picked)
static WebKitContextMenu *ringil_lang_menu(void) {
	WebKitContextMenu *sub = webkit_context_menu_new();
	webkit_context_menu_append(sub, ringil_lang_item("auto", ringil_w("Automatic", "Automatica")));
	webkit_context_menu_append(sub, webkit_context_menu_item_new_separator());
	if (!ringil_langs) return sub;
	GPtrArray *sorted = g_ptr_array_copy(ringil_langs, NULL, NULL);
	g_ptr_array_sort(sorted, ringil_by_name);
	for (unsigned j = 0; j < sorted->len; j++) {
		ringil_lang *l = sorted->pdata[j];
		webkit_context_menu_append(sub, ringil_lang_item(l->code, ringil_name(l)));
	}
	g_ptr_array_free(sorted, TRUE);
	return sub;
}

static void ringil_on_toggle(GSimpleAction *a, GVariant *p, gpointer d) {
	WebKitWebContext *c = webkit_web_context_get_default();
	webkit_web_context_set_spell_checking_enabled(c, !webkit_web_context_get_spell_checking_enabled(c));
}

static void ringil_add_spell_menu(WebKitContextMenu *menu) {
	// Undo, Redo after the suggestions (and their line), before the rest
	GList *items = webkit_context_menu_get_items(menu);
	int pos = 0;
	for (GList *l = items; l; l = l->next, pos++) {
		WebKitContextMenuAction a = webkit_context_menu_item_get_stock_action(l->data);
		if (!webkit_context_menu_item_is_separator(l->data) &&
		    a != WEBKIT_CONTEXT_MENU_ACTION_SPELLING_GUESS && a != WEBKIT_CONTEXT_MENU_ACTION_NO_GUESSES_FOUND)
			break;
	}
	gboolean rest = pos < (int)webkit_context_menu_get_n_items(menu);
	if (pos > 0 && !webkit_context_menu_item_is_separator(g_list_nth_data(items, pos - 1)))
		webkit_context_menu_insert(menu, webkit_context_menu_item_new_separator(), pos++);
	webkit_context_menu_insert(menu, webkit_context_menu_item_new_from_gaction(G_ACTION(ringil_undo), ringil_w("Undo", "Annulla"), NULL), pos++);
	webkit_context_menu_insert(menu, webkit_context_menu_item_new_from_gaction(G_ACTION(ringil_redo), ringil_w("Redo", "Ripeti"), NULL), pos++);
	if (rest)
		webkit_context_menu_insert(menu, webkit_context_menu_item_new_separator(), pos);

	gboolean on = webkit_web_context_get_spell_checking_enabled(webkit_web_context_get_default());
	webkit_context_menu_append(menu, webkit_context_menu_item_new_separator());
	webkit_context_menu_append(menu, webkit_context_menu_item_new_from_gaction(
		G_ACTION(ringil_spell_toggle), on ? ringil_w("Disable Spell Checking", "Disattiva controllo ortografico") : ringil_w("Enable Spell Checking", "Attiva controllo ortografico"), NULL));
	webkit_context_menu_append(menu, webkit_context_menu_item_new_with_submenu(
		ringil_w("Spell Checking Languages", "Lingue del controllo ortografico"), ringil_lang_menu()));
}

static void ringil_spell_on(void *window) {
	GtkWidget *wv = ringil_find_webview(GTK_WIDGET(window));
	if (wv) g_signal_connect(wv, "context-menu", G_CALLBACK(ringil_on_menu), NULL);
	ringil_wv = wv ? WEBKIT_WEB_VIEW(wv) : NULL;
	if (ringil_wv)
		g_object_add_weak_pointer(G_OBJECT(ringil_wv), (gpointer *)&ringil_wv);
	ringil_undo = g_simple_action_new("ringil-undo", NULL);
	g_signal_connect(ringil_undo, "activate", G_CALLBACK(ringil_on_undo), NULL);
	ringil_redo = g_simple_action_new("ringil-redo", NULL);
	g_signal_connect(ringil_redo, "activate", G_CALLBACK(ringil_on_redo), NULL);
	ringil_spell_toggle = g_simple_action_new("ringil-spell", NULL);
	g_signal_connect(ringil_spell_toggle, "activate", G_CALLBACK(ringil_on_toggle), NULL);
	webkit_web_context_set_spell_checking_enabled(webkit_web_context_get_default(), TRUE);
	// the right-click menu: the measures of a desktop app's menu
	GtkCssProvider *css = gtk_css_provider_new();
	gtk_css_provider_load_from_string(css,
		"popover.menu > contents { padding: 6px 0; border-radius: 10px; min-width: 300px; }"
		"popover.menu modelbutton { min-height: 32px; padding: 0 20px; font-size: 15px; }"
		"popover.menu separator { margin: 6px 0; }");
	gtk_style_context_add_provider_for_display(gtk_widget_get_display(GTK_WIDGET(window)),
		GTK_STYLE_PROVIDER(css), GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);
	g_object_unref(css);
}
*/
import "C"

import (
	"os"
	"strings"
	"sync/atomic"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// spellWindow turns the spell checker on in the window, once GTK has
// made it (false before): on the main thread.
func spellWindow(w *application.WebviewWindow) bool {
	done := false
	application.InvokeSync(func() {
		if p := w.NativeWindow(); p != nil {
			spellOn(p)
			done = true
		}
	})
	return done
}

// spellOn: the checker and its menu, with the languages one can pick (a
// language only the system has, when it has it).
func spellOn(window unsafe.Pointer) {
	C.ringil_spell_on(window)
	dirs := userSpellDirs()
	for _, d := range dirs {
		cd := C.CString(d)
		C.ringil_dict_dir_add(cd)
		C.free(unsafe.Pointer(cd))
	}
	for _, l := range spellLangs {
		if l.path == "" && !spellInstalled(l.code, dirs) {
			continue
		}
		code, en, it := C.CString(l.code), C.CString(l.en), C.CString(l.it)
		C.ringil_lang_add(code, en, it)
		C.free(unsafe.Pointer(code))
		C.free(unsafe.Pointer(en))
		C.free(unsafe.Pointer(it))
	}
}

// userSpellDirs: spellDirs with the user's own folder.
func userSpellDirs() []string {
	d, _ := os.UserConfigDir()
	return spellDirs(d)
}

// spellApp, spellWritten: the app's language and the one the person
// writes in, as the page says them ("ringil:lang:<lang>",
// "ringil:spell:<lang>").
var spellApp, spellWritten atomic.Value // string

// spellAsked takes them from the page's message, and gives the checker
// its automatic languages (spellAuto), the menu its words.
func spellAsked(m string) {
	if l, ok := strings.CutPrefix(m, "ringil:lang:"); ok {
		spellApp.Store(l)
	} else if l, ok := strings.CutPrefix(m, "ringil:spell:"); ok {
		spellWritten.Store(l)
	} else {
		return
	}
	app, _ := spellApp.Load().(string)
	written, _ := spellWritten.Load().(string)
	dirs := userSpellDirs()
	first, second := spellAuto(app, written, func(code string) bool { return spellInstalled(code, dirs) })
	it := C.int(0)
	if app == "it" {
		it = 1
	}
	application.InvokeAsync(func() {
		C.ringil_set_app_it(it) // the menu's words, with a dictionary or not
		if first == "" {
			return // no dictionary: the system's default stays
		}
		cf, cs := C.CString(first), C.CString(second)
		defer C.free(unsafe.Pointer(cf))
		defer C.free(unsafe.Pointer(cs))
		C.ringil_set_langs(cf, cs)
	})
}
