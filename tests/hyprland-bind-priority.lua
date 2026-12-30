package.path = "ryoku/hyprland/?.lua;" .. package.path
package.preload.rebinds = function() return { F1 = "F2", F4 = false } end

local registered = {}
local function bind(chord, action)
    local handle = { chord = chord, enabled = true }
    function handle:set_enabled(enabled) self.enabled = enabled end
    registered[action] = handle
    return handle
end
local function define_submap(_, callback) callback() end
hl = { bind = bind, define_submap = define_submap }

local config = require("modules.bind_priority").start()
local K = require("modules.rebind")
hl.bind(K("F1"), "moved")
hl.bind(K("F2"), "default-on-moved")
hl.bind(K("F3"), "default-unrelated")
hl.bind(K("F4"), "disabled")
hl.bind("SUPER + CTRL + F5", "default-on-custom")
hl.define_submap("resize", function()
    hl.bind("SUPER + CTRL + F5", "default-in-resize")
end)

assert(registered.moved.chord == "F2" and registered.moved.enabled)
assert(not registered["default-on-moved"].enabled)
assert(not registered.disabled)

config.set_layer("settings")
hl.bind("CONTROL+MOD4+f5", "settings-custom")
hl.bind("F2", "settings-at-moved")
assert(not registered["default-on-custom"].enabled)
assert(not registered.moved.enabled and registered["settings-at-moved"].enabled)

config.set_layer("user")
assert(hl.bind("super+ctrl+f5", "user") == registered.user)
hl.bind("SUPER + CTRL + F5", "second-user-action")
assert(not registered["settings-custom"].enabled)
assert(registered.user.enabled and registered["second-user-action"].enabled)
assert(registered["default-in-resize"].enabled and registered["default-unrelated"].enabled)

config.finish()
assert(hl.bind == bind and hl.define_submap == define_submap)

-- #1342, #1353: a hyprland.lua kept from before 2.1.1 never calls start()
package.loaded["modules.rebind"], package.loaded["modules.bind_priority"], package.loaded.rebinds = nil, nil, nil
local keys = {}
hl = { bind = function(chord) assert(type(chord) == "string", "bind: expected string") keys[#keys + 1] = chord end }
K = require("modules.rebind")
hl.bind(K("F1"), "moved")
hl.bind(K("F3"), "default")
hl.bind(K("F4"), "disabled")
assert(table.concat(keys, " ") == "F2 F3")
