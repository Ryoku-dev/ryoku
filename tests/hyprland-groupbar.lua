local look = { active = "rgb(112200)", inactive = "rgb(353535)",
    active_text = "rgb(ffffff)", inactive_text = "rgb(bbbbbb)", rounding = 3 }
package.path = "ryoku/hyprland/?.lua;" .. package.path
local popen = io.popen
io.popen = function()
    local line = look and table.concat({ look.active, look.inactive, look.active_text,
        look.inactive_text, look.rounding }, " "):gsub("rgb%((%x+)%)", "%1") .. "\n" or "incomplete\n"
    return { read = function() return line end, close = function() return nil, "No child processes", 10 end }
end
local name = "modules.groupbar"
local module = dofile("ryoku/hyprland/modules/groupbar.lua")
package.loaded[name] = module

local values, writes = {}, {}
local function set(options, prefix)
    for key, value in pairs(options) do
        local path = (prefix or "") .. key:gsub(":", ".")
        if type(value) == "table" and not value.colors then
            set(value, path .. ".")
        else
            values[path], writes[path] = value, true
        end
    end
end
hl = { config = set, get_config = function(key) return values[key] end }

-- Exercise the shipped load order without starting other desktop modules.
local function load_config(user, private)
    local original, search, open = require, package.searchpath, io.open
    package.searchpath = function(mod) return mod end
    io.open = function() return nil end
    require = function(mod)
        if mod == "modules.bind_priority" then return original(mod) end
        if mod == name then return package.loaded[name] end
        if mod == "modules.private" and private then private() end
        if mod == "user" then user() end
    end
    dofile("ryoku/hyprland/hyprland.lua")
    require, package.searchpath, io.open = original, search, open
    assert(hl.config == set)
end

local following = arg[1] and assert(load(arg[1])) or function()
    module.refresh({ ["col.active_border"] = "rgb(112233)", ["col.inactive_border"] = "rgb(445566)" })
end
local fixed = arg[2] and assert(load(arg[2])) or function() module.refresh() end
local bar = "group.groupbar."
local border, active = "rgb(010203)", look.active
local gradient = { colors = { "rgb(445566)", "rgb(223344)" }, angle = 45 }
values["general.col.active_border"] = border
values["general.col.inactive_border"] = "rgb(111111)"
local user_calls = 0
load_config(function()
    user_calls = user_calls + 1
    assert(values[bar .. "height"] == 30 and values[bar .. "col.active"] == active)
    hl.config({ general = { col = { active_border = border } }, group = { groupbar = {
        height = 49, font_size = 20, col = { active = active }, text_color_inactive = look.inactive_text,
    } } })
end, function()
    hl.config({ ["group.col.border_locked_inactive"] = gradient })
end)
writes = {}
look = { active = "rgb(772233)", inactive = "rgb(404040)",
    active_text = "rgb(ffffaa)", inactive_text = "rgb(dddddd)", rounding = 3 }
following()
assert(values["general.col.active_border"] == border and not writes["general.col.active_border"])
assert(values["general.col.inactive_border"] == "rgb(445566)")
assert(values["group.col.border_active"] == border and values["group.col.border_inactive"] == "rgb(445566)")
assert(values["group.col.border_locked_inactive"] == gradient and not writes["group.col.border_locked_inactive"])
assert(values[bar .. "col.active"] == active and not writes[bar .. "col.active"])
assert(values[bar .. "col.locked_active"] == look.active and values[bar .. "col.inactive"] == look.inactive)
assert(values[bar .. "text_color"] == look.active_text and values[bar .. "text_color_inactive"] == "rgb(bbbbbb)")
assert(values[bar .. "height"] == 49 and values[bar .. "font_size"] == 20)
for _, field in ipairs({ "height", "font_size", "font_weight_active", "gradient_rounding", "gaps_in" }) do
    assert(not writes[bar .. field], "palette wrote " .. field)
end
look.rounding = 8
fixed()
assert(values[bar .. "gradient_rounding"] == 8 and user_calls == 1)
assert(not writes["general.col.active_border"])

-- A reload forgets removed pins; a style change still cannot reset a pinned radius.
load_config(function()
    hl.config({ ["group.groupbar.gradient_rounding"] = 8, general = { ["col.active_border"] = "rgb(334455)" } })
end)
assert(values["group.col.border_active"] == "rgb(334455)")
look.active, look.rounding = "rgb(456789)", 4
writes = {}
fixed()
assert(values[bar .. "col.active"] == look.active and values[bar .. "gradient_rounding"] == 8)
assert(not writes[bar .. "gradient_rounding"] and not writes["general.col.active_border"])
look, writes = nil, {}
fixed()
assert(not writes[bar .. "col.active"] and not writes[bar .. "gradient_rounding"])
assert(not pcall(module.setup, function() error("broken override") end))
assert(hl.config == set and not module.refresh)
io.popen = popen

-- Old or missing config modules must neither replay geometry nor prevent border updates.
if arg[1] then
    for _, legacy in ipairs({ false, function() error("legacy initializer replayed") end, {} }) do
        package.loaded[name], writes = legacy, {}
        fixed()
        assert(not next(writes))
        following()
        assert(values["general.col.active_border"] == "rgb(112233)")
        assert(writes["general.col.inactive_border"] and not writes[bar .. "height"])
    end
end
