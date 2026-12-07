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

static int delta(const char *s, int *value) {
    char *end;
    errno = 0;
    long n = strtol(s, &end, 10);
    if (errno || !*s || *end || n < -4096 || n > 4096)
        return 0;
    *value = (int)n;
    return 1;
}

static int sync_display(struct wl_display *display) {
    if (wl_display_roundtrip(display) < 0) {
        fprintf(stderr, "onid-pointer: compositor rejected input\n");
        return 0;
    }
    return 1;
}

int main(int argc, char **argv) {
    int first = 0, second = 0;
    uint32_t button = 0;
    if (argc == 4 && (!strcmp(argv[1], "move") || !strcmp(argv[1], "scroll"))) {
        if (!delta(argv[2], &first) || !delta(argv[3], &second) || (!first && !second)) {
            fprintf(stderr, "onid-pointer: invalid delta\n");
            return 2;
        }
    } else if (argc == 3 && !strcmp(argv[1], "click")) {
        if (!strcmp(argv[2], "left")) button = BTN_LEFT;
        else if (!strcmp(argv[2], "middle")) button = BTN_MIDDLE;
        else if (!strcmp(argv[2], "right")) button = BTN_RIGHT;
        else { fprintf(stderr, "onid-pointer: invalid button\n"); return 2; }
    } else {
        fprintf(stderr, "usage: onid-pointer move dx dy | click left|middle|right | scroll dy dx\n");
        return 2;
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

    if (button || !strcmp(argv[1], "scroll")) {
        // Re-enter the target while this virtual pointer is still alive.
        zwlr_virtual_pointer_v1_motion(p, now_ms(), wl_fixed_from_int(1), 0);
        zwlr_virtual_pointer_v1_frame(p);
        if (!sync_display(display)) return 1;
        zwlr_virtual_pointer_v1_motion(p, now_ms(), wl_fixed_from_int(-1), 0);
        zwlr_virtual_pointer_v1_frame(p);
        if (!sync_display(display)) return 1;
    }
    if (button) {
        zwlr_virtual_pointer_v1_button(p, now_ms(), button, WL_POINTER_BUTTON_STATE_PRESSED);
        zwlr_virtual_pointer_v1_frame(p);
        if (!sync_display(display)) return 1;
        struct timespec delay = {.tv_sec = 0, .tv_nsec = 40000000};
        nanosleep(&delay, NULL);
        zwlr_virtual_pointer_v1_button(p, now_ms(), button, WL_POINTER_BUTTON_STATE_RELEASED);
        zwlr_virtual_pointer_v1_frame(p);
    } else if (!strcmp(argv[1], "move")) {
        zwlr_virtual_pointer_v1_motion(p, now_ms(), wl_fixed_from_int(first), wl_fixed_from_int(second));
        zwlr_virtual_pointer_v1_frame(p);
    } else {
        zwlr_virtual_pointer_v1_axis_source(p, WL_POINTER_AXIS_SOURCE_FINGER);
        if (first) zwlr_virtual_pointer_v1_axis(p, now_ms(), WL_POINTER_AXIS_VERTICAL_SCROLL, wl_fixed_from_int(first));
        if (second) zwlr_virtual_pointer_v1_axis(p, now_ms(), WL_POINTER_AXIS_HORIZONTAL_SCROLL, wl_fixed_from_int(second));
        zwlr_virtual_pointer_v1_frame(p);
        zwlr_virtual_pointer_v1_axis_source(p, WL_POINTER_AXIS_SOURCE_FINGER);
        if (first) zwlr_virtual_pointer_v1_axis_stop(p, now_ms(), WL_POINTER_AXIS_VERTICAL_SCROLL);
        if (second) zwlr_virtual_pointer_v1_axis_stop(p, now_ms(), WL_POINTER_AXIS_HORIZONTAL_SCROLL);
        zwlr_virtual_pointer_v1_frame(p);
    }
    int ok = sync_display(display);
    zwlr_virtual_pointer_v1_destroy(p);
    zwlr_virtual_pointer_manager_v1_destroy(g.manager);
    wl_seat_destroy(g.seat);
    wl_registry_destroy(registry);
    wl_display_disconnect(display);
    return ok ? 0 : 1;
}
