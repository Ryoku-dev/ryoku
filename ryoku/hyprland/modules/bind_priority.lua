local priority = {}
local layers = { defaults = 1, rebind = 2, settings = 3, user = 4 }
local rebound = {}
local modifiers = {
    control = "ctrl",
    mod1 = "alt",
    meta = "super",
    mod4 = "super",
    win = "super",
    logo = "super",
}

function priority.rebound(chord)
    return setmetatable({ chord = chord }, rebound)
end

local function chord_id(chord)
    local keys = {}
    for key in chord:gmatch("[^+]+") do
        local name = key:match("^%s*(.-)%s*$"):lower()
        keys[#keys + 1] = modifiers[name] or name
    end
    table.sort(keys)
    return table.concat(keys, "+")
end

function priority.start()
    local bind, define_submap = hl.bind, hl.define_submap
    local layer, submap = layers.defaults, ""
    local bindings = {}

    local function register(chord, ...)
        if chord == false then return end
        local rank = layer
        if getmetatable(chord) == rebound then
            chord, rank = chord.chord, math.max(layer, layers.rebind)
        end

        local handle = bind(chord, ...)
        if not handle or type(chord) ~= "string" then return handle end

        local id = submap .. "\0" .. chord_id(chord)
        local current = bindings[id]
        if current and rank < current.rank then
            handle:set_enabled(false)
            return handle
        end
        if current and rank > current.rank then
            -- hl.unbind would also remove this chord from other submaps.
            for _, previous in ipairs(current.handles) do previous:set_enabled(false) end
            current = nil
        end
        -- Hyprland supports multiple actions declared by the same layer.
        current = current or { rank = rank, handles = {} }
        current.handles[#current.handles + 1] = handle
        bindings[id] = current
        return handle
    end

    local function define(name, reset, callback)
        local function scoped(...)
            local previous = submap
            submap = name
            local ok, err = pcall(callback, ...)
            submap = previous
            if not ok then error(err, 0) end
        end
        if type(reset) == "function" then
            callback = reset
            return define_submap(name, scoped)
        end
        return define_submap(name, reset, scoped)
    end

    hl.bind, hl.define_submap = register, define
    priority.started = true

    return {
        set_layer = function(name) layer = layers[name] end,
        finish = function()
            if hl.bind == register then hl.bind = bind end
            if hl.define_submap == define then hl.define_submap = define_submap end
        end,
    }
end

return priority
