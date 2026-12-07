// onid-pointer: one wlr virtual pointer for one request. Positions are
// absolute: X Y inside a W x H extent, which onid takes from the output
// layout the window-manager seam reports, so (0, 0) is its top left corner.
//
//   onid-pointer move  X Y W H
//   onid-pointer click X Y W H left|middle|right COUNT
//   onid-pointer wheel X Y W H up|down|left|right STEPS
#define _POSIX_C_SOURCE 200809L
#include <errno.h>
#include <linux/input-event-codes.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <wayland-client.h>

#include "wlr-virtual-pointer-unstable-v1-client-protocol.h"

struct globals {
    struct wl_seat *seat;
    struct zwlr_virtual_pointer_manager_v1 *manager;
};

static void global_add(void *data, struct wl_registry *registry, uint32_t name,
                       const char *interface, uint32_t version) {
    struct globals *g = data;
    (void)version;
    if (!strcmp(interface, wl_seat_interface.name) && !g->seat)
        g->seat = wl_registry_bind(registry, name, &wl_seat_interface, 1);
    else if (!strcmp(interface, zwlr_virtual_pointer_manager_v1_interface.name) && !g->manager)
        g->manager = wl_registry_bind(registry, name, &zwlr_virtual_pointer_manager_v1_interface, 1);
}

static void global_remove(void *data, struct wl_registry *registry, uint32_t name) {
    (void)data;
    (void)registry;
    (void)name;
}

static const struct wl_registry_listener registry_listener = {global_add, global_remove};

static uint32_t now_ms(void) {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (uint32_t)(ts.tv_sec * 1000u + ts.tv_nsec / 1000000u);
}

static void pause_ms(long ms) {
    struct timespec delay = {.tv_sec = ms / 1000, .tv_nsec = (ms % 1000) * 1000000L};
    nanosleep(&delay, NULL);
}

static int number(const char *s, long lo, long hi, long *value) {
    char *end;
    errno = 0;
    long n = strtol(s, &end, 10);
    if (errno || !*s || *end || n < lo || n > hi)
        return 0;
    *value = n;
    return 1;
}

static int sync_display(struct wl_display *display) {
    if (wl_display_roundtrip(display) < 0) {
        fprintf(stderr, "onid-pointer: compositor rejected input\n");
        return 0;
    }
    return 1;
}

static int usage(void) {
    fprintf(stderr, "usage: onid-pointer move X Y W H | click X Y W H left|middle|right COUNT | wheel X Y W H up|down|left|right STEPS\n");
    return 2;
}

