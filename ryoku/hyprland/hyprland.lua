-- optional(mod): load a drop-in only when its file exists. most of these are
-- never shipped (user overrides, hub and theme output), and hyprland reports
-- even a pcall'd require() of a missing module in the config-error overlay,
-- so a fresh home flashed "Your config has errors" on first boot. probe the
-- path first; a file that exists but is torn or corrupt still degrades via
-- pcall instead of emergency mode, and ryoku doctor repairs it.
local function optional(mod)
    if package.searchpath == nil or package.searchpath(mod, package.path) then
        local ok, result = pcall(require, mod)
        if ok then return result end
        -- degrade, but say so: a syntax error in a hand-edited drop-in
        -- (user.lua, monitors_user.lua) otherwise vanishes without a trace
        -- and the user is left guessing why their edits do nothing.
        print("ryoku: optional config module '" .. mod .. "' failed to load: " .. tostring(result))
    end
end

local binds = require("modules.bind_priority").start()

require("modules.env")
require("modules.quirks")
-- The native rules keep layout and variant selection in Settings. Explicit
-- keyboard/user rules and custom keymap files still take precedence.
local default_rules = os.getenv("XKB_DEFAULT_RULES")
if not default_rules or default_rules == "" or default_rules == "evdev" then
    hl.config({ input = { kb_rules = "ryoku" } })
end
-- keyboard.lua is user-owned and seeded once, so an update never repairs it. a
-- hard require made a torn one fail the whole config: emergency mode, black
-- outputs, and a login loop no snapshot fixed, since ~/.config rides /home.
-- degrade to Hyprland's default layout instead; ryoku doctor reseeds the file.
optional("keyboard")
-- hardware drop-ins, written at runtime: ryoku-gpu emits gpu.lua, ryoku-monitor
-- emits monitors.lua, both rewritten on a hotplug or GPU reset. ryoku doctor
-- repairs a corrupt one, autoscale regenerates it next login.
optional("gpu")
optional("monitors")
-- hand-written overrides: ~/.config/hypr/monitors_user.lua, never shipped,
-- never touched by ryoku-monitor. loaded after the generated monitors.lua so a
-- pinned panel (fake-EDID needing a forced mode or modeline, a pinned layout)
-- wins. see monitors_user.lua.example.
optional("monitors_user")
require("modules.displays")
require("modules.render")
require("modules.input")
require("modules.touchpad")
require("modules.misc")
require("modules.decoration")
require("modules.animations")
require("modules.binds")
require("modules.resize")
require("modules.record")
require("modules.ryoshot")
require("modules.lid")
require("modules.idle")
-- where the subshell in use puts its own apps (ryoku-shell subshell homes), before
-- every rule of the person's so theirs win
local homes = (os.getenv("XDG_STATE_HOME") or (os.getenv("HOME") .. "/.local/state")) .. "/ryoku/subshell-homes.lua"
local homes_file = io.open(homes, "r")
if homes_file then
    homes_file:close()
    pcall(dofile, homes)
end
require("modules.window_rules")
require("modules.autostart")
-- temporary until Hyprland ignores hover on a parked scrolling column
require("modules.scrolling_focus")

-- machine-state written by the hub (ryoku-hub), never shipped. after the base
-- modules so the GUI's tweaks override the defaults, before user.lua so a
-- hand-written user file still wins.
binds.set_layer("settings")
optional("settings")
local function load_overrides()
    -- The active power profile wins over the Hub's decoration settings.
    optional("modules.perf_saver")
    optional("modules.private")
    optional("ghosttype")
    -- User-owned and never touched by updates. Always the last word.
    binds.set_layer("user")
    optional("user")
end

local groupbar = optional("modules.groupbar")
if type(groupbar) == "table" and groupbar.setup then
    groupbar.setup(load_overrides)
else
    if type(groupbar) == "function" then groupbar() end
    load_overrides()
end

binds.finish()

-- Game Mode's persisted strip is the one override user.lua cannot undo.
local home = os.getenv("HOME") or ""
local state_home = os.getenv("XDG_STATE_HOME") or (home .. "/.local/state")
local game_mode = io.open(state_home .. "/ryoku/game-mode.enabled", "r")
if game_mode then
    game_mode:close()
    require("modules.game_mode")
end
