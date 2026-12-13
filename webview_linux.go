//go:build linux

package main

/*
#cgo linux pkg-config: gtk+-3.0
#cgo !webkit2_41 pkg-config: webkit2gtk-4.0
#cgo webkit2_41 pkg-config: webkit2gtk-4.1

#include <gtk/gtk.h>
#include <webkit2/webkit2.h>
#include <stdlib.h>
#include <string.h>

// The one host allowed to ask for the microphone. Written once, before the
// handler below is ever reached.
static char allowed_host[256];

// Nothing in WebKitGTK ties a permission request back to the frame that made
// it, so the check is against what the view is currently showing. That is
// enough here: the window only ever holds this one site, and a page that has
// navigated elsewhere is exactly the page that should not be recording.
static gboolean showing_allowed_host(WebKitWebView *view) {
    const gchar *uri = webkit_web_view_get_uri(view);
    if (uri == NULL || strncmp(uri, "https://", 8) != 0) {
        return FALSE;
    }
    const char *host = uri + 8;
    size_t length = strlen(allowed_host);
    if (strncmp(host, allowed_host, length) != 0) {
        return FALSE;
    }
    // Only a whole label matches, so a longer host that merely starts with the
    // allowed one cannot pass by sharing a prefix.
    char after = host[length];
    return after == '\0' || after == '/' || after == ':' || after == '?' || after == '#';
}

static gboolean on_permission_request(WebKitWebView *view, WebKitPermissionRequest *request, gpointer data) {
    if (!showing_allowed_host(view)) {
        return FALSE; // unhandled, which WebKit reads as a refusal
    }
    if (WEBKIT_IS_USER_MEDIA_PERMISSION_REQUEST(request)) {
        WebKitUserMediaPermissionRequest *media = WEBKIT_USER_MEDIA_PERMISSION_REQUEST(request);
        if (webkit_user_media_permission_is_for_video_device(media)) {
            webkit_permission_request_deny(request); // a phone has no camera
        } else {
            webkit_permission_request_allow(request);
        }
        return TRUE;
    }
    if (WEBKIT_IS_DEVICE_INFO_PERMISSION_REQUEST(request)) {
        // Without this enumerateDevices() returns entries with blank labels,
        // and the page's earpiece and microphone pickers come up empty.
        webkit_permission_request_allow(request);
        return TRUE;
    }
    return FALSE;
}

#if WEBKIT_CHECK_VERSION(2, 42, 0)
// enable_feature turns on one of WebKitGTK's runtime features by name. They are
// looked up rather than named in a header, because the list is whatever this
// build was compiled with: a feature that is not in it is not there to switch
// on, and asking for it by name costs a walk of a list of a few hundred.
static void enable_feature(WebKitSettings *settings, const char *identifier) {
    WebKitFeatureList *features = webkit_settings_get_all_features();
    for (gsize i = 0; i < webkit_feature_list_get_length(features); i++) {
        WebKitFeature *feature = webkit_feature_list_get(features, i);
        if (g_strcmp0(webkit_feature_get_identifier(feature), identifier) == 0) {
            webkit_settings_set_feature_enabled(settings, feature, TRUE);
            break;
        }
    }
    webkit_feature_list_unref(features);
}
#endif

static void configure_webview(WebKitWebView *view) {
    WebKitSettings *settings = webkit_web_view_get_settings(view);

    // Off by default in WebKitGTK, and while it is off navigator.mediaDevices
    // is not merely empty, it is undefined.
    webkit_settings_set_enable_media_stream(settings, TRUE);
#if WEBKIT_CHECK_VERSION(2, 38, 0)
    // From 2.38 the media-stream switch alone is not enough; capture sits
    // behind the WebRTC switch as well.
    webkit_settings_set_enable_webrtc(settings, TRUE);
#endif
    // The page rings before anyone has had a chance to click on it.
    webkit_settings_set_media_playback_requires_user_gesture(settings, FALSE);

#if WEBKIT_CHECK_VERSION(2, 42, 0)
    // WebTransport is compiled into WebKitGTK and left switched off: the
    // feature is marked testable rather than stable, so nothing turns it on for
    // you, and a feature that is off is a global that is not there for the page
    // to find. The page cannot ask for it, so it is asked for here, next to the
    // other two switches this app exists to flip. Whether the site uses it is
    // the site's business; this only stops the webview being the reason it
    // cannot try.
    enable_feature(settings, "WebTransport");
#endif

    g_signal_connect(view, "permission-request", G_CALLBACK(on_permission_request), NULL);
}

static WebKitWebView *find_webview(GtkWidget *widget) {
    if (WEBKIT_IS_WEB_VIEW(widget)) {
        return WEBKIT_WEB_VIEW(widget);
    }
    if (!GTK_IS_CONTAINER(widget)) {
        return NULL;
    }
    GList *children = gtk_container_get_children(GTK_CONTAINER(widget));
    WebKitWebView *found = NULL;
    for (GList *child = children; child != NULL && found == NULL; child = child->next) {
        found = find_webview(GTK_WIDGET(child->data));
    }
    g_list_free(children);
    return found;
}

// The window, once install below has found it, and where it was when it was last
// put away.
static GtkWindow *main_window;
static gboolean placed;
static GdkRectangle place;

static gboolean remember_position_now(gpointer data) {
    if (main_window == NULL || !gtk_widget_get_visible(GTK_WIDGET(main_window)) ||
        gtk_window_is_maximized(main_window)) {
        return G_SOURCE_REMOVE;
    }
    gtk_window_get_position(main_window, &place.x, &place.y);
    gtk_window_get_size(main_window, &place.width, &place.height);
    placed = TRUE;
    return G_SOURCE_REMOVE;
}

static gboolean restore_position_now(gpointer data) {
    if (!placed || gtk_widget_get_visible(GTK_WIDGET(main_window))) {
        return G_SOURCE_REMOVE;
    }
    // A monitor can be unplugged in the meantime, and a window that comes back
    // where there is no screen is a window that does not come back.
    GdkDisplay *display = gtk_widget_get_display(GTK_WIDGET(main_window));
    for (int i = 0; i < gdk_display_get_n_monitors(display); i++) {
        GdkRectangle screen;
        gdk_monitor_get_geometry(gdk_display_get_monitor(display, i), &screen);
        if (gdk_rectangle_intersect(&screen, &place, NULL)) {
            gtk_window_move(main_window, place.x, place.y);
            break;
        }
    }
    return G_SOURCE_REMOVE;
}

// Wails hides and shows in idle callbacks as well, and those run in the order
// they were added.
static void remember_position(void) {
    gdk_threads_add_idle(remember_position_now, NULL);
}

static void restore_position(void) {
    gdk_threads_add_idle(restore_position_now, NULL);
}

static int attempts_left = 100;

// Wails keeps its GtkWindow and WebKitWebView to itself, so the view is found
// by walking down from the toplevels instead. It may not exist yet when this
// first runs, hence the retry; 100 turns at 50ms is five seconds, far longer
// than a window takes to appear and still finite if something has gone wrong.
static gboolean install(gpointer data) {
    GList *toplevels = gtk_window_list_toplevels();
    WebKitWebView *view = NULL;
    for (GList *window = toplevels; window != NULL && view == NULL; window = window->next) {
        view = find_webview(GTK_WIDGET(window->data));
    }
    g_list_free(toplevels);

    if (view != NULL) {
        main_window = GTK_WINDOW(gtk_widget_get_toplevel(GTK_WIDGET(view)));
        configure_webview(view);
        return G_SOURCE_REMOVE;
    }
    return (--attempts_left > 0) ? G_SOURCE_CONTINUE : G_SOURCE_REMOVE;
}

static void grant_microphone_access(const char *host) {
    g_strlcpy(allowed_host, host, sizeof(allowed_host));
    g_timeout_add(50, install, NULL);
}
*/
import "C"

import "unsafe"

// rememberPosition notes where the window is, and goes before hiding it. An X11
// window manager forgets a window that is hidden and finds a new place for it
// when it is shown. Wails can tell and set a position, but tells it from the
// corner of the desktop and sets it from the corner of the monitor. On Wayland
// no program can do either, and this does nothing.
func rememberPosition() {
	C.remember_position()
}

// restorePosition puts the window back there, and goes before showing it.
func restorePosition() {
	C.restore_position()
}

// grantMicrophoneAccess teaches the WebKitGTK view to answer a getUserMedia
// call from host, which it otherwise refuses without asking anyone.
func grantMicrophoneAccess(host string) {
	cHost := C.CString(host)
	defer C.free(unsafe.Pointer(cHost))
	C.grant_microphone_access(cHost)
}
