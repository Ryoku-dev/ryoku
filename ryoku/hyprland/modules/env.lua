hl.env("XCURSOR_THEME",     "Bibata-Modern-Ice")
hl.env("XCURSOR_SIZE",      "24")
hl.env("HYPRCURSOR_THEME",  "Bibata-Modern-Ice")
hl.env("HYPRCURSOR_SIZE",   "24")

-- VA-API/GLX hints are nvidia-only, and forcing them when an iGPU drives the
-- panel freezes video decode on hybrid laptops (#55); set them only when nvidia
-- actually drives the internal panel, else let mesa auto-detect. Detect by the
-- vendor of the card whose eDP/LVDS/DSI connector is connected -- stable across
-- reboots and MUX/offload/dedicated modes, unlike backlight-interface names.
local function panel_vendor()
    local p = io.popen([[
        for c in /sys/class/drm/card*-eDP-* /sys/class/drm/card*-LVDS-* /sys/class/drm/card*-DSI-*; do
            [ -e "$c/status" ] && [ "$(cat "$c/status")" = connected ] || continue
            card=${c%-*}; card=${card%-*}
            cat "$card/device/vendor" 2>/dev/null && break
        done
    ]])
    if not p then return nil end
    local out = p:read("*a") or ""
    p:close()
    return out:match("0x%x+")
end

-- True only when every connected connector sits on an Intel Arc Alchemist card
-- (0x8086, device 0x56xx). No answer, or one unreadable card, counts as false.
local function only_arc_drives_displays()
    local p = io.popen([[
        drm=${RYOKU_DRM_CLASS_DIR:-/sys/class/drm}
        for c in "$drm"/card*-*; do
            [ "$(cat "$c/status" 2>/dev/null)" = connected ] || continue
            n=${c##*/}; card=$drm/${n%%-*}/device
            echo "$(cat "$card/vendor" 2>/dev/null):$(cat "$card/device" 2>/dev/null)"
        done
    ]])
    if not p then return false end
    local out = p:read("*a") or ""
    p:close()
    local arc = false
    for id in out:gmatch("[^\n]+") do
        if not id:match("^0x8086:0x56%x%x$") then return false end
        arc = true
    end
    return arc
end

local nvidia = io.open("/proc/driver/nvidia/version")
if nvidia then nvidia:close() end
local panel = panel_vendor()
-- Intel (0x8086) or AMD (0x1002) on the panel is the hybrid case: the iGPU decodes.
local igpu_panel = panel == "0x8086" or panel == "0x1002"

if nvidia and not igpu_panel then
    hl.env("LIBVA_DRIVER_NAME",         "nvidia")
    hl.env("NVD_BACKEND",               "direct") -- nvidia VA-API direct backend, Turing+
    hl.env("__GLX_VENDOR_LIBRARY_NAME", "nvidia")
    hl.env("__GL_GSYNC_ALLOWED",        "0")
    hl.env("__GL_VRR_ALLOWED",          "0")
elseif not nvidia and not only_arc_drives_displays() then
    -- No buffer modifiers (linear on Arc, X-tiled on older Intel). Added for a
    -- black, then inverted screen after a capture (9fa3fbe6d; its #11315 is a
    -- colour-management bug). Some sinks also refuse a mode without this (see
    -- monitors_user.lua.example; hyprwm/Hyprland#9736, UHD 620, is inconclusive).
    -- Arc-only setups no longer get that workaround: on an A380 the linear final
    -- copy was 4-5x slower (offscreen benchmark, 2026-12). Not on nvidia: it
    -- can't import the modifier-less buffer and SIGABRTs the first multi-GPU commit.
    hl.env("AQ_NO_MODIFIERS", "1")
end

hl.env("ELECTRON_OZONE_PLATFORM_HINT", "auto")

-- libei input for agents with their own computer use; the shell daemon
-- answers on this socket and refuses input while computer use is off.
hl.env("LIBEI_SOCKET", "ryoku-eis-0")

-- Prefer native Wayland (fall back to X11) so GTK/Qt get the compositor's
-- fractional scale, instead of XWayland force_zero_scaling drawing them at 1:1
-- in a corner of a logical-sized window at non-integer scales.
hl.env("GDK_BACKEND",                    "wayland,x11,*")
hl.env("QT_QPA_PLATFORM",                "wayland;xcb")
hl.env("QT_AUTO_SCREEN_SCALE_FACTOR",    "1")
hl.env("QT_WAYLAND_DISABLE_WINDOWDECORATION", "1")

-- GTK4 apps (nautilus, the file manager) hang at startup on wlroots compositors:
-- the default renderer opens its display through org.gnome.Mutter.ServiceChannel,
-- which only exists under GNOME's Mutter, so on Hyprland it never connects. The
-- GL renderer takes a direct Wayland path instead, so pin it: a GTK stack upgrade
-- must never leave the file manager unable to open.
hl.env("GSK_RENDERER", "gl")

-- qt6ct, not kde: the kde platform theme reads ~/.config/kdeglobals (which the
-- daemon keeps in sync) but needs plasma-integration, which Ryoku does not ship,
-- so switching here would strip plain Qt apps of their palette, Papirus icons
-- and font. A user who installs plasma-integration can set kde here themselves.
hl.env("QT_QPA_PLATFORMTHEME", "qt6ct")

-- Shared QML modules (Ryoku.Ui, Ryoku.PluginKit, Ryoku.Blobs) live in
-- /usr/lib/qt6/qml on an installed system, which Qt finds on its own. A
-- deploy.sh checkout puts them under ~/.local instead, and only the daemon
-- injects that path (ipc/daemon.go setupQmlImportPath) -- so the configs it
-- supervises resolve the imports while `qs -c hub` from a keybind does not.
-- Set it for the session so both paths behave the same.
hl.env("QML_IMPORT_PATH",  os.getenv("HOME") .. "/.local/lib/qt6/qml")

-- The shell daemon registers as the PolicyKit1 authentication agent, so an
-- administrator password is asked for on a Ryoku island instead of the stock
-- agent's grey dialog. The daemon reads it at startup; without it the daemon
-- leaves the slot alone.
hl.env("RYOKU_POLKIT_AGENT", "1")
hl.env("QML2_IMPORT_PATH", os.getenv("HOME") .. "/.local/lib/qt6/qml")

-- deploy.sh builds the ryoku-* binaries into ~/.local/bin; put it first so the
-- session runs them, not the package's /usr/bin copies. Inert on a package
-- install, where ~/.local/bin holds no ryoku binaries.
local local_bin = (os.getenv("HOME") or "") .. "/.local/bin"
local entries = { local_bin }
local inherited = os.getenv("PATH") or ""
-- An empty PATH has no components; splitting it would add "" (the cwd).
if inherited ~= "" then
    for entry in (inherited .. ":"):gmatch("(.-):") do
        if entry ~= local_bin then
            entries[#entries + 1] = entry
        end
    end
end
hl.env("PATH", table.concat(entries, ":"))


hl.env("EDITOR", "nvim")
hl.env("VISUAL", "nvim")