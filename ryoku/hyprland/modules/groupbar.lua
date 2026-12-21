local home = os.getenv("HOME")
local config = os.getenv("XDG_CONFIG_HOME") or home .. "/.config"
local cache = os.getenv("XDG_CACHE_HOME") or home .. "/.cache"

local function read(path)
    local file = io.open(path, "r")
    if not file then return "" end
    local data = file:read("*a")
    file:close()
    return data
end

local function field(data, key)
    return data:match('"' .. key .. '"%s*:%s*"([^"]*)"')
end

local function theme_settings()
    local shell = read(config .. "/ryoku/shell.json")
    for theme in shell:gmatch('"theme"%s*:%s*(%b{})') do
        if field(theme, "colours") or field(theme, "design") then return theme end
    end
    return ""
end

local function mix(base, ink, weight)
    local function channel(i)
        local a = tonumber(base:sub(i, i + 1), 16)
        local b = tonumber(ink:sub(i, i + 1), 16)
        return math.floor(a + (b - a) * weight + 0.5)
    end
    return ("%02x%02x%02x"):format(channel(1), channel(3), channel(5))
end

local function palette(theme)
    local colors = {}
    for key, hex in read(cache .. "/ryoku/colors.json"):gmatch('"(%w+)"%s*:%s*"#(%x%x%x%x%x%x)"') do
        colors[key] = hex
    end
    local name = field(theme, "theme")
    local fixed = name and name ~= "" and name ~= "Wallpaper" and name ~= "Default"
    if not (fixed or field(theme, "colours") == "wallpaper") or not colors.onSurface then
        local mode = field(read(config .. "/ryoku/matugen.json"), "mode")
        local surface = colors.surface or colors.background or "100e0c"
        local light = mode == "light" or (mode ~= "dark" and tonumber(surface:sub(1, 2), 16) >= 128)
        -- Signature roles from docs/material/colours.json.
        if light then
            return {
                surfaceContainer = "f4ede6", onSurface = "36322d", onSurfaceVariant = "635e59",
                secondaryContainer = "ffdbcf", onSecondaryContainer = "5d4036",
            }
        end
        return {
            surfaceContainer = "1c1916", onSurface = "ece4dd", onSurfaceVariant = "b1aaa3",
            secondaryContainer = "5d4036", onSecondaryContainer = "ffdbcf",
        }
    end
    return colors
end

local radii = { lithic = 3, material = 8, adwaita = 9, fluent = 4 }

local function apply()
    local theme = theme_settings()
    local style = field(theme, "design") or "lithic"
    local p = palette(theme)
    local base = p.surfaceContainer or p.surface or p.background or "1c1916"
    local ink = p.onSurface
    local muted = p.onSurfaceVariant or ink
    local selected = mix(base, ink, style == "adwaita" and 0.1 or 0.12)
    local label = ink
    if style == "material" and p.secondaryContainer and p.onSecondaryContainer
        and p.secondaryContainer ~= base then
        selected, label = p.secondaryContainer, p.onSecondaryContainer
    end
    if field(theme, "contrast") == "high" then
        selected, label, muted = ink, base, ink
    end

    local active = hl.get_config("general.col.active_border")
    local inactive = hl.get_config("general.col.inactive_border")
    hl.config({ group = {
        ["col.border_active"] = active,
        ["col.border_inactive"] = inactive,
        ["col.border_locked_active"] = active,
        ["col.border_locked_inactive"] = inactive,
        groupbar = {
            gradients = true,
            height = 30,
            font_size = 13,
            font_weight_active = "semibold",
            gaps_in = 4,
            gaps_out = 0,
            gradient_round_only_edges = false,
            gradient_rounding = radii[style] or radii.lithic,
            indicator_height = 0,
            indicator_gap = 0,
            ["col.active"] = "rgb(" .. selected .. ")",
            ["col.inactive"] = "rgb(" .. base .. ")",
            ["col.locked_active"] = "rgb(" .. selected .. ")",
            ["col.locked_inactive"] = "rgb(" .. base .. ")",
            text_color = "rgb(" .. label .. ")",
            text_color_inactive = "rgb(" .. muted .. ")",
        },
    } })
end

return apply
