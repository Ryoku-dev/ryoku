#include "insert.hpp"
#include "wlr-virtual-pointer-unstable-v1-client-protocol.h"
#include <wayland-client.h>
#include <linux/input-event-codes.h>
#include <chrono>
#include <cstring>
#include <iostream>
#include <set>
#include <sstream>
#include <thread>

namespace {

uint32_t stamp() {
    using namespace std::chrono;
    return duration_cast<milliseconds>(steady_clock::now().time_since_epoch()).count();
}

class Pointer {
    wl_display* display = nullptr;
    wl_registry* registry = nullptr;
    std::set<uint32_t> outputs;
    wl_seat* seat = nullptr;
    zwlr_virtual_pointer_manager_v1* manager = nullptr;
    zwlr_virtual_pointer_v1* pointer = nullptr;
    bool hasMouse = false;
    bool held = false;

    static void capabilities(void* data, wl_seat*, uint32_t caps) {
        static_cast<Pointer*>(data)->hasMouse = caps & WL_SEAT_CAPABILITY_POINTER;
    }

    static void bind(void* data, wl_registry* registry, uint32_t id,
                     const char* name, uint32_t) {
        auto& self = *static_cast<Pointer*>(data);
        if (!std::strcmp(name, wl_output_interface.name)) self.outputs.insert(id);
        const auto& iface = zwlr_virtual_pointer_manager_v1_interface;
        if (!self.manager && !std::strcmp(name, iface.name))
            self.manager = static_cast<zwlr_virtual_pointer_manager_v1*>(
                wl_registry_bind(registry, id, &iface, 1));
        if (!self.seat && !std::strcmp(name, wl_seat_interface.name)) {
            self.seat = static_cast<wl_seat*>(wl_registry_bind(registry, id, &wl_seat_interface, 1));
            static const wl_seat_listener listener{capabilities, nullptr};
            wl_seat_add_listener(self.seat, &listener, &self);
        }
    }

    static void remove(void* data, wl_registry*, uint32_t id) {
        static_cast<Pointer*>(data)->outputs.erase(id);
    }

    bool connect() {
        display = wl_display_connect(nullptr);
        if (!display) return false;
        registry = wl_display_get_registry(display);
        static const wl_registry_listener listener{bind, remove};
        wl_registry_add_listener(registry, &listener, this);
        return wl_display_roundtrip(display) >= 0 && manager && seat;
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
        if (registry) wl_registry_destroy(registry);
        if (display) wl_display_disconnect(display);
    }

    bool release() { return !held || dispatch("release"); }
    bool directSupported() { return connect() && outputs.size() == 1; }

    bool dispatch(const std::string& command) {
        if (!pointer) {
            if (!connect() || wl_display_roundtrip(display) < 0) return false;
            const bool firstMouse = !hasMouse;
            pointer = zwlr_virtual_pointer_manager_v1_create_virtual_pointer(manager, seat);
            if (!pointer || wl_display_roundtrip(display) < 0) return false;
            // A mouse-less seat needs a frame for clients to bind their first pointer.
            if (firstMouse) std::this_thread::sleep_for(std::chrono::milliseconds(16));
        }
        std::istringstream line(command);
        std::string action;
        line >> action;
        const bool point = action.starts_with("point-");
        if (point) action.erase(0, 6);
        if (held && action != "drag") {
            held = false;
            button(BTN_LEFT, false);
        }
        if (point) {
            // Absolute motion covers the entire layout. Recheck after hotplug.
            int x, y;
            if ((action != "click" && action != "right" && action != "drag" && action != "move") ||
                !(line >> x >> y) || x < 0 || x > 65535 || y < 0 || y > 65535 ||
                wl_display_roundtrip(display) < 0 || outputs.size() != 1) return false;
            zwlr_virtual_pointer_v1_motion_absolute(pointer, stamp(), x, y, 65536, 65536);
            zwlr_virtual_pointer_v1_frame(pointer);
        }
        if (!held && action == "drag") {
            held = true;
            button(BTN_LEFT, true);
        }
        if (action == "click" || action == "right") {
            const auto key = action == "right" ? BTN_RIGHT : BTN_LEFT;
            button(key, true);
            button(key, false);
        } else if (!point && action != "release") {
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

int main(int argc, char** argv) {
    Pointer pointer;
    if (argc == 2 && !std::strcmp(argv[1], "--direct")) {
        std::cout << (pointer.directSupported() ? "yes" : "no") << std::endl;
        return 0;
    }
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
