local source = "ryoku/hyprland/modules/env.lua"
local arc, igpu, amd = "0x8086:0x56a5", "0x8086:0x4680", "0x1002:0x744c"

local function run(command)
    local pipe = assert(io.popen(command))
    local out = pipe:read("*a")
    assert(pipe:close(), command)
    return out
end

local work = run("mktemp -d"):gsub("\n$", "")

local function write(path, text)
    local file = assert(io.open(path, "w"))
    file:write(text, "\n")
    file:close()
end

-- A sysfs DRM class tree. Each card is { id = "vendor:device", statuses... };
-- an empty half of the id leaves that file out, as an unreadable card would.
local trees = 0
local function drm(...)
    trees = trees + 1
    local root = work .. "/drm" .. trees
    run("mkdir -p '" .. root .. "/renderD128'")
    for index, card in ipairs({ ... }) do
        local name = root .. "/card" .. (index - 1)
        run("mkdir -p '" .. name .. "/device'")
        local vendor, device = card.id:match("^([^:]*):(.*)$")
        if vendor ~= "" then write(name .. "/device/vendor", vendor) end
        if device ~= "" then write(name .. "/device/device", device) end
        for port, status in ipairs(card) do
            run("mkdir -p '" .. name .. "-DP-" .. port .. "'")
            write(name .. "-DP-" .. port .. "/status", status)
        end
    end
    return root
end

local function answer(text)
    return { read = function() return text end, close = function() end }
end

local function apply(root, machine)
    local vars = { HOME = "/home/ryoku-test", PATH = "/usr/bin" }
    local probes = 0
    local environment = {
        hl = { env = function(name, value) vars[name] = value end },
        os = { getenv = function(name) return vars[name] end },
        io = {
            open = function(path)
                if machine.nvidia and path == "/proc/driver/nvidia/version" then
                    return answer("")
                end
            end,
            popen = function(command)
                local connectors = command:find("RYOKU_DRM_CLASS_DIR", 1, true)
                if connectors then probes = probes + 1 end
                if machine.no_popen then return nil end
                -- the panel probe reads the host's own sysfs, so it is answered here
                if not connectors then return answer(machine.panel or "") end
                return io.popen("export RYOKU_DRM_CLASS_DIR='" .. root .. "'\n" .. command)
            end,
        },
    }
    setmetatable(environment, { __index = _G })
    assert(loadfile(source, "t", environment))()
    return vars, probes
end

local function check(name, want, root, machine)
    local vars, probes = apply(root, machine or {})
    assert(vars.AQ_NO_MODIFIERS == want,
        string.format("%s: AQ_NO_MODIFIERS = %s, want %s", name, tostring(vars.AQ_NO_MODIFIERS), tostring(want)))
    return vars, probes
end

local on, off = "connected", "disconnected"

local _, probes = check("Arc only", nil, drm({ id = arc, on, off }))
assert(probes == 1, "the connector probe did not run")
check("two Arc cards", nil, drm({ id = arc, on }, { id = "0x8086:0x5690", on, on }))
check("Arc with an idle iGPU", nil, drm({ id = igpu, off, off }, { id = arc, on }))
check("Arc with a connectorless iGPU", nil, drm({ id = igpu }, { id = arc, on }))

check("iGPU connected before Arc", "1", drm({ id = igpu, on }, { id = arc, on }))
check("iGPU connected after Arc", "1", drm({ id = arc, on }, { id = igpu, on }))
check("AMD beside Arc", "1", drm({ id = arc, on }, { id = amd, on }))
check("AMD with a 56xx id", "1", drm({ id = "0x1002:0x56a5", on }))
for _, id in ipairs({ "0x8086:0x4680", "0x8086:0x9a49", "0x8086:0x5916", "0x8086:0x4905", "0x8086:0xe20b" }) do
    check("Intel outside Alchemist " .. id, "1", drm({ id = id, on }))
end

check("card with no ids", "1", drm({ id = ":", on }))
check("card with no device id", "1", drm({ id = "0x8086:", on }))
check("card with no vendor id", "1", drm({ id = ":0x56a5", on }))
check("unreadable card beside Arc", "1", drm({ id = arc, on }, { id = ":", on }))

check("Arc with nothing connected", "1", drm({ id = arc, off, off }))
check("Arc with an unknown connector", "1", drm({ id = arc, "unknown" }))
check("no cards", "1", drm())
check("no drm directory", "1", work .. "/missing")
check("popen unavailable", "1", drm({ id = arc, on }), { no_popen = true })

local root = drm({ id = arc, on })
for _, machine in ipairs({
    { nvidia = true },
    { nvidia = true, panel = "0x8086\n" },
    { nvidia = true, panel = "0x1002\n" },
    { nvidia = true, no_popen = true },
}) do
    local vars, ran = check("nvidia", nil, root, machine)
    assert(ran == 0, "the connector probe ran on nvidia")
    local hybrid = machine.panel ~= nil
    assert((vars.LIBVA_DRIVER_NAME == "nvidia") == not hybrid, "wrong nvidia branch")
end

run("rm -rf '" .. work .. "'")
print("hyprland-env-modifiers: OK")
