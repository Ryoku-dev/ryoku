-- A display that reconnects while the screens are idle-off comes back powered
-- on, so the hotplug has to ask ryoku-idle to turn it off again.
local source = "ryoku/hyprland/modules/idle.lua"
local sync = "ryoku-idle output-sync"

local handlers = {}
local ran = nil
local environment = {
    hl = {
        on = function(event, handler) handlers[event] = handler end,
        exec_cmd = function(command) ran = command end,
    },
}
setmetatable(environment, { __index = _G })
assert(loadfile(source, "t", environment))()

assert(handlers["monitor.added"], "monitor.added does not sync idle screens")
handlers["monitor.added"]()
assert(ran and ran:find(sync, 1, true),
    string.format("monitor.added ran %q, want a %q", tostring(ran), sync))

print("hyprland-idle-hooks: OK")
