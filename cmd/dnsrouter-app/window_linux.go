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

static int retry_dialog(const char *title, const char *text) {
	if (!gtk_init_check(NULL, NULL)) {
		return 0;
	}
	GtkWidget *d = gtk_message_dialog_new(NULL, GTK_DIALOG_MODAL,
		GTK_MESSAGE_ERROR, GTK_BUTTONS_NONE, "%s", title);
	gtk_message_dialog_format_secondary_text(GTK_MESSAGE_DIALOG(d), "%s", text);
	gtk_dialog_add_button(GTK_DIALOG(d), "بستن", GTK_RESPONSE_CANCEL);
	gtk_dialog_add_button(GTK_DIALOG(d), "تلاش دوباره", GTK_RESPONSE_YES);
	gtk_dialog_set_default_response(GTK_DIALOG(d), GTK_RESPONSE_YES);
	int r = gtk_dialog_run(GTK_DIALOG(d));
	gtk_widget_destroy(d);
	return r == GTK_RESPONSE_YES;
}

static int run_window(const char *title, int width, int height, const char *url) {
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
	webkit_web_view_load_uri(WEBKIT_WEB_VIEW(view), url);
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

func runWindow(url string) {
	title := C.CString("DNS Router")
	defer C.free(unsafe.Pointer(title))
	curi := C.CString(url)
	defer C.free(unsafe.Pointer(curi))
	if C.run_window(title, 1180, 820, curi) != 0 {
		log.Fatal("cannot open a window: no display")
	}
}

func retryDialog() bool {
	title := C.CString("DNS Router")
	defer C.free(unsafe.Pointer(title))
	text := C.CString("سرویس DNS Router در دسترس نیست.\nسرویس پس‌زمینه هنوز بالا نیامده است. دوباره تلاش کن؟")
	defer C.free(unsafe.Pointer(text))
	return C.retry_dialog(title, text) != 0
}
