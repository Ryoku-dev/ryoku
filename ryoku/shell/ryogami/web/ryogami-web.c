/*
 * ryogami-web: a WebKitGTK layer-shell host for Wallpaper Engine Web
 * wallpapers. One process owns all web outputs on the session, sharing one
 * WebKitWebContext (and therefore one WebKitNetworkProcess). Each output has
 * its own GtkWindow/WebKitWebView (and its own WebKitWebProcess).
 *
 * Stdin is line based:
 *   V<output>\t<root>\t<entry>\t<fit>\t<x>\t<y>\t<width>\t<height>\t<scale>\t<model>\t<mute>\t<volume>\t<gen>
 *       create or replace an output's view from an item root and entry path
 *   R<output>
 *       destroy an output's view
 *   P<output>\t<json>
 *       deliver applyUserProperties/applyGeneralProperties payload to one view
 *   S<output>\t<mute>\t<volume>
 *       set one view's audio mute flag (0/1) and volume (0-100)
 *   A<json>
 *       deliver a stereo audio spectrum frame to every view
 *
 * Stdout reports "READY <output> <gen>" and "LOST <output> <gen>" so the
 * daemon can ignore state messages from superseded views.
 */
#include <gtk/gtk.h>
#include <webkit2/webkit2.h>
#include <gtk-layer-shell.h>
#include <gio/gunixinputstream.h>
#include <errno.h>
#include <fcntl.h>
#include <limits.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>

typedef struct {
    GtkWidget *window;
    WebKitWebView *view;
    gboolean loaded;
    gboolean closing;
    gboolean load_failed;
    gboolean muted;
    int volume;
    gchar *last_props;
    gchar *pending_audio;
    GdkMonitor *monitor;
    gchar *root;
    gchar *entry;
    gchar *host;
    gchar *output;
    gchar *fit;
    gchar *model;
    int x;
    int y;
    int width;
    int height;
    double view_scale;
    gint64 view_gen;
    guint recreate_source;
    int crashes;
    gint64 last_crash_us;
} WebView;

typedef struct {
    gchar *path;
    int fd;
} SchemeRoot;

typedef struct {
    gchar *line;
} StdinLine;

static GHashTable *views = NULL;
static GHashTable *scheme_roots = NULL;
static guint next_host_id = 0;
static GSocketListener *proxy_sink = NULL;

static void free_scheme_root(gpointer data)
{
    SchemeRoot *root = data;
    if (!root)
        return;
    if (root->fd >= 0)
        close(root->fd);
    g_free(root->path);
    g_free(root);
}

static void eval_done(GObject *object, GAsyncResult *result, gpointer data);

static void apply_properties(WebView *state, const gchar *json)
{
    if (!state || state->closing || !json || !*json)
        return;
    if (state->last_props != json) {
        g_free(state->last_props);
        state->last_props = g_strdup(json);
    }
    if (!state->loaded)
        return;
    gchar *script = g_strdup_printf(
        "(function(f){try{var l=window.wallpaperPropertyListener;if(l&&typeof l.applyUserProperties==='function'&&f.properties)l.applyUserProperties(f.properties);if(l&&typeof l.applyGeneralProperties==='function'&&f.general)l.applyGeneralProperties(f.general);}catch(e){console.error('ryogami-web properties: '+e);}})(%s);",
        json);
    webkit_web_view_evaluate_javascript(state->view, script, -1, NULL, NULL, NULL, eval_done, NULL);
    g_free(script);
}

static void apply_audio(WebView *state, const gchar *json)
{
    if (!state || state->closing || !json || !*json)
        return;
    if (!state->loaded) {
        g_free(state->pending_audio);
        state->pending_audio = g_strdup(json);
        return;
    }
    gchar *script = g_strdup_printf(
        "(function(a){window.__ryogamiAudioFrame=a;try{if(typeof window.__ryogamiAudioListener==='function')window.__ryogamiAudioListener(a);}catch(e){console.error('ryogami-web audio: '+e);}})(%s);",
        json);
    webkit_web_view_evaluate_javascript(state->view, script, -1, NULL, NULL, NULL, eval_done, NULL);
    g_free(script);
}

static void apply_volume_script(WebView *state)
{
    if (!state || state->closing || !state->loaded || !state->view)
        return;
    double scale = state->volume / 100.0;
    if (scale < 0.0)
        scale = 0.0;
    if (scale > 1.0)
        scale = 1.0;
    char vol_buf[G_ASCII_DTOSTR_BUF_SIZE];
    g_ascii_formatd(vol_buf, sizeof(vol_buf), "%.6g", scale);
    gchar *script = g_strdup_printf(
        "if(typeof window.__ryogamiSetAudioVolume==='function')window.__ryogamiSetAudioVolume(%s);",
        vol_buf);
    webkit_web_view_evaluate_javascript(state->view, script, -1, NULL, NULL, NULL, eval_done, NULL);
    g_free(script);
}

static void set_audio_state(WebView *state, gboolean muted, int volume)
{
    if (!state || state->closing)
        return;
    if (volume < 0)
        volume = 0;
    if (volume > 100)
        volume = 100;
    state->muted = muted;
    state->volume = volume;
    if (!state->view)
        return;
    webkit_web_view_set_is_muted(state->view, state->muted || state->volume <= 0);
    apply_volume_script(state);
}

static void broadcast_properties(const gchar *json)
{
    if (!views || !json || !*json)
        return;
    GHashTableIter iter;
    gpointer value;
    g_hash_table_iter_init(&iter, views);
    while (g_hash_table_iter_next(&iter, NULL, &value))
        apply_properties(value, json);
}

