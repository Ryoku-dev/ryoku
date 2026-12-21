local style = require("modules.groupbar_style")
local groupbar = {}
local pinned, last_rounding = {}, nil

-- A gradient can itself be a table. Only these config sections contain keys.
local sections = { general = true, ["general.col"] = true, group = true,
    ["group.col"] = true, ["group.groupbar"] = true, ["group.groupbar.col"] = true }

local function record(options, prefix)
    for key, value in pairs(options) do
        if type(key) == "string" then
            local path = prefix .. key:gsub(":", ".")
            if sections[path] and type(value) == "table" then
                record(value, path .. ".")
            else
                pinned[path] = true
            end
        end
    end
end

local function unpinned(prefix, options)
    for key in pairs(options) do
        if pinned[prefix .. key] then options[key] = nil end
    end
    return options
end

local function borders()
    local active = hl.get_config("general.col.active_border")
    local inactive = hl.get_config("general.col.inactive_border")
    return unpinned("group.", {
        ["col.border_active"] = active, ["col.border_locked_active"] = active,
        ["col.border_inactive"] = inactive, ["col.border_locked_inactive"] = inactive,
    })
end

local function refresh(general)
    if general and next(unpinned("general.", general)) then hl.config({ general = general }) end
    local group = borders()
    local look = style()
    if look then
        local bar = unpinned("group.groupbar.", {
            ["col.active"] = look.active, ["col.locked_active"] = look.active,
            ["col.inactive"] = look.inactive, ["col.locked_inactive"] = look.inactive,
            text_color = look.active_text, text_color_inactive = look.inactive_text,
            gradient_rounding = look.rounding ~= last_rounding and look.rounding or nil,
        })
        last_rounding = look.rounding
        if next(bar) then group.groupbar = bar end
    end
    if next(group) then hl.config({ group = group }) end
end

function groupbar.setup(load_overrides)
    pinned, last_rounding, groupbar.refresh = {}, nil, nil
    hl.config({ group = { groupbar = {
        gradients = true, height = 30, font_size = 13, font_weight_active = "semibold",
        gaps_in = 4, gaps_out = 0, gradient_round_only_edges = false,
        indicator_height = 0, indicator_gap = 0,
    } } })
    refresh()

    -- Track writes, not value differences: an override may match today's palette.
    local config = hl.config
    local function observe(options, ...)
        if type(options) == "table" then record(options, "") end
        return config(options, ...)
    end
    hl.config = observe
    local ok, err = pcall(load_overrides)
    if hl.config == observe then hl.config = config end
    if not ok then error(err, 0) end
    if pinned["general.col.active_border"] or pinned["general.col.inactive_border"] then
        local group = borders()
        if next(group) then hl.config({ group = group }) end
    end
    groupbar.refresh = refresh
end

return groupbar
