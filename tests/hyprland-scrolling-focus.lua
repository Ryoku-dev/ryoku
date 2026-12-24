-- modules/scrolling_focus.lua against a fake hl: hover on a parked column goes
-- back to the column on screen, every other focus is left alone. The geometry
-- is from a nested Hyprland 0.57.2 with two 1000x600 outputs.
local handler, focused
hl = {
	on = function(event, fn) assert(event == "window.active"); handler = fn end,
	config = function(c) hl.no_warps = c.cursor.no_warps end,
	get_config = function() return hl.no_warps end,
	dispatch = function(action) assert(hl.no_warps, "the pointer would warp"); focused = action.window end,
	dsp = { focus = function(target) return target end },
	no_warps = false,
}
dofile("ryoku/hyprland/modules/scrolling_focus.lua")

local function check(name, want, opts)
	local home = { id = 1, x = 0, y = 0, width = 1000, height = 600, transform = opts.transform or 0, scale = 1 }
	local ws = { id = 1, tiled_layout = opts.layout or "scrolling" }
	local wide = opts.wide or 966
	local function win(address, x)
		return { address = address, at = { x = x, y = 12 }, size = { x = wide, y = 576 }, floating = false, monitor = home, workspace = ws }
	end
	local screen = win("shown", 17)
	local parked = win("parked", opts.parked_x or 997)
	hl.get_workspace_windows = function() return { win("left", -963), screen, parked } end
	focused = nil
	handler(opts.hover == "shown" and screen or parked, opts.reason or 1)
	assert(focused == want, name .. ": focused " .. tostring(focused))
	assert(hl.no_warps == false, name .. ": cursor.no_warps was not put back")
end

check("hover on the parked column", "address:shown", {})
check("a key or a dispatcher reaches it", nil, { reason = 0 })
check("hover on the column on screen", nil, { hover = "shown" })
check("another layout", nil, { layout = "dwindle" })
check("a portrait screen", "address:shown", { transform = 1, wide = 566, parked_x = 597 })
print("hyprland scrolling focus: ok")