static void broadcast_audio(const gchar *json)
{
    if (!views || !json || !*json)
        return;
    GHashTableIter iter;
    gpointer value;
    g_hash_table_iter_init(&iter, views);
    while (g_hash_table_iter_next(&iter, NULL, &value))
        apply_audio(value, json);
}

static void finish_request_error(WebKitURISchemeRequest *request, int code, const gchar *message)
{
    GError *error = g_error_new_literal(G_IO_ERROR, code, message);
    webkit_uri_scheme_request_finish_error(request, error);
    g_error_free(error);
}

static void handle_scheme_request(WebKitURISchemeRequest *request, gpointer data)
{
    (void)data;
    GError *error = NULL;
    const gchar *request_uri = webkit_uri_scheme_request_get_uri(request);
    GUri *uri = g_uri_parse(request_uri ? request_uri : "", G_URI_FLAGS_PARSE_RELAXED, &error);
    if (!uri) {
        finish_request_error(request, G_IO_ERROR_INVALID_ARGUMENT, "Invalid URI");
        if (error)
            g_error_free(error);
        return;
    }
    const gchar *host = g_uri_get_host(uri);
    const gchar *path = g_uri_get_path(uri);
    SchemeRoot *root = (host && scheme_roots) ? g_hash_table_lookup(scheme_roots, host) : NULL;
    if (!root || root->fd < 0 || !path || path[0] != '/') {
        g_uri_unref(uri);
        finish_request_error(request, G_IO_ERROR_NOT_FOUND, "Not found");
        return;
    }
    const gchar *rel = path;
    while (*rel == '/')
        rel++;
    if (!*rel) {
        g_uri_unref(uri);
        finish_request_error(request, G_IO_ERROR_NOT_FOUND, "Not found");
        return;
    }

    gchar **parts = g_strsplit(rel, "/", -1);
    gboolean safe = TRUE;
    guint count = 0;
    const gchar *last_name = NULL;
    for (guint i = 0; parts[i]; i++) {
        if (!parts[i][0] || !strcmp(parts[i], "."))
            continue;
        if (!strcmp(parts[i], "..")) {
            safe = FALSE;
            break;
        }
        count++;
        last_name = parts[i];
    }

    int file_fd = -1;
    if (safe && count > 0) {
        int current = root->fd;
        gboolean close_current = FALSE;
        guint seen = 0;
        for (guint i = 0; parts[i] && seen < count; i++) {
            const gchar *part = parts[i];
            if (!part[0] || !strcmp(part, "."))
                continue;
            seen++;
            gboolean last = seen == count;
            int flags = O_RDONLY | O_CLOEXEC | O_NOFOLLOW | O_NONBLOCK;
            if (!last)
                flags |= O_DIRECTORY;
            int next = openat(current, part, flags);
            if (close_current)
                close(current);
            close_current = FALSE;
            current = -1;
            if (next < 0)
                break;
            if (last) {
                file_fd = next;
                break;
            }
            current = next;
            close_current = TRUE;
        }
        if (close_current && current >= 0)
            close(current);
    }

    gint64 size = -1;
    gchar *mime = NULL;
    if (file_fd >= 0) {
        struct stat st;
        if (fstat(file_fd, &st) == 0 && S_ISREG(st.st_mode)) {
            size = (gint64)st.st_size;
            gchar *guessed = g_content_type_guess(last_name ? last_name : "", NULL, 0, NULL);
            if (guessed) {
                mime = g_content_type_get_mime_type(guessed);
                g_free(guessed);
            }
        } else {
            close(file_fd);
            file_fd = -1;
        }
    }
    g_strfreev(parts);
    g_uri_unref(uri);
    if (file_fd < 0) {
        g_free(mime);
        finish_request_error(request, G_IO_ERROR_NOT_FOUND, "Not found");
        return;
    }

    GInputStream *stream = g_unix_input_stream_new(file_fd, TRUE);
    if (!stream) {
        close(file_fd);
        g_free(mime);
        finish_request_error(request, G_IO_ERROR_NOT_FOUND, "Not found");
        return;
    }
    webkit_uri_scheme_request_finish(request, stream, size,
                                     (mime && *mime) ? mime : "application/octet-stream");
    g_free(mime);
    g_object_unref(stream);
}

static void destroy_view(WebView *state)
{
    if (!state)
        return;
    state->closing = TRUE;
    if (state->recreate_source) {
        g_source_remove(state->recreate_source);
        state->recreate_source = 0;
    }
    if (views && g_hash_table_lookup(views, state->output) == state)
        g_hash_table_remove(views, state->output);
    if (state->host && scheme_roots)
        g_hash_table_remove(scheme_roots, state->host);
    if (state->view) {
        g_signal_handlers_disconnect_by_data(state->view, state);
        state->view = NULL;
    }
    if (state->window) {
        gtk_widget_destroy(state->window);
        state->window = NULL;
    }
    g_free(state->last_props);
    g_free(state->pending_audio);
    g_free(state->root);
    g_free(state->entry);
    g_free(state->host);
    g_free(state->output);
    g_free(state->fit);
    g_free(state->model);
    g_free(state);
}

static void remove_view(const gchar *output)
{
    if (!views || !output || !*output)
        return;
    WebView *state = g_hash_table_lookup(views, output);
    if (state)
        destroy_view(state);
}

