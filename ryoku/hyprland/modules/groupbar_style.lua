-- Only data crosses from the shared style resolver into the compositor.
local hex = "(%x%x%x%x%x%x)"
local record = "^" .. table.concat({ hex, hex, hex, hex, "(%d+)" }, " ") .. "\n?$"

return function()
    local pipe = io.popen("ryoku-tab-style 2>/dev/null", "r")
    if not pipe then return end
    local data = pipe:read("*a")
    -- The compositor can reap the child before Lua closes the pipe.
    pipe:close()
    if not data then return end
    local active, inactive, active_text, inactive_text, rounding = data:match(record)
    if not active then return end
    return {
        active = "rgb(" .. active .. ")", inactive = "rgb(" .. inactive .. ")",
        active_text = "rgb(" .. active_text .. ")", inactive_text = "rgb(" .. inactive_text .. ")",
        rounding = tonumber(rounding),
    }
end
