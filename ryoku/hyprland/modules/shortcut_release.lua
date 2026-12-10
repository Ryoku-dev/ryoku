local M = {}

-- Keyboard events report XKB keycodes before Hyprland runs its native binds.
local modifier_keys = {
    [37] = "CTRL", [105] = "CTRL",
    [50] = "SHIFT", [62] = "SHIFT",
    [64] = "ALT", [108] = "ALT",
    [133] = "SUPER", [134] = "SUPER",
}
local modifier_codes = {
    control_l = 37, control_r = 105, shift_l = 50, shift_r = 62,
    alt_l = 64, alt_r = 108, super_l = 133, super_r = 134,
}
local swapped_codes = { [64] = 133, [108] = 134, [133] = 64, [134] = 108 }
local alt_shift_toggle = "grp:alt_shift_toggle"
local cycle_layout = hl.dsp.exec_cmd("hyprctl switchxkblayout all next")
local held, released = {}, nil
local chord_mods, chord_count
local rolling = false
local switch_layout, swap_alt_super = false, false

local function modifier(code)
    return modifier_keys[swap_alt_super and swapped_codes[code] or code]
end

-- A chord stays cancelled until its keys are lifted. In particular, lifting
-- the extra key first must not turn a longer shortcut back into a clean tap.
hl.on("input.keyboard.key", function(code, _, state)
    released = nil
    if state == 1 and not held[code] then
        if rolling then chord_mods = nil end
        held[code] = true
    elseif state == 0 and held[code] then
        if not rolling then
            local mods, count = {}, 0
            for key in pairs(held) do
                local name = modifier(key)
                if name then mods[name] = true end
                count = count + 1
            end
            chord_mods, chord_count = mods, count
            if switch_layout and count == 2 and mods.ALT and mods.SHIFT then
                hl.dispatch(cycle_layout)
            end
        end
        if chord_mods then
            released = { code = code, mods = chord_mods, count = chord_count }
        end
        held[code] = nil
        rolling = next(held) ~= nil
    end
end)

function M.xkb_options(options)
    local kept = {}
    switch_layout, swap_alt_super = false, false
    for raw in options:gmatch("[^,]+") do
        local option = raw:match("^%s*(.-)%s*$")
        if option == alt_shift_toggle then
            switch_layout = true
        else
            if option == "altwin:swap_alt_win" then swap_alt_super = true end
            kept[#kept + 1] = option
        end
    end
    return table.concat(kept, ",")
end

function M.apply_xkb_options()
    local options = hl.get_config("input.kb_options") or ""
    local kept = M.xkb_options(options)
    if kept ~= options then
        hl.config({ input = { kb_options = kept } })
    end
end

function M.bind(bind, chord, action, options)
    local key = type(chord) == "string" and chord:match("([%w_:]+)%s*$")
    local physical = key and tonumber(key:lower():match("^code:(%d+)$"))
    local code = physical or (key and modifier_codes[key:lower()])
    if not modifier_keys[code] or (options and (options.repeating or options.ignore_mods)) then
        return bind(chord, action, options)
    end

    local mods = {}
    for token in chord:gmatch("([%w_]+)%s*%+") do
        local name = token:upper()
        if name == "CONTROL" then name = "CTRL" end
        if name ~= "CTRL" and name ~= "SHIFT" and name ~= "ALT" and name ~= "SUPER" then
            return bind(chord, action, options)
        end
        mods[name] = true
    end

    local flags = {}
    for name, value in pairs(options or {}) do flags[name] = value end
    flags.release = true
    return bind(chord, function(...)
        local physical_code = physical or (swap_alt_super and swapped_codes[code] or code)
        if not released or released.code ~= physical_code then return end
        local count = 1
        for name in pairs(mods) do
            if name ~= modifier(physical_code) then
                if not released.mods[name] then return end
                count = count + 1
            end
        end
        if released.count ~= count then return end
        if type(action) == "function" then action(...) else hl.dispatch(action) end
    end, flags)
end

return M