static void eval_done(GObject *object, GAsyncResult *result, gpointer data)
{
    (void)data;
    GError *error = NULL;
    JSCValue *value = webkit_web_view_evaluate_javascript_finish(WEBKIT_WEB_VIEW(object), result, &error);
    if (error) {
        g_printerr("ryogami-web: javascript: %s\n", error->message);
        g_error_free(error);
    }
    if (value)
        g_object_unref(value);
}

static void load_changed(WebKitWebView *view, WebKitLoadEvent event, gpointer data)
{
    (void)view;
    WebView *state = data;
    if (!state || state->closing)
        return;
    if (event == WEBKIT_LOAD_STARTED) {
        state->load_failed = FALSE;
        state->loaded = FALSE;
        return;
    }
    if (event != WEBKIT_LOAD_FINISHED)
        return;
    if (state->load_failed) {
        state->loaded = FALSE;
        return;
    }
    state->loaded = TRUE;
    if (state->last_props)
        apply_properties(state, state->last_props);
    apply_volume_script(state);
    if (state->pending_audio) {
        gchar *json = state->pending_audio;
        state->pending_audio = NULL;
        apply_audio(state, json);
        g_free(json);
    }
    g_print("READY %s %" G_GINT64_FORMAT "\n",
            state->output ? state->output : "", state->view_gen);
    fflush(stdout);
}

static gboolean load_failed(WebKitWebView *view, WebKitLoadEvent event,
                            const gchar *failing_uri, GError *error, gpointer data)
{
    (void)view;
    (void)event;
    (void)failing_uri;
    WebView *state = data;
    if (!state || state->closing)
        return FALSE;
    if (error && g_error_matches(error, G_IO_ERROR, G_IO_ERROR_CANCELLED))
        return FALSE;
    state->load_failed = TRUE;
    state->loaded = FALSE;
    g_printerr("ryogami-web: load failed on %s: %s\n",
               state->output ? state->output : "",
               error ? error->message : "unknown error");
    fflush(stderr);
    g_print("LOST %s %" G_GINT64_FORMAT "\n",
            state->output ? state->output : "", state->view_gen);
    fflush(stdout);
    return TRUE;
}

static void create_view(const gchar *output, const gchar *root, const gchar *entry,
                        const gchar *fit, int x, int y, int width, int height,
                        double view_scale, const gchar *model, gint64 view_gen,
                        gboolean muted, int volume, const gchar *initial_props,
                        const gchar *initial_audio, int crashes, gint64 last_crash_us);
static gboolean recreate_crashed_view(gpointer data);

static void web_process_terminated(WebKitWebView *view, WebKitWebProcessTerminationReason reason, gpointer data)
{
    (void)view;
    WebView *state = data;
    if (!state || state->closing)
        return;
    g_printerr("ryogami-web: web process terminated (%d) on %s\n", (int)reason, state->output ? state->output : "");
    fflush(stderr);
    state->loaded = FALSE;
    g_print("LOST %s %" G_GINT64_FORMAT "\n",
            state->output ? state->output : "", state->view_gen);
    fflush(stdout);
    gint64 now = g_get_monotonic_time();
    if (now - state->last_crash_us > 60 * G_USEC_PER_SEC)
        state->crashes = 0;
    state->crashes++;
    state->last_crash_us = now;
    if (state->crashes > 5) {
        g_printerr("ryogami-web: web process keeps dying on %s; restarting host\n",
                   state->output ? state->output : "");
        fflush(stderr);
        exit(1);
    }
    if (state->recreate_source == 0) {
        if (state->window)
            gtk_widget_hide(state->window);
        guint delay = 1000 * (guint)state->crashes;
        if (delay > 8000)
            delay = 8000;
        state->recreate_source = g_timeout_add(delay, recreate_crashed_view, state);
    }
}

static gboolean recreate_crashed_view(gpointer data)
{
    WebView *old = data;
    if (!old || old->closing)
        return G_SOURCE_REMOVE;
    old->recreate_source = 0;
    if (!views || g_hash_table_lookup(views, old->output) != old)
        return G_SOURCE_REMOVE;

    gchar *output = g_strdup(old->output);
    gchar *root = g_strdup(old->root);
    gchar *entry = g_strdup(old->entry);
    gchar *fit = g_strdup(old->fit);
    gchar *model = g_strdup(old->model);
    gchar *props = g_strdup(old->last_props);
    gchar *audio = g_strdup(old->pending_audio);
    int x = old->x, y = old->y, width = old->width, height = old->height;
    double view_scale = old->view_scale;
    gint64 view_gen = old->view_gen;
    gboolean muted = old->muted;
    int volume = old->volume;
    int crashes = old->crashes;
    gint64 last_crash_us = old->last_crash_us;
    destroy_view(old);
    create_view(output, root, entry, fit, x, y, width, height, view_scale, model,
                view_gen, muted, volume, props, audio, crashes, last_crash_us);
    g_free(output);
    g_free(root);
    g_free(entry);
    g_free(fit);
    g_free(model);
    g_free(props);
    g_free(audio);
    return G_SOURCE_REMOVE;
}

