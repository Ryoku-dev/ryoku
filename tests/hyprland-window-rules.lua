-- Ryoku's own windows are placed by the app id they carry, never by a title
-- the interface language translates, and no two rules share a name (a later
-- hl.window_rule with the same name replaces the earlier one).
local source = "ryoku/hyprland/modules/window_rules.lua"

local rules, handlers, dispatched = {}, {}, {}
local environment = {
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
        if name == "modules.process_tag" then return { add = function() end } end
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

-- What the class-only rules leave on a window with this class, later rules
-- overriding earlier ones the way Hyprland applies them. A pattern with regex
-- syntax Lua patterns lack (groups, classes, repeats) names another app and is
-- left out; plain patterns are matched as searches, so a missing anchor shows.
local function effective(class)
    local props = {}
    for _, rule in ipairs(rules) do
        local match = rule.match or {}
        local only_class = match.class and next(match, next(match)) == nil
        if only_class and not match.class:find("[%(%)%[%]|*+?]") then
            local pattern = match.class:gsub("\\%.", "%%."):gsub("%-", "%%-")
            if class:find(pattern) then
                for key, value in pairs(rule) do props[key] = value end
            end
        end
    end
    return props
end

local oni = effective("dev.ryoku.oni")
assert(oni.name == "tile-oni" and oni.tile, "the Oni app is not tiled by its own rule")
assert(not (oni.float or oni.maximize or oni.fullscreen or oni.pin or oni.size),
    "the Oni app must open as an ordinary window at its own size")
local prompt = effective("dev.ryoku.oni.prompt")
assert(prompt.name == "float-oni-prompt" and prompt.float and prompt.center and prompt.pin,
    "the Oni prompt must open floating, centred and above other windows")
assert(not (prompt.tile or prompt.maximize or prompt.fullscreen or prompt.size),
    "the Oni prompt must keep its own size and never tile or maximise")

local monitor = { x = 0, y = 0, width = 1920, height = 1080, scale = 1,
    reserved = { left = 0, top = 0, right = 0, bottom = 0 } }
handlers["window.open"]({ class = "ryoku-hub", title = "Configuración de Ryoku", address = "0x1", monitor = monitor })
assert(#dispatched == 2, "the Hub page is not fitted when its title is translated")
handlers["window.open"]({ class = "org.quickshell", title = "Ryoku Settings", address = "0x2", monitor = monitor })
assert(#dispatched == 2, "a window titled Ryoku Settings without the Hub app id was fitted")

print("hyprland-window-rules: OK")
