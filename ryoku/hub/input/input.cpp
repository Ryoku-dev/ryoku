#include "insert.hpp"
#include "wlr-virtual-pointer-unstable-v1-client-protocol.h"
#include <wayland-client.h>
#include <linux/input-event-codes.h>
#include <chrono>
#include <cstring>
#include <iostream>
#include <sstream>

namespace {

uint32_t stamp() {
    using namespace std::chrono;
    return duration_cast<milliseconds>(steady_clock::now().time_since_epoch()).count();
}

class Pointer {
    wl_display* display = nullptr;
    wl_seat* seat = nullptr;
    zwlr_virtual_pointer_manager_v1* manager = nullptr;
    zwlr_virtual_pointer_v1* pointer = nullptr;
    bool held = false;

    static void bind(void* data, wl_registry* registry, uint32_t id,
                     const char* name, uint32_t) {
        auto& self = *static_cast<Pointer*>(data);
        const auto& iface = zwlr_virtual_pointer_manager_v1_interface;
        if (!self.manager && !std::strcmp(name, iface.name))
            self.manager = static_cast<zwlr_virtual_pointer_manager_v1*>(
                wl_registry_bind(registry, id, &iface, 1));
        if (!self.seat && !std::strcmp(name, wl_seat_interface.name))
            self.seat = static_cast<wl_seat*>(wl_registry_bind(registry, id, &wl_seat_interface, 1));
    }

    bool connect() {
        display = wl_display_connect(nullptr);
        if (!display) return false;
        auto* registry = wl_display_get_registry(display);
        static const wl_registry_listener listener{bind, nullptr};
        wl_registry_add_listener(registry, &listener, this);
        const int rc = wl_display_roundtrip(display);
        wl_registry_destroy(registry);
        if (rc < 0 || !manager || !seat) return false;
        pointer = zwlr_virtual_pointer_manager_v1_create_virtual_pointer(manager, seat);
        return pointer && wl_display_roundtrip(display) >= 0;
    }

    void button(unsigned key, bool down) {
        zwlr_virtual_pointer_v1_button(pointer, stamp(), key,
            down ? WL_POINTER_BUTTON_STATE_PRESSED : WL_POINTER_BUTTON_STATE_RELEASED);
        zwlr_virtual_pointer_v1_frame(pointer);
    }

public:
    ~Pointer() {
        release();
        if (pointer) zwlr_virtual_pointer_v1_destroy(pointer);
        if (manager) zwlr_virtual_pointer_manager_v1_destroy(manager);
        if (seat) wl_seat_destroy(seat);
        if (display) wl_display_disconnect(display);
    }

    bool release() { return !held || dispatch("release"); }

    bool dispatch(const std::string& command) {
        if (!pointer && !connect()) return false;
        std::istringstream line(command);
        std::string action;
        line >> action;
        if (held != (action == "drag")) {
            held = !held;
            button(BTN_LEFT, held);
        }
        if (action == "click" || action == "right") {
            const auto key = action == "right" ? BTN_RIGHT : BTN_LEFT;
            button(key, true);
            button(key, false);
        } else if (action != "release") {
            int x, y;
            if (!(line >> x >> y)) return false;
            if (action == "scroll") {
                zwlr_virtual_pointer_v1_axis_source(pointer, WL_POINTER_AXIS_SOURCE_CONTINUOUS);
                if (x) zwlr_virtual_pointer_v1_axis(pointer, stamp(),
                    WL_POINTER_AXIS_HORIZONTAL_SCROLL, wl_fixed_from_int(x));
                if (y) zwlr_virtual_pointer_v1_axis(pointer, stamp(),
                    WL_POINTER_AXIS_VERTICAL_SCROLL, wl_fixed_from_int(y));
            } else if (action == "move" || action == "drag") {
                if (x || y) zwlr_virtual_pointer_v1_motion(pointer, stamp(),
                    wl_fixed_from_int(x), wl_fixed_from_int(y));
            } else return false;
            zwlr_virtual_pointer_v1_frame(pointer);
        }
        return wl_display_roundtrip(display) >= 0;
    }
};

} // namespace

int main() {
    Pointer pointer;
    ryoku::Inserter keyboard;
    std::string line, error;
    while (std::getline(std::cin, line)) {
        bool ok;
        if (line.starts_with("text ") || line.starts_with("key ")) {
            if (!pointer.release()) return 1;
            if (!keyboard.ready() && !keyboard.connect(error)) return 1;
            ok = line.starts_with("text ") ? keyboard.typeFast(line.substr(5), error)
                                          : keyboard.key(line.substr(4), {}, error);
        } else {
            ok = pointer.dispatch(line);
        }
        if (!ok) return 1;
        std::cout << "ok" << std::endl;
    }
}