static GdkMonitor *pick_monitor(GdkDisplay *display, int x, int y, int width, int height, const char *model)
{
    int count = gdk_display_get_n_monitors(display);
    GdkMonitor *best = NULL;
    if (width > 0 && height > 0) {
        for (int i = 0; i < count; i++) {
            GdkMonitor *m = gdk_display_get_monitor(display, i);
            GdkRectangle geo;
            gdk_monitor_get_geometry(m, &geo);
            if (geo.x == x && geo.y == y && geo.width == width && geo.height == height) {
                best = m;
                break;
            }
        }
    }
    if (!best && model && *model) {
        for (int i = 0; i < count; i++) {
            GdkMonitor *m = gdk_display_get_monitor(display, i);
            const char *mm = gdk_monitor_get_model(m);
            if (mm && !strcmp(model, mm)) {
                GdkRectangle geo;
                gdk_monitor_get_geometry(m, &geo);
                if (!best || (geo.width == width && geo.height == height))
                    best = m;
            }
        }
    }
    if (!best && width > 0 && height > 0) {
        for (int i = 0; i < count; i++) {
            GdkMonitor *m = gdk_display_get_monitor(display, i);
            GdkRectangle geo;
            gdk_monitor_get_geometry(m, &geo);
            if (geo.width == width && geo.height == height) {
                best = m;
                break;
            }
        }
    }
    if (!best && count > 0)
        best = gdk_display_get_monitor(display, 0);
    if (best) {
        GdkRectangle geo;
        gdk_monitor_get_geometry(best, &geo);
        const char *mm = gdk_monitor_get_model(best);
        g_printerr("ryogami-web: monitor %s %dx%d+%d+%d\n", mm ? mm : "?", geo.width, geo.height, geo.x, geo.y);
    }
    return best;
}

static gboolean window_realized(GtkWidget *widget, gpointer data)
{
    (void)data;
    GdkWindow *window = gtk_widget_get_window(widget);
    if (!window)
        return FALSE;
    cairo_region_t *empty = cairo_region_create();
    gdk_window_input_shape_combine_region(window, empty, 0, 0);
    cairo_region_destroy(empty);
    return FALSE;
}

static gchar *build_audio_bootstrap_js(double audio_volume)
{
    if (audio_volume < 0.0)
        audio_volume = 0.0;
    if (audio_volume > 1.0)
        audio_volume = 1.0;
    char vol_buf[G_ASCII_DTOSTR_BUF_SIZE];
    g_ascii_formatd(vol_buf, sizeof(vol_buf), "%.6g", audio_volume);
    return g_strdup_printf(
        "(function(){"
        "var vol=%s;"
        "function clamp(v){v=Number(v);if(!isFinite(v))return 0;return v<0?0:(v>1?1:v);}"
        "try{if(window.parent&&window.parent!==window&&typeof window.parent.__ryogamiAudioVolume==='number')vol=window.parent.__ryogamiAudioVolume;}catch(e){}"
        "window.__ryogamiAudioVolume=clamp(vol);"
        "var base=typeof WeakMap==='function'?new WeakMap():null;"
        "var desc=null;"
        "function baseVol(el){if(base&&base.has(el))return base.get(el);var v=1;try{v=desc.get.call(el);}catch(e){}if(!isFinite(v))v=1;if(base)base.set(el,v);return v;}"
        "function apply(el){if(!el||!desc)return;try{desc.set.call(el,clamp(baseVol(el)*window.__ryogamiAudioVolume));}catch(e){}}"
        "if(window.HTMLMediaElement&&HTMLMediaElement.prototype){"
        "var proto=HTMLMediaElement.prototype;"
        "desc=Object.getOwnPropertyDescriptor(proto,'volume');"
        "if(desc&&desc.get&&desc.set&&!proto.__ryogamiVolumePatched){"
        "Object.defineProperty(proto,'__ryogamiVolumePatched',{value:true});"
        "Object.defineProperty(proto,'volume',{configurable:true,enumerable:desc.enumerable,"
        "get:function(){return baseVol(this);},"
        "set:function(v){v=Number(v);if(!isFinite(v))return;v=clamp(v);if(base)base.set(this,v);try{desc.set.call(this,clamp(v*window.__ryogamiAudioVolume));}catch(e){}}});"
        "var play=proto.play;"
        "if(typeof play==='function'){proto.play=function(){apply(this);return play.apply(this,arguments);};}"
        "window.__ryogamiApplyMediaVolume=function(){try{var els=document.querySelectorAll('audio,video');for(var i=0;i<els.length;i++)apply(els[i]);}catch(e){}};"
        "document.addEventListener('play',function(e){if(e&&e.target)apply(e.target);},true);"
        "try{new MutationObserver(function(){window.__ryogamiApplyMediaVolume();}).observe(document,{childList:true,subtree:true});}catch(e){}"
        "try{window.__ryogamiApplyMediaVolume();}catch(e){}"
        "}else{window.__ryogamiApplyMediaVolume=function(){};}"
        "}else{window.__ryogamiApplyMediaVolume=function(){};}"
        "var contexts=[];"
        "var hasWeakRef=typeof WeakRef==='function';"
        "function pruneContexts(){if(!hasWeakRef)return;var live=[];for(var i=0;i<contexts.length;i++){var g=null;try{g=contexts[i].deref();}catch(e){}if(g)live.push(contexts[i]);}contexts=live;}"
        "function registerContext(master){if(hasWeakRef){try{if(contexts.length>=64)pruneContexts();contexts.push(new WeakRef(master));return;}catch(e){}}contexts.push(master);}"
        "function eachContext(fn){if(hasWeakRef)pruneContexts();for(var i=0;i<contexts.length;i++){var g=hasWeakRef?contexts[i].deref():contexts[i];if(g){try{fn(g);}catch(e){}}}}"
        "window.__ryogamiApplyContextsVolume=function(){eachContext(function(g){g.gain.value=window.__ryogamiAudioVolume;});};"
        "var NativeAC=window.AudioContext||window.webkitAudioContext;"
        "if(typeof NativeAC==='function'){"
        "var WrappedAC=function(){"
        "var args=Array.prototype.slice.call(arguments);"
        "var ctx;"
        "try{ctx=(typeof Reflect!=='undefined'&&Reflect.construct)?Reflect.construct(NativeAC,args):new NativeAC();}catch(e){return new NativeAC();}"
        "try{"
        "var dest=ctx.destination;"
        "var master=ctx.createGain();"
        "master.gain.value=window.__ryogamiAudioVolume;"
        "master.connect(dest);"
        "Object.defineProperty(ctx,'destination',{configurable:true,get:function(){return master;}});"
        "registerContext(master);"
        "var close=ctx.close;"
        "if(typeof close==='function'){ctx.close=function(){for(var i=contexts.length-1;i>=0;i--){var entry=contexts[i];var g=entry;try{if(entry&&typeof entry.deref==='function')g=entry.deref();}catch(e){g=null;}if(g===master){contexts.splice(i,1);}}return close.apply(ctx,arguments);};}"
        "}catch(e){}"
        "return ctx;"
        "};"
        "WrappedAC.prototype=NativeAC.prototype;"
        "try{window.AudioContext=WrappedAC;}catch(e){}"
        "try{if(window.webkitAudioContext)window.webkitAudioContext=WrappedAC;}catch(e){}"
        "}"
        "window.__ryogamiSetAudioVolume=function(v){var c=clamp(v);window.__ryogamiAudioVolume=c;if(typeof window.__ryogamiApplyMediaVolume==='function')window.__ryogamiApplyMediaVolume();window.__ryogamiApplyContextsVolume();for(var i=0;i<window.frames.length;i++){try{var f=window.frames[i];if(f&&typeof f.__ryogamiSetAudioVolume==='function')f.__ryogamiSetAudioVolume(c);}catch(e){}}};"
        "})();",
        vol_buf);
}