int main(int argc, char **argv) {
    if (argc < 6)
        return usage();
    const char *verb = argv[1];
    int is_move = !strcmp(verb, "move"), is_click = !strcmp(verb, "click"), is_wheel = !strcmp(verb, "wheel");
    if (!((is_move && argc == 6) || ((is_click || is_wheel) && argc == 8)))
        return usage();
    long x, y, w, h;
    if (!number(argv[4], 1, 65535, &w) || !number(argv[5], 1, 65535, &h) || !number(argv[2], 0, w - 1, &x) ||
        !number(argv[3], 0, h - 1, &y)) {
        fprintf(stderr, "onid-pointer: invalid position or extent\n");
        return 2;
    }
    uint32_t button = 0;
    long count = 0;
    enum wl_pointer_axis axis = WL_POINTER_AXIS_VERTICAL_SCROLL;
    int sign = 1;
    if (is_click) {
        if (!strcmp(argv[6], "left")) button = BTN_LEFT;
        else if (!strcmp(argv[6], "middle")) button = BTN_MIDDLE;
        else if (!strcmp(argv[6], "right")) button = BTN_RIGHT;
        else { fprintf(stderr, "onid-pointer: invalid button\n"); return 2; }
        if (!number(argv[7], 1, 3, &count)) { fprintf(stderr, "onid-pointer: invalid count\n"); return 2; }
    } else if (is_wheel) {
        if (!strcmp(argv[6], "up")) sign = -1;
        else if (!strcmp(argv[6], "down")) sign = 1;
        else if (!strcmp(argv[6], "left")) { axis = WL_POINTER_AXIS_HORIZONTAL_SCROLL; sign = -1; }
        else if (!strcmp(argv[6], "right")) axis = WL_POINTER_AXIS_HORIZONTAL_SCROLL;
        else { fprintf(stderr, "onid-pointer: invalid direction\n"); return 2; }
        if (!number(argv[7], 1, 100, &count)) { fprintf(stderr, "onid-pointer: invalid steps\n"); return 2; }
    }

    struct wl_display *display = wl_display_connect(NULL);
    if (!display) { fprintf(stderr, "onid-pointer: cannot connect to Wayland\n"); return 1; }
    struct wl_registry *registry = wl_display_get_registry(display);
    struct globals g = {0};
    wl_registry_add_listener(registry, &registry_listener, &g);
    if (!sync_display(display) || !g.manager || !g.seat) {
        fprintf(stderr, "onid-pointer: virtual pointer or seat unavailable\n");
        return 1;
    }
    struct zwlr_virtual_pointer_v1 *p = zwlr_virtual_pointer_manager_v1_create_virtual_pointer(g.manager, g.seat);
    if (!p || !sync_display(display)) return 1;

    zwlr_virtual_pointer_v1_motion_absolute(p, now_ms(), (uint32_t)x, (uint32_t)y, (uint32_t)w, (uint32_t)h);
    zwlr_virtual_pointer_v1_frame(p);
    int ok = sync_display(display);
    if (ok && (is_click || is_wheel)) {
        // Some compositors (Hyprland) move the cursor on an absolute motion
        // but pick the surface under it only on a relative one, so a one
        // pixel step there and back gives the window pointer focus. Then
        // the window must have seen the pointer arrive before a button or
        // wheel event means anything to it.
        int back = x + 1 < w ? 1 : -1;
        zwlr_virtual_pointer_v1_motion(p, now_ms(), wl_fixed_from_int(back), 0);
        zwlr_virtual_pointer_v1_frame(p);
        ok = sync_display(display);
        zwlr_virtual_pointer_v1_motion(p, now_ms(), wl_fixed_from_int(-back), 0);
        zwlr_virtual_pointer_v1_frame(p);
        ok = ok && sync_display(display);
        pause_ms(60);
    }
    for (long i = 0; ok && is_click && i < count; i++) {
        zwlr_virtual_pointer_v1_button(p, now_ms(), button, WL_POINTER_BUTTON_STATE_PRESSED);
        zwlr_virtual_pointer_v1_frame(p);
        ok = sync_display(display);
        pause_ms(40);
        zwlr_virtual_pointer_v1_button(p, now_ms(), button, WL_POINTER_BUTTON_STATE_RELEASED);
        zwlr_virtual_pointer_v1_frame(p);
        ok = ok && sync_display(display);
        if (i + 1 < count) pause_ms(60);
    }
    for (long i = 0; ok && is_wheel && i < count; i++) {
        zwlr_virtual_pointer_v1_axis_source(p, WL_POINTER_AXIS_SOURCE_WHEEL);
        zwlr_virtual_pointer_v1_axis_discrete(p, now_ms(), axis, wl_fixed_from_int(15 * sign), sign);
        zwlr_virtual_pointer_v1_frame(p);
        ok = sync_display(display);
        pause_ms(16);
    }
    zwlr_virtual_pointer_v1_destroy(p);
    zwlr_virtual_pointer_manager_v1_destroy(g.manager);
    wl_seat_destroy(g.seat);
    wl_registry_destroy(registry);
    ok = sync_display(display) && ok;
    wl_display_disconnect(display);
    return ok ? 0 : 1;
}
