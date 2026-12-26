-- Ryoku's own windows are placed by the app id they carry, never by a title
-- the interface language translates, and no two rules share a name (a later
-- hl.window_rule with the same name replaces the earlier one).
local source = "ryoku/hyprland/modules/window_rules.lua"

local rules, handlers, dispatched = {}, {}, {}
local environment
environment = {
    hl = {
        window_rule = function(rule) rules[#rules + 1] = rule end,
        on = function(event, handler) handlers[event] = handler end,
        get_config = function(key)
            if key == "general.gaps_out" then return { left = 0, top = 0, right = 0, bottom = 0 } end
            return 0
        end,
        dispatch = function(action) dispatched[#dispatched + 1] = action end,
        dsp = { window = { resize = function(a) return a end, move = function(a) return a end } },
    },
    require = function(name)
        if name == "modules.process_tag" then
            return {
                add = function() end,
                runs = function() return function() return false end end,
                cmdline = function() return "" end,
            }
        end
        if name == "modules.tearing" then
            return assert(loadfile("ryoku/hyprland/modules/tearing.lua", "t", environment))()
        end
        return require(name)
    end,
}
setmetatable(environment, { __index = _G })
assert(loadfile(source, "t", environment))()

local names, by_class = {}, {}
for _, rule in ipairs(rules) do
    assert(not names[rule.name], "two window rules are named " .. tostring(rule.name))
    names[rule.name] = true
    if rule.match and rule.match.class then by_class[rule.match.class] = rule end
end

for _, id in ipairs({ "ryoku-hub", "ryostore", "ryoku-welcome" }) do
    local rule = by_class["^(" .. id .. ")$"]
    assert(rule and rule.float and not rule.match.title, id .. " has no app-id float rule")
end
for _, rule in ipairs(rules) do
    local title = rule.match and rule.match.title or ""
    for _, translated in ipairs({ "Ryoku Settings", "Ryostore", "Welcome to Ryoku" }) do
        assert(not title:find(translated, 1, true), rule.name .. " matches the translated title " .. translated)
    end
end

-- Spotify opens tiled like any other window: Ryotunes picks for itself
for _, rule in ipairs(rules) do
    local class = rule.match and rule.match.class or ""
    assert(not (rule.float and class:lower():find("potify", 1, true)), rule.name .. " floats Spotify")
end

local monitor = { x = 0, y = 0, width = 1920, height = 1080, scale = 1,
    reserved = { left = 0, top = 0, right = 0, bottom = 0 } }
handlers["window.open"]({ class = "ryoku-hub", title = "Configuración de Ryoku", address = "0x1", monitor = monitor, floating = true })
assert(#dispatched == 2, "the Hub page is not fitted when its title is translated")
handlers["window.open"]({ class = "org.quickshell", title = "Ryoku Settings", address = "0x2", monitor = monitor, floating = true })
assert(#dispatched == 2, "a window titled Ryoku Settings without the Hub app id was fitted")
handlers["window.open"]({ class = "ryoku-hub", title = "Ryoku Settings", address = "0x3", monitor = monitor, floating = false })
assert(#dispatched == 2, "a tiled Settings window was resized, which moves the split")

print("hyprland-window-rules: OK")