static gchar *build_bootstrap_js(double view_scale)
{
    /* GTK's fractional scaling makes screen.width report physical pixels on
       monitors scaled below 1 (1920 on DP-1) while the CSS viewport is logical
       (1600). Pages such as p5 wallpapers size their canvas from screen.width,
       which shifts the content off-centre and clips it. Pin the Screen metrics
       to the viewport so display-size and canvas-size agree. */
    /* GTK3 Wayland rounds fractional outputs up to an integer scale factor
       (2 on DP-1/DP-2), and WebKit reports that as devicePixelRatio. Canvas
       wallpapers such as p5 then allocate four times the pixels and each
       WebKitWebProcess grows by hundreds of MB. Pin devicePixelRatio to the
       real physical/logical scale passed by the daemon so canvas backing
       stores match the monitor instead. */
    gchar *dpr_js = NULL;
    if (view_scale > 0.0) {
        char scale_buf[G_ASCII_DTOSTR_BUF_SIZE];
        g_ascii_formatd(scale_buf, sizeof(scale_buf), "%.6g", view_scale);
        dpr_js = g_strdup_printf(
            "try{Object.defineProperty(window,'devicePixelRatio',{configurable:true,get:function(){return %s;}});}catch(e){}",
            scale_buf);
    }
    gchar *bootstrap_js = g_strdup_printf(
        "(function(){"
        "%s"
        "try{var s=window.screen;"
        "function pin(n,v){try{Object.defineProperty(s,n,{configurable:true,get:v});}catch(e){}}"
        "pin('width',function(){return window.innerWidth;});"
        "pin('height',function(){return window.innerHeight;});"
        "pin('availWidth',function(){return window.innerWidth;});"
        "pin('availHeight',function(){return window.innerHeight;});"
        "}catch(e){}"
        "if(typeof window.wallpaperRegisterAudioListener!=='function'){window.wallpaperRegisterAudioListener=function(cb){if(typeof cb!=='function')return;window.__ryogamiAudioListener=cb;if(window.__ryogamiAudioFrame){try{cb(window.__ryogamiAudioFrame);}catch(e){}}};}"
        "})();",
        dpr_js ? dpr_js : "");
    g_free(dpr_js);
    return bootstrap_js;
}

static gboolean decide_policy(WebKitWebView *view, WebKitPolicyDecision *decision,
                              WebKitPolicyDecisionType type, gpointer data)
{
    (void)view;
    WebView *state = data;
    if (type == WEBKIT_POLICY_DECISION_TYPE_NEW_WINDOW_ACTION) {
        webkit_policy_decision_ignore(decision);
        return TRUE;
    }
    if (type == WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION) {
        if (!WEBKIT_IS_NAVIGATION_POLICY_DECISION(decision))
            return FALSE;
        WebKitNavigationPolicyDecision *nav = WEBKIT_NAVIGATION_POLICY_DECISION(decision);
        WebKitNavigationAction *action = webkit_navigation_policy_decision_get_navigation_action(nav);
        WebKitURIRequest *request = action ? webkit_navigation_action_get_request(action) : NULL;
        const gchar *uri = request ? webkit_uri_request_get_uri(request) : NULL;
        gboolean allowed = FALSE;
        if (uri && !strcmp(uri, "about:blank"))
            allowed = TRUE;
        else if (uri && state && state->host) {
            gchar *prefix = g_strdup_printf("ryogami://%s/", state->host);
            allowed = g_str_has_prefix(uri, prefix);
            g_free(prefix);
        }
        if (!allowed) {
            webkit_policy_decision_ignore(decision);
            return TRUE;
        }
        return FALSE;
    }
    if (type == WEBKIT_POLICY_DECISION_TYPE_RESPONSE) {
        if (!WEBKIT_IS_RESPONSE_POLICY_DECISION(decision))
            return FALSE;
        WebKitResponsePolicyDecision *response = WEBKIT_RESPONSE_POLICY_DECISION(decision);
        WebKitURIResponse *res = webkit_response_policy_decision_get_response(response);
        const gchar *uri = res ? webkit_uri_response_get_uri(res) : NULL;
        if (uri && g_str_has_prefix(uri, "file:")) {
            webkit_policy_decision_ignore(decision);
            return TRUE;
        }
    }
    return FALSE;
}

