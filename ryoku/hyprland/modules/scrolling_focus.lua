-- Hyprland's scrolling layout keeps a few pixels of the parked neighbour column
-- on the monitor's edge, and hover focuses it there although it is not on
-- screen. Going over the edge to the next monitor then left the hidden column
-- focused, and a click on that empty screen slid the tape of the first one.
-- Hand the focus back to the column on screen. Remove this once Hyprland
-- ignores hover on a parked column.

local FOCUS_BY_HOVER = 1 -- keys, dispatchers and new windows pass through
local PARKED_MAX_VISIBLE = 64

-- Lua width is the unrotated mode size. Odd transforms swap it with height.
local function visible_width(win, mon)
	local width = ((mon.transform or 0) % 2 == 1 and mon.height or mon.width) / (mon.scale or 1)
	return math.min(win.at.x + win.size.x, mon.x + width) - math.max(win.at.x, mon.x)
end

hl.on("window.active", function(win, reason)
	if reason ~= FOCUS_BY_HOVER or not win or win.floating then
		return
	end
	local home, ws = win.monitor, win.workspace
	if not home or not ws or ws.tiled_layout ~= "scrolling" or visible_width(win, home) >= PARKED_MAX_VISIBLE then
		return
	end
	local best, best_width = nil, PARKED_MAX_VISIBLE
	for _, other in ipairs(hl.get_workspace_windows(tostring(ws.id)) or {}) do
		local width = other.floating and 0 or visible_width(other, home)
		if width > best_width then
			best, best_width = other, width
		end
	end
	if not best then
		return
	end
	-- the focus would otherwise throw the pointer to the middle of that window
	local no_warps = hl.get_config("cursor.no_warps")
	hl.config({ cursor = { no_warps = true } })
	pcall(hl.dispatch, hl.dsp.focus({ window = "address:" .. best.address }))
	hl.config({ cursor = { no_warps = no_warps } })
end)
