//go:build linux && cgo

package main

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include <gtk/gtk.h>
#include <webkit2/webkit2.h>
#include <stdlib.h>

static void on_destroy(GtkWidget *widget, gpointer data) {
	gtk_main_quit();
}

static int run_window(const char *title, int width, int height, const char *url, const char *html) {
	if (!gtk_init_check(NULL, NULL)) {
		return 1;
	}
	// Group the window with the installed desktop entry.
	gdk_set_program_class("DnsRouter");

	GtkWidget *win = gtk_window_new(GTK_WINDOW_TOPLEVEL);
	gtk_window_set_title(GTK_WINDOW(win), title);
	gtk_window_set_default_size(GTK_WINDOW(win), width, height);
	gtk_window_set_position(GTK_WINDOW(win), GTK_WIN_POS_CENTER);
	gtk_widget_set_size_request(win, 900, 600);
	gtk_window_set_icon_name(GTK_WINDOW(win), "dnsrouter");
	g_signal_connect(win, "destroy", G_CALLBACK(on_destroy), NULL);

	GtkWidget *view = webkit_web_view_new();
	GdkRGBA bg;
	gdk_rgba_parse(&bg, "#0A0B0D");
	webkit_web_view_set_background_color(WEBKIT_WEB_VIEW(view), &bg);
	gtk_container_add(GTK_CONTAINER(win), view);
	if (html != NULL && html[0] != '\0') {
		webkit_web_view_load_html(WEBKIT_WEB_VIEW(view), html, NULL);
	} else {
		webkit_web_view_load_uri(WEBKIT_WEB_VIEW(view), url);
	}
	gtk_widget_show_all(win);
	gtk_main();
	return 0;
}
*/
import "C"

import (
	"log"
	"unsafe"
)

func runWindow(url string, ok bool) {
	title := C.CString("DNS Router")
	defer C.free(unsafe.Pointer(title))
	curi := C.CString(url)
	defer C.free(unsafe.Pointer(curi))
	var html *C.char
	if !ok {
		html = C.CString(offlineHTML(url))
		defer C.free(unsafe.Pointer(html))
	}
	if C.run_window(title, 1180, 820, curi, html) != 0 {
		log.Fatal("cannot open a window: no display")
	}
}