static void create_view(const gchar *output, const gchar *root, const gchar *entry,
                        const gchar *fit, int x, int y, int width, int height,
                        double view_scale, const gchar *model, gint64 view_gen,
                        gboolean muted, int volume, const gchar *initial_props,
                        const gchar *initial_audio, int crashes, gint64 last_crash_us)
{
    if (!views || !output || !*output || !root || !*root || !entry || !*entry) {
        g_printerr("ryogami-web: invalid view spec\n");
        return;
    }
    char resolved_root[PATH_MAX];
    if (!realpath(root, resolved_root)) {
        g_printerr("ryogami-web: invalid root %s\n", root);
        return;
    }
    int root_fd = open(resolved_root, O_RDONLY | O_DIRECTORY | O_CLOEXEC | O_NOFOLLOW);
    if (root_fd < 0) {
        g_printerr("ryogami-web: cannot open root %s\n", resolved_root);
        return;
    }
    remove_view(output);

    WebView *state = g_new0(WebView, 1);
    state->output = g_strdup(output);
    state->root = g_strdup(resolved_root);
    state->entry = g_strdup(entry);
    state->fit = g_strdup(fit && *fit ? fit : "cover");
    state->model = g_strdup(model ? model : "");
    state->x = x;
    state->y = y;
    state->width = width;
    state->height = height;
    state->view_scale = view_scale;
    state->view_gen = view_gen;
    state->muted = muted;
    state->volume = volume < 0 ? 0 : (volume > 100 ? 100 : volume);
    state->crashes = crashes;
    state->last_crash_us = last_crash_us;
    if (initial_props && *initial_props)
        state->last_props = g_strdup(initial_props);
    if (initial_audio && *initial_audio)
        state->pending_audio = g_strdup(initial_audio);
    if (!scheme_roots)
        scheme_roots = g_hash_table_new_full(g_str_hash, g_str_equal, g_free, free_scheme_root);
    state->host = g_strdup_printf("w%u", ++next_host_id);
    SchemeRoot *scheme_root = g_new0(SchemeRoot, 1);
    scheme_root->path = g_strdup(state->root);
    scheme_root->fd = root_fd;
    g_hash_table_replace(scheme_roots, g_strdup(state->host), scheme_root);

    state->window = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    GdkDisplay *display = gtk_widget_get_display(state->window);
    state->monitor = pick_monitor(display, x, y, width, height, state->model);
    (void)state->fit;

    gtk_layer_init_for_window(GTK_WINDOW(state->window));
    gtk_layer_set_namespace(GTK_WINDOW(state->window), "ryogami-web");
    gtk_layer_set_layer(GTK_WINDOW(state->window), GTK_LAYER_SHELL_LAYER_BACKGROUND);
    if (state->monitor)
        gtk_layer_set_monitor(GTK_WINDOW(state->window), state->monitor);
    gtk_layer_set_anchor(GTK_WINDOW(state->window), GTK_LAYER_SHELL_EDGE_TOP, TRUE);
    gtk_layer_set_anchor(GTK_WINDOW(state->window), GTK_LAYER_SHELL_EDGE_BOTTOM, TRUE);
    gtk_layer_set_anchor(GTK_WINDOW(state->window), GTK_LAYER_SHELL_EDGE_LEFT, TRUE);
    gtk_layer_set_anchor(GTK_WINDOW(state->window), GTK_LAYER_SHELL_EDGE_RIGHT, TRUE);
    /* -1 lets the background surface ignore the panel's reserved strip and cover
       the whole output, including the gaps between the bar islands. */
    gtk_layer_set_exclusive_zone(GTK_WINDOW(state->window), -1);
    gtk_layer_set_keyboard_mode(GTK_WINDOW(state->window), GTK_LAYER_SHELL_KEYBOARD_MODE_NONE);
    gtk_window_set_decorated(GTK_WINDOW(state->window), FALSE);
    gtk_window_set_title(GTK_WINDOW(state->window), "ryogami-web");
    gtk_window_set_skip_taskbar_hint(GTK_WINDOW(state->window), TRUE);
    gtk_window_set_skip_pager_hint(GTK_WINDOW(state->window), TRUE);
    if (width > 0 && height > 0)
        gtk_window_set_default_size(GTK_WINDOW(state->window), width, height);

    WebKitUserContentManager *content = webkit_user_content_manager_new();
    gchar *bootstrap_js = build_bootstrap_js(view_scale);
    WebKitUserScript *bootstrap = webkit_user_script_new(
        bootstrap_js, WEBKIT_USER_CONTENT_INJECT_TOP_FRAME,
        WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START, NULL, NULL);
    g_free(bootstrap_js);
    webkit_user_content_manager_add_script(content, bootstrap);
    webkit_user_script_unref(bootstrap);
    gchar *audio_js = build_audio_bootstrap_js(state->volume / 100.0);
    WebKitUserScript *audio_script = webkit_user_script_new(
        audio_js, WEBKIT_USER_CONTENT_INJECT_ALL_FRAMES,
        WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START, NULL, NULL);
    g_free(audio_js);
    webkit_user_content_manager_add_script(content, audio_script);
    webkit_user_script_unref(audio_script);
    state->view = WEBKIT_WEB_VIEW(webkit_web_view_new_with_user_content_manager(content));
    g_object_unref(content);
    WebKitSettings *settings = webkit_web_view_get_settings(state->view);
    webkit_settings_set_enable_javascript(settings, TRUE);
    webkit_settings_set_allow_file_access_from_file_urls(settings, FALSE);
    webkit_settings_set_allow_universal_access_from_file_urls(settings, FALSE);
    webkit_settings_set_enable_smooth_scrolling(settings, FALSE);
    webkit_settings_set_enable_developer_extras(settings, FALSE);
    webkit_settings_set_enable_webrtc(settings, FALSE);
    webkit_settings_set_enable_media_stream(settings, FALSE);
    if (g_getenv("RYOGAMI_WEB_DEBUG"))
        webkit_settings_set_enable_write_console_messages_to_stdout(settings, TRUE);
    webkit_web_view_set_is_muted(state->view, state->muted || state->volume <= 0);
    GdkRGBA black = {0.0, 0.0, 0.0, 1.0};
    webkit_web_view_set_background_color(state->view, &black);

    g_signal_connect(state->window, "realize", G_CALLBACK(window_realized), NULL);
    g_signal_connect(state->view, "load-changed", G_CALLBACK(load_changed), state);
    g_signal_connect(state->view, "load-failed", G_CALLBACK(load_failed), state);
    g_signal_connect(state->view, "web-process-terminated", G_CALLBACK(web_process_terminated), state);
    g_signal_connect(state->view, "decide-policy", G_CALLBACK(decide_policy), state);
    gtk_container_add(GTK_CONTAINER(state->window), GTK_WIDGET(state->view));
    g_hash_table_insert(views, g_strdup(state->output), state);
    gtk_widget_show_all(state->window);

    gchar *escaped = g_uri_escape_string(state->entry, "/", TRUE);
    gchar *url = g_strdup_printf("ryogami://%s/%s", state->host, escaped);
    g_free(escaped);
    webkit_web_view_load_uri(state->view, url);
    g_free(url);
}

