--[[
rebinds.lua is generated from the neutral store's desktop.keybindRebinds and
desktop.keybindDisabled. It maps a shipped chord to a user-chosen one, e.g.
{ ["SUPER + Q"] = "SUPER + X" }, or to false when the bind is switched off.

K() wraps every bind's key argument, so a rebind is a pure key swap: the default
chord is never registered and the dispatcher never moves. A false result makes
bind_priority skip the bind. A moved chord takes priority over a default
that lands on the same key. Absent or malformed, K() keeps the shipped chord.

Every module that registers a bind must go through K(), or a rebind would add a
second handler instead of moving the first.
]]
local ok, rebinds = pcall(require, "rebinds")
if not ok or type(rebinds) ~= "table" then rebinds = {} end

local priority = require("modules.bind_priority")

-- a hyprland.lua someone kept from before 2.1.1 never starts that wrapper
if not priority.started then
    local bind = hl.bind
    hl.bind = function(key, ...)
        if key ~= false then return bind(key, ...) end
    end
end

return function(k)
    local v = rebinds[k]
    if v == false then return false end
    if type(v) == "string" then return priority.started and priority.rebound(v) or v end
    return k
end
