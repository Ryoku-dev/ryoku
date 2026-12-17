"""A libei sender for the nested agent check: it connects to LIBEI_SOCKET the
way an agent with its own computer use does, binds a pointer and a keyboard,
clicks at the logical point given (none when x is negative) and presses the
evdev key codes that follow.

    python3 -I eisend.py <x> <y> [keycode...]
"""

import ctypes as C
import select
import sys
import time

ei = C.CDLL("libei.so.1")
P = C.c_void_p
for name, res, args in [
    ("ei_new_sender", P, [P]),
    ("ei_configure_name", None, [P, C.c_char_p]),
    ("ei_setup_backend_socket", C.c_int, [P, C.c_char_p]),
    ("ei_get_fd", C.c_int, [P]),
    ("ei_dispatch", None, [P]),
    ("ei_get_event", P, [P]),
    ("ei_event_get_type", C.c_int, [P]),
    ("ei_event_get_seat", P, [P]),
    ("ei_event_get_device", P, [P]),
    ("ei_event_unref", P, [P]),
    ("ei_device_start_emulating", None, [P, C.c_uint32]),
    ("ei_device_has_capability", C.c_bool, [P, C.c_int]),
    ("ei_device_pointer_motion_absolute", None, [P, C.c_double, C.c_double]),
    ("ei_device_button_button", None, [P, C.c_uint32, C.c_bool]),
    ("ei_device_keyboard_key", None, [P, C.c_uint32, C.c_bool]),
    ("ei_device_frame", None, [P, C.c_uint64]),
    ("ei_now", C.c_uint64, [P]),
]:
    f = getattr(ei, name)
    f.restype, f.argtypes = res, args
ei.ei_seat_bind_capabilities.restype = None

CONNECT, DISCONNECT, SEAT_ADDED, DEVICE_RESUMED = 1, 2, 3, 8
POINTER_ABSOLUTE, KEYBOARD, BUTTON = 2, 4, 32

ctx = ei.ei_new_sender(None)
ei.ei_configure_name(ctx, b"ryoku-nested-check")
if ei.ei_setup_backend_socket(ctx, None) != 0:
    sys.exit("eisend: no libei server at LIBEI_SOCKET")
fd = ei.ei_get_fd(ctx)
devices, deadline = [], time.time() + 5
while not devices and time.time() < deadline:
    select.select([fd], [], [], 0.5)
    ei.ei_dispatch(ctx)
    while True:
        ev = ei.ei_get_event(ctx)
        if not ev:
            break
        kind = ei.ei_event_get_type(ev)
        if kind == DISCONNECT:
            sys.exit("eisend: the server disconnected")
        if kind == SEAT_ADDED:
            seat = P(ei.ei_event_get_seat(ev))
            ei.ei_seat_bind_capabilities(seat, C.c_int(POINTER_ABSOLUTE), C.c_int(KEYBOARD), C.c_int(BUTTON), C.c_int(0))
        if kind == DEVICE_RESUMED:
            devices.append(ei.ei_event_get_device(ev))
        ei.ei_event_unref(ev)
if not devices:
    sys.exit("eisend: no device resumed")
time.sleep(0.3)
ei.ei_dispatch(ctx)


def frame(dev):
    ei.ei_device_frame(dev, ei.ei_now(ctx))
    ei.ei_dispatch(ctx)


x, y, keys = float(sys.argv[1]), float(sys.argv[2]), [int(k) for k in sys.argv[3:]]
for seq, dev in enumerate(devices, 1):
    ei.ei_device_start_emulating(dev, seq)
    if x >= 0 and ei.ei_device_has_capability(dev, POINTER_ABSOLUTE):
        ei.ei_device_pointer_motion_absolute(dev, x, y)
        frame(dev)
        time.sleep(0.1)
        ei.ei_device_button_button(dev, 0x110, True)
        frame(dev)
        ei.ei_device_button_button(dev, 0x110, False)
        frame(dev)
        time.sleep(0.2)
    if ei.ei_device_has_capability(dev, KEYBOARD):
        for key in keys:
            ei.ei_device_keyboard_key(dev, key, True)
            frame(dev)
            ei.ei_device_keyboard_key(dev, key, False)
            frame(dev)
            time.sleep(0.02)
time.sleep(0.5)
ei.ei_dispatch(ctx)
print("eisend: sent", len(keys), "keys through", len(devices), "devices")