static gboolean deliver_stdin_line(gpointer data)
{
    StdinLine *item = data;
    gchar *line = item->line;
    if (line && line[0]) {
        if (line[0] == 'V') {
            gchar **fields = g_strsplit(line + 1, "\t", -1);
            guint count = g_strv_length(fields);
            if (count >= 13 && fields[0] && fields[9] && fields[12]) {
                create_view(fields[0], fields[1], fields[2], fields[3],
                            atoi(fields[4]), atoi(fields[5]),
                            atoi(fields[6]), atoi(fields[7]),
                            atof(fields[8]), fields[9],
                            g_ascii_strtoll(fields[12], NULL, 10),
                            atoi(fields[10]) != 0, atoi(fields[11]),
                            NULL, NULL, 0, 0);
            } else if (count >= 11 && fields[0] && fields[9] && fields[10]) {
                create_view(fields[0], fields[1], fields[2], fields[3],
                            atoi(fields[4]), atoi(fields[5]),
                            atoi(fields[6]), atoi(fields[7]),
                            atof(fields[8]), fields[9],
                            g_ascii_strtoll(fields[10], NULL, 10),
                            TRUE, 100, NULL, NULL, 0, 0);
            } else {
                g_printerr("ryogami-web: malformed view command\n");
            }
            g_strfreev(fields);
        } else if (line[0] == 'S') {
            gchar *rest = line + 1;
            gchar *tab = strchr(rest, '\t');
            if (tab) {
                *tab = '\0';
                WebView *state = views ? g_hash_table_lookup(views, rest) : NULL;
                gchar **values = g_strsplit(tab + 1, "\t", -1);
                if (state && g_strv_length(values) >= 2)
                    set_audio_state(state, atoi(values[0]) != 0, atoi(values[1]));
                g_strfreev(values);
            }
        } else if (line[0] == 'P') {
            gchar *rest = line + 1;
            if (rest[0] == '{') {
                broadcast_properties(rest);
            } else {
                gchar *tab = strchr(rest, '\t');
                if (tab) {
                    *tab = '\0';
                    WebView *state = views ? g_hash_table_lookup(views, rest) : NULL;
                    if (state)
                        apply_properties(state, tab + 1);
                }
            }
        } else if (line[0] == 'A') {
            broadcast_audio(line + 1);
        } else if (line[0] == 'R') {
            remove_view(line + 1);
        } else {
            broadcast_properties(line);
        }
    }
    g_free(item->line);
    g_free(item);
    return G_SOURCE_REMOVE;
}

static gpointer stdin_reader(gpointer data)
{
    (void)data;
    char *line = NULL;
    size_t cap = 0;
    ssize_t len;
    while ((len = getline(&line, &cap, stdin)) >= 0) {
        while (len > 0 && (line[len - 1] == '\n' || line[len - 1] == '\r'))
            line[--len] = '\0';
        if (len == 0)
            continue;
        StdinLine *item = g_new0(StdinLine, 1);
        item->line = g_strdup(line);
        g_idle_add(deliver_stdin_line, item);
    }
    free(line);
    return NULL;
}

