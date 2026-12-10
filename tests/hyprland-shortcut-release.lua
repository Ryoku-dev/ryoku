local key_event
local layout_switches = 0
local calls = {}
hl = {
    on = function(event, handler)
        assert(event == "input.keyboard.key")
        key_event = handler
    end,
    dsp = { exec_cmd = function(command) return command end },
    dispatch = function(command)
        assert(command == "hyprctl switchxkblayout all next")
        layout_switches = layout_switches + 1
    end,
}
local shortcuts = dofile("ryoku/hyprland/modules/shortcut_release.lua")
local function native_bind(chord, action, flags)
    calls[chord] = { action = action, flags = flags }
    return calls[chord]
end
local function press(code) key_event(code, 0, 1) end
local function release(code) key_event(code, 0, 0) end

local super, alt, shift, key = 133, 64, 50, 45
local taps = 0
local function tap() taps = taps + 1 end
local flags = { locked = true }
local short = shortcuts.bind(native_bind, "Super_L", tap, flags)
local longer = shortcuts.bind(native_bind, "SUPER + Shift_L", tap)
local ordinary = shortcuts.bind(native_bind, "SUPER + SHIFT + K", tap)
assert(short.flags.release and short.flags.locked and flags.release == nil)
assert(ordinary.action == tap and ordinary.flags == nil)

press(super)
release(super)
short.action()
assert(taps == 1)

press(super)
press(shift)
release(shift)
longer.action()
release(super)
short.action()
assert(taps == 2)

press(super)
press(shift)
press(key)
ordinary.action()
release(key)
release(shift)
longer.action()
release(super)
short.action()
assert(taps == 3)

assert(shortcuts.xkb_options("compose:rctrl,grp:alt_shift_toggle") == "compose:rctrl")
press(alt)
press(shift)
press(key)
release(key)
release(alt)
release(shift)
assert(layout_switches == 0)

press(shift)
press(alt)
key_event(alt, 0, 2)
release(alt)
release(shift)
assert(layout_switches == 1)

assert(shortcuts.xkb_options("grp:alt_shift_toggle,altwin:swap_alt_win") == "altwin:swap_alt_win")
press(super)
press(shift)
release(shift)
release(super)
assert(layout_switches == 2)

shortcuts.xkb_options("")
press(alt)
press(shift)
release(shift)
release(alt)
assert(layout_switches == 2)

print("hyprland-shortcut-release: OK")
