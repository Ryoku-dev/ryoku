#!/usr/bin/env python3
"""Run the real native XKB rules without installing a keymap or capturing input."""
import ctypes as c
import itertools
import pathlib
import subprocess

root = pathlib.Path(__file__).resolve().parents[1] / "ryoku/xkb"
lib = c.CDLL("libxkbcommon.so.0")
ptr, uint = c.c_void_p, c.c_uint


def api(name, result, *args):
    f = getattr(lib, "xkb_" + name)
    f.argtypes, f.restype = args, result
    return f


context = api("context_new", ptr, uint)(0)
make_map = api("keymap_new_from_string", ptr, ptr, c.c_char_p, uint, uint)
make_state = api("state_new", ptr, ptr)
update = api("state_update_key", uint, ptr, uint, uint)
group = api("state_serialize_layout", uint, ptr, uint)
symbol = api("state_key_get_one_sym", uint, ptr, uint)
release = api("state_unref", None, ptr)


def keymap(rules, options):
    text = subprocess.check_output([
        "xkbcli", "compile-keymap", "--format", "2", "--include", str(root),
        "--include-defaults", "--rules", rules, "--layout", "us,de",
        "--variant", ",nodeadkeys", "--options", options,
    ])
    result = make_map(context, text, 2, 0)
    assert result
    return result


def run(mapping, events):
    state = make_state(mapping)
    try:
        groups = []
        for event in events:
            update(state, abs(event), event > 0)
            groups.append(group(state, 1 << 7))  # XKB_STATE_LAYOUT_EFFECTIVE
        return groups
    finally:
        release(state)


options = "ctrl:nocaps,grp:alt_shift_toggle"
alt, shift, key = 64, 50, 45
for rules in ("evdev", "ryoku"):
    mapping = keymap(rules, options)
    state = make_state(mapping)
    assert symbol(state, 66) == symbol(state, 37) == 0xffe3  # Caps and Ctrl
    release(state)
    for down, up in itertools.product(((alt, shift), (shift, alt)), repeat=2):
        result = run(mapping, [*down, -up[0], -up[1]])
        assert result[-1] == 1 and result[1] == int(rules == "evdev"), (rules, result)
        for key_first in (True, False):
            tail = [-key, -up[0], -up[1]] if key_first else [-up[0], -up[1], -key]
            result = run(mapping, [*down, key, *tail])
            assert result[-1] == int(rules == "evdev"), (rules, result)
    api("keymap_unref", None, ptr)(mapping)

mapping = keymap("ryoku", "ctrl:nocaps")
assert run(mapping, [alt, shift, -shift, -alt]) == [0, 0, 0, 0]
api("keymap_unref", None, ptr)(mapping)
api("context_unref", None, ptr)(context)
print("native XKB layout-switch scenarios passed")
