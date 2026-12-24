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

return function(k)
    local v = rebinds[k]
    if v == false then return false end
    if type(v) == "string" then return priority.rebound(v) end
    return k
end