static void proxy_sink_accepted(GObject *source, GAsyncResult *result, gpointer data)
{
    (void)data;
    GError *error = NULL;
    GSocketConnection *connection = g_socket_listener_accept_finish(
        G_SOCKET_LISTENER(source), result, NULL, &error);
    if (connection) {
        GSocket *socket = g_socket_connection_get_socket(connection);
        if (socket)
            g_socket_close(socket, NULL);
        g_object_unref(connection);
    }
    if (error)
        g_error_free(error);
    if (proxy_sink)
        g_socket_listener_accept_async(proxy_sink, NULL, proxy_sink_accepted, NULL);
}

static gchar *start_network_sink(void)
{
    GError *error = NULL;
    GSocketAddress *addr = g_inet_socket_address_new_from_string("127.0.0.1", 0);
    if (!addr)
        return NULL;
    proxy_sink = g_socket_listener_new();
    GSocketAddress *effective = NULL;
    gboolean ok = g_socket_listener_add_address(
        proxy_sink, addr, G_SOCKET_TYPE_STREAM, G_SOCKET_PROTOCOL_TCP,
        NULL, &effective, &error);
    g_object_unref(addr);
    if (!ok || !effective) {
        if (error)
            g_error_free(error);
        g_clear_object(&proxy_sink);
        return NULL;
    }
    guint16 port = g_inet_socket_address_get_port(G_INET_SOCKET_ADDRESS(effective));
    g_object_unref(effective);
    g_socket_listener_accept_async(proxy_sink, NULL, proxy_sink_accepted, NULL);
    return g_strdup_printf("http://127.0.0.1:%u", (unsigned)port);
}

static gboolean isolate_network(WebKitWebContext *context)
{
    gchar *proxy_uri = start_network_sink();
    if (!proxy_uri)
        return FALSE;
    WebKitWebsiteDataManager *manager = webkit_web_context_get_website_data_manager(context);
    WebKitNetworkProxySettings *settings = webkit_network_proxy_settings_new(proxy_uri, NULL);
    if (!settings) {
        g_printerr("ryogami-web: cannot configure network sink\n");
        g_free(proxy_uri);
        return FALSE;
    }
    const gchar *schemes[] = {"http", "https", "ws", "wss"};
    for (gsize i = 0; i < G_N_ELEMENTS(schemes); i++)
        webkit_network_proxy_settings_add_proxy_for_scheme(settings, schemes[i], proxy_uri);
    webkit_website_data_manager_set_network_proxy_settings(
        manager, WEBKIT_NETWORK_PROXY_MODE_CUSTOM, settings);
    webkit_network_proxy_settings_free(settings);
    g_free(proxy_uri);
    return TRUE;
}

int main(int argc, char **argv)
{
    const char *root = NULL;
    const char *entry = NULL;
    const char *output = "";
    const char *fit = "cover";
    const char *model = "";
    int x = -1, y = -1, width = -1, height = -1;
    double view_scale = 0;
    for (int i = 1; i < argc; i++) {
        if (!strcmp(argv[i], "--root") && i + 1 < argc)
            root = argv[++i];
        else if (!strcmp(argv[i], "--entry") && i + 1 < argc)
            entry = argv[++i];
        else if (!strcmp(argv[i], "--output") && i + 1 < argc)
            output = argv[++i];
        else if (!strcmp(argv[i], "--fit") && i + 1 < argc)
            fit = argv[++i];
        else if (!strcmp(argv[i], "--model") && i + 1 < argc)
            model = argv[++i];
        else if (!strcmp(argv[i], "--x") && i + 1 < argc)
            x = atoi(argv[++i]);
        else if (!strcmp(argv[i], "--y") && i + 1 < argc)
            y = atoi(argv[++i]);
        else if (!strcmp(argv[i], "--width") && i + 1 < argc)
            width = atoi(argv[++i]);
        else if (!strcmp(argv[i], "--height") && i + 1 < argc)
            height = atoi(argv[++i]);
        else if (!strcmp(argv[i], "--scale") && i + 1 < argc)
            view_scale = atof(argv[++i]);
    }

    gtk_init(&argc, &argv);
    views = g_hash_table_new_full(g_str_hash, g_str_equal, g_free, NULL);
    scheme_roots = g_hash_table_new_full(g_str_hash, g_str_equal, g_free, free_scheme_root);
    WebKitWebContext *context = webkit_web_context_get_default();
    webkit_web_context_register_uri_scheme(context, "ryogami", handle_scheme_request, NULL, NULL);
    WebKitSecurityManager *security = webkit_web_context_get_security_manager(context);
    webkit_security_manager_register_uri_scheme_as_cors_enabled(security, "ryogami");
    webkit_security_manager_register_uri_scheme_as_secure(security, "ryogami");
    if (!isolate_network(context)) {
        g_printerr("ryogami-web: cannot isolate web wallpaper traffic\n");
        return 1;
    }

    if (root && entry)
        create_view(output, root, entry, fit, x, y, width, height, view_scale, model, 0,
                    TRUE, 100, NULL, NULL, 0, 0);

    GThread *reader = g_thread_new("ryogami-web-stdin", stdin_reader, NULL);
    (void)reader;
    gtk_main();
    return 0;
}
