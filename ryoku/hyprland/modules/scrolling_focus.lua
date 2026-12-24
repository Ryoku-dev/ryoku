-- Temporary guard for Hyprland scrolling at column_width 1.0.
-- A neighboring column parks almost entirely on the adjacent monitor. The
-- window stays mapped to its home output, so that screen can look empty, but
-- follow_mouse focuses the hidden column and a click slides the original tape.
-- A parked column also keeps a few pixels on its own monitor, so crossing the
-- shared edge focuses an app that is not on screen.
--
-- Remove this module when the installed Hyprland clips scrolling-tape pointer
-- hits to the window's home monitor and ignores hover on a parked column.
-- Until that release is installed, this file is the shipped workaround.
-- user.lua still loads last and can override it.

local rejecting_cross_monitor_focus = false

-- Lua width and height are the unrotated mode size. Odd transforms swap them.
local function monitor_logical_size(mon)
	local scale = mon.scale or 1
	local mw = (mon.width or 0) / scale
	local mh = (mon.height or 0) / scale
	if (mon.transform or 0) % 2 == 1 then
		mw, mh = mh, mw
	end
	return mw, mh
end

local function box_overlaps_monitor(win, mon)
	if type(win.at) ~= "table" or type(win.size) ~= "table" or not mon then
		return false
	end
	local position = type(mon.position) == "table" and mon.position or {}
	local mx = mon.x or position.x or 0
	local my = mon.y or position.y or 0
	local mw, mh = monitor_logical_size(mon)
	local left, top = win.at.x, win.at.y
	local right, bottom = left + win.size.x, top + win.size.y
	return left < mx + mw and right > mx and top < my + mh and bottom > my
end

local function reject_leaked_column(win, cursor_mon)
	if rejecting_cross_monitor_focus or not win or win.floating then
		return
	end
	if win.fullscreen and win.fullscreen ~= 0 then
		return
	end
	local home = win.monitor
	if not cursor_mon or not home or cursor_mon.id == home.id then
		return
	end
	if not box_overlaps_monitor(win, cursor_mon) then
		return
	end
	rejecting_cross_monitor_focus = true
	-- Focusing the pointer's monitor drops the leaked window. Without
	-- no_warps that dispatch also throws the pointer to the monitor center.
	local cursor_no_warps_orig = hl.get_config("cursor.no_warps")
	hl.config({ cursor = { no_warps = true } })
	hl.dispatch(hl.dsp.focus({ monitor = cursor_mon.name }))
	hl.config({ cursor = { no_warps = cursor_no_warps_orig } })
	rejecting_cross_monitor_focus = false
end

-- Only hover (reason 1, FOCUS_REASON_FFM) is rejected, so keys and
-- dispatchers still reach the column.
local FOCUS_BY_HOVER = 1
local PARKED_MAX_VISIBLE = 64

local function visible_width(win, mon)
	if type(win.at) ~= "table" or type(win.size) ~= "table" then
		return nil
	end
	local position = type(mon.position) == "table" and mon.position or {}
	local mx = mon.x or position.x or 0
	local mw = monitor_logical_size(mon)
	return math.min(win.at.x + win.size.x, mx + mw) - math.max(win.at.x, mx)
end

local function reject_parked_hover(win, cursor_mon)
	local home, ws = win.monitor, win.workspace
	if win.floating or not home or not cursor_mon or home.id ~= cursor_mon.id then
		return
	end
	if not ws or ws.tiled_layout ~= "scrolling" then
		return
	end
	local width = visible_width(win, home)
	if not width or width >= PARKED_MAX_VISIBLE then
		return
	end
	local best, best_width = nil, PARKED_MAX_VISIBLE
	for _, other in ipairs(hl.get_workspace_windows(tostring(ws.id)) or {}) do
		local w = not other.floating and visible_width(other, home)
		if w and w > best_width then
			best, best_width = other, w
		end
	end
	if not best then
		return
	end
	local no_warps = hl.get_config("cursor.no_warps")
	hl.config({ cursor = { no_warps = true } })
	hl.dispatch(hl.dsp.focus({ window = "address:" .. best.address }))
	hl.config({ cursor = { no_warps = no_warps } })
end

hl.on("window.active", function(win, reason)
	local cursor_mon = hl.get_monitor_at_cursor()
	if win and reason == FOCUS_BY_HOVER then
		reject_parked_hover(win, cursor_mon)
	end
	reject_leaked_column(hl.get_active_window(), cursor_mon)
end)

hl.on("monitor.focused", function(mon)
	reject_leaked_column(hl.get_active_window(), mon or hl.get_monitor_at_cursor())
end)
