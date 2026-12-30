-- Process tagging (modules/process_tag.lua), the taggers window_rules.lua
-- registers and the tearing exceptions (modules/tearing.lua), with and without
-- Game Mode, against a fake /proc and a fake hl: no running compositor.
local files = {}

local function proc(pid, comm, ppid, start, cmdline)
    local dir = "/proc/" .. pid .. "/"
    files[dir .. "comm"] = comm .. "\n"
    files[dir .. "status"] = "Name:\t" .. comm .. "\nPPid:\t" .. ppid .. "\n"
    local fields = {}
    for _ = 3, 21 do fields[#fields + 1] = "0" end
    fields[#fields + 1] = tostring(start)
    files[dir .. "stat"] = pid .. " (" .. comm .. ") " .. table.concat(fields, " ")
    files[dir .. "cmdline"] = ((cmdline or comm):gsub(" ", "\0")) .. "\0"
end

local function gone(pid)
    for _, name in ipairs({ "comm", "status", "stat", "cmdline" }) do
        files["/proc/" .. pid .. "/" .. name] = nil
    end
end

local handlers, dispatched, rules, windows, timers, rule_order, environment

local function load(open_windows)
    handlers, dispatched, rules, windows, timers, rule_order = {}, {}, {}, open_windows or {}, {}, {}
    environment = {
        hl = {
            config = function() end,
            on = function(event, handler)
                handlers[event] = handlers[event] or {}
                table.insert(handlers[event], handler)
            end,
            window_rule = function(rule)
                rules[rule.name] = rule
                rule_order[rule.name] = #rule_order + 1
                rule_order[#rule_order + 1] = rule.name
            end,
            dispatch = function(action) dispatched[#dispatched + 1] = action end,
            dsp = { window = {
                tag = function(args) return args end,
                resize = function(args) return args end,
                move = function(args) return args end,
            } },
            get_windows = function() return windows end,
            timer = function(fn, opts)
                timers[#timers + 1] = { fn = fn, timeout = opts.timeout, type = opts.type }
                return {}
            end,
            get_config = function() return {} end,
        },
        io = {
            open = function(path)
                local body = files[path]
                if not body then return nil end
                return { read = function() return body end, close = function() end }
            end,
        },
    }
    setmetatable(environment, { __index = _G })
    local modules = {}
    for _, name in ipairs({ "process_tag", "tearing" }) do
        modules["modules." .. name] = assert(loadfile("ryoku/hyprland/modules/" .. name .. ".lua", "t", environment))()
    end
    environment.require = function(name)
        return assert(modules[name], "unexpected require " .. name)
    end
    assert(loadfile("ryoku/hyprland/modules/window_rules.lua", "t", environment))()
end

local function tags_for(address, from)
    local out = {}
    for i = from or 1, #dispatched do
        if dispatched[i].window == "address:" .. address then out[#out + 1] = dispatched[i].tag end
    end
    table.sort(out)
    return table.concat(out, ",")
end

local function open(pid, address)
    local before = #dispatched
    local win = { pid = pid, address = address, tags = {}, title = "" }
    windows[#windows + 1] = win
    for _, handler in ipairs(handlers["window.open"]) do handler(win) end
    return tags_for(address, before + 1)
end

-- Fire the timers pending now; a timer they schedule waits for the next call.
local function run_timers()
    local due = timers
    timers = {}
    for _, t in ipairs(due) do
        assert(t.type == "oneshot", "retry timers must be oneshot")
        t.fn()
    end
    return #due
end

-- Game Mode on: hyprland.lua and the live Game Mode action both run
-- game_mode.lua after window_rules.lua.
local function game_mode()
    environment.hl.config = function(cfg)
        assert(not cfg.misc or cfg.misc.vrr == nil, "Game Mode replaces the user's VRR policy")
        assert(not cfg.general or cfg.general.allow_tearing == nil, "Game Mode forces tearing on")
    end
    assert(loadfile("ryoku/hyprland/modules/game_mode.lua", "t", environment))()
end

-- A window rule pattern is RE2; the ones that set immediate use only a
-- top-level alternation and an escaped bracket beyond what a Lua pattern has.
local function re(pattern, s)
    local alts = pattern:match("^%^%((.*)%)%$$")
    if alts then
        for alt in alts:gmatch("[^|]+") do
            if re("^" .. alt .. "$", s) then return true end
        end
        return false
    end
    return s:find((pattern:gsub("\\%[", "%%["))) ~= nil
end

-- Whether a window tears: the last rule, in load order, that matches it and
-- sets immediate decides, as in Hyprland.
local function tears(win)
    local verdict
    for _, name in ipairs(rule_order) do
        local rule = rules[name]
        if rule.immediate ~= nil then
            local hit = true
            for key, want in pairs(rule.match) do
                if key == "tag" then
                    local has = false
                    for _, t in ipairs(win.tags or {}) do has = has or t == want end
                    hit = hit and has
                elseif key == "class" or key == "title" then
                    hit = hit and re(want, win[key] or "")
                else
                    error(name .. " matches on " .. key .. ", which tears() cannot judge")
                end
            end
            if hit then verdict = rule.immediate end
        end
    end
    return verdict
end

local function expect(got, want, what)
    assert(got == want, string.format("%s: got %q, want %q", what, got, want))
end

-- systemd -> steam -> reaper -> sh -> pressure-vessel -> bwrap -> python3
-- (proton) -> wine -> the game; the client's own helper and a terminal the
-- game started hang off the same tree.
proc(1, "systemd", 0, 1)
proc(100, "steam", 1, 10)
proc(101, "steamwebhelper", 100, 11)
proc(200, "reaper", 100, 20, "/steam/ubuntu12_32/reaper SteamLaunch AppId=1 -- game")
proc(201, "sh", 200, 21)
proc(202, "pressure-vessel", 201, 22)
proc(203, "bwrap", 202, 23)
proc(204, "python3", 203, 24)
proc(205, "wine64-preloader", 204, 25)
proc(206, "Game.exe", 205, 26)
proc(210, "kitty", 200, 30)
proc(300, "zenity", 1, 40)
proc(400, "reaper", 1, 50, "/usr/bin/reaper --not-steam")
proc(401, "app", 400, 51)

load()
local launched = rules["steam-native-launched"]
assert(launched and launched.match.tag == "steam-game", "no rule carries the steam-game tag")
for _, prop in ipairs({ "no_blur", "no_shadow", "opaque", "idle_inhibit", "immediate" }) do
    assert(launched[prop] == rules["steam-native"][prop], "steam-game rule differs on " .. prop)
end

expect(open(206, "game"), "+steam-game", "a game under the reaper, past every wrapper")
expect(open(101, "helper"), "", "steamwebhelper")
expect(open(210, "kitty"), "", "a terminal started from a game")
expect(open(300, "plain"), "", "an app outside Steam")
expect(open(401, "other-reaper"), "", "a process named reaper without SteamLaunch")

expect(open(206, "game-2"), "+steam-game", "a second window from the game")

-- No answer outlives its window: once the chain above a process changes (its
-- parents exit and it is reparented to init), its next window is walked
-- afresh rather than handed the first window's answer.
proc(250, "Game8.exe", 205, 66)
expect(open(250, "before-reparent"), "+steam-game", "a game under the reaper")
proc(250, "Game8.exe", 1, 66)
expect(open(250, "after-reparent"), "", "the same process after its parents exited")

-- A recycled pid (new start time) is tested afresh.
proc(206, "zenity", 1, 99)
expect(open(206, "reused"), "", "a recycled pid")

-- A read that fails mid-walk settles nothing, so the next window retries.
proc(220, "Game2.exe", 205, 60)
gone(203)
expect(open(220, "race"), "", "a walk through an exited process")
assert(#timers == 1 and timers[1].timeout == 250, "an unsettled window must be retried soon")
proc(203, "bwrap", 202, 23)
run_timers()
expect(tags_for("race"), "+steam-game", "the timed retry of the unsettled window")
assert(#timers == 0, "a settled retry must not schedule another")
expect(open(220, "race-2"), "+steam-game", "a later window from the same process")

-- The retries are bounded: three, then the window is left alone.
proc(225, "Game5.exe", 205, 63)
gone(205)
expect(open(225, "stuck"), "", "a walk that never settles")
local fired = 0
while #timers > 0 do fired = fired + run_timers() end
assert(fired == 3, "retries must stop after three, fired " .. fired)
proc(205, "wine64-preloader", 204, 25)

-- A window closed before its retry is not touched.
gone(203)
proc(226, "Game6.exe", 205, 64)
expect(open(226, "closed"), "", "an unsettled window")
windows[#windows] = nil
proc(203, "bwrap", 202, 23)
run_timers()
expect(tags_for("closed"), "", "a retry after the window closed")

-- An unreadable window process (its own comm) is retried the same way.
proc(227, "Game7.exe", 205, 65)
local comm227 = files["/proc/227/comm"]
files["/proc/227/comm"] = nil
expect(open(227, "own-comm"), "", "a window whose own process cannot be read")
assert(#timers == 1, "an unreadable window process must be retried")
files["/proc/227/comm"] = comm227
run_timers()
expect(tags_for("own-comm"), "+steam-game", "the retry once its comm reads")

-- An unreadable reaper command line settles nothing either.
proc(230, "Game3.exe", 205, 61)
local reaper_cmdline = files["/proc/200/cmdline"]
files["/proc/200/cmdline"] = nil
expect(open(230, "no-cmdline"), "", "a reaper whose command line cannot be read")
files["/proc/200/cmdline"] = reaper_cmdline
expect(open(230, "no-cmdline-2"), "+steam-game", "the retry once the command line reads")

-- A process that execs keeps its pid and start time; the new program is
-- tested as itself, not handed the old program's answer.
proc(240, "launcher-stub", 1, 62)
expect(open(240, "pre-exec"), "", "the process before its exec")
proc(240, "Game4.exe", 205, 62)
expect(open(240, "post-exec"), "+steam-game", "the same process after its exec")

-- Unreal Engine, always opaque: the editor by name, a pop-up helper by its
-- parent, a build from an engine tree by its path.
proc(500, "UnrealEditor", 1, 70, "/opt/ue/Engine/Binaries/Linux/UnrealEditor")
proc(501, "UnrealEditor", 500, 71)
proc(502, "MyGameEditor", 1, 72, "/home/u/ue/Engine/Binaries/Linux/MyGameEditor /p/My.uproject")
proc(503, "CrashReportClie", 1, 73)
load()
local ue_rule = rules["unreal-engine"]
assert(ue_rule and ue_rule.match.tag == "unreal-engine", "no rule carries the unreal-engine tag")
for _, prop in ipairs({ "no_blur", "no_shadow", "opaque", "idle_inhibit" }) do
    assert(ue_rule[prop] == rules["steam-native"][prop], "unreal-engine rule differs on " .. prop)
end
assert(ue_rule.immediate == nil, "the look rule must leave tearing to modules/tearing.lua")
assert(ue_rule.no_anim == true and ue_rule.no_dim == true, "no UE window may animate or dim")
local tearing_rules = { "unreal-engine-untorn", "parsec-untorn", "bodycam-untorn", "unreal-game", "unreal-play-in-editor" }
for _, name in ipairs(tearing_rules) do
    assert(rules[name], "no " .. name .. " rule")
    for key in pairs(rules[name]) do
        assert(key == "name" or key == "match" or key == "immediate",
            name .. " sets " .. key .. ": UE game windows differ from the editor on tearing only")
    end
end
assert(rules["unreal-play-in-editor"].match.tag == "unreal-engine", "the PIE rule must need the unreal-engine tag")
-- The PIE title is UE's PlayInEditor_WindowTitleFormat; this escape is the only
-- RE2 syntax the pattern uses that differs in a Lua pattern.
local pie_title = rules["unreal-play-in-editor"].match.title:gsub("\\%[", "%%[")
for _, title in ipairs({
    "Lyra Preview [NetMode: Standalone 0]  (64-bit/Vulkan SM6)",
    "Lyra Preview [NetMode: Client 1]  (64-bit/Vulkan SM6)",
    "Lyra Preview [NetMode: Server 0] Fixed 60fps (64-bit/Vulkan SM6)",
}) do
    assert(title:find(pie_title), "the PIE title rule misses " .. title)
end
for _, title in ipairs({ "Lyra - Unreal Editor", "Message Log", "Preview", "Lyra Preview" }) do
    assert(not title:find(pie_title), "the PIE title rule tears the editor window " .. title)
end
expect(open(500, "ue"), "+unreal-engine", "the editor")
expect(open(501, "ue-popup"), "+unreal-engine", "an editor child process")
expect(open(502, "ue-path"), "+unreal-engine", "a binary under Engine/Binaries")
expect(open(503, "ue-crash"), "+unreal-engine", "the crash reporter (comm cut to 15)")
proc(510, "dotnet", 500, 74)
proc(511, "helper-a", 510, 75)
proc(512, "helper-b", 511, 76)
proc(513, "helper-c", 512, 77)
proc(514, "helper-d", 513, 78)
proc(515, "ue-subwindow", 514, 79)
expect(open(515, "ue-deep"), "+unreal-engine", "a helper six processes below the editor")
proc(520, "UnrealEditor", 1, 90, "/opt/ue/Engine/Binaries/Linux/UnrealEditor /p/Game.uproject -game")
expect(open(520, "ue-game"), "+unreal-engine,+unreal-game", "the editor binary run with -game")
proc(521, "Game.exe", 1, 91, "/games/Game.exe -game")
expect(open(521, "not-ue"), "", "-game on a binary that is not Unreal")
proc(522, "UnrealEditor", 1, 92, "/opt/ue/Engine/Binaries/Linux/UnrealEditor /p/Game.uproject -gamepad")
expect(open(522, "ue-gamepad"), "+unreal-engine", "an option that only starts with -game")
proc(523, "UnrealEditor", 500, 94, "/opt/ue/Engine/Binaries/Linux/UnrealEditor /p/Game.uproject /Game/Map -game -PIEVIACONSOLE")
expect(open(523, "ue-standalone"), "+unreal-engine,+unreal-game", "a Standalone Game the editor started")
proc(524, "CrashReportClie", 520, 95)
expect(open(524, "ue-game-crash"), "+unreal-engine", "the crash reporter of a -game process")

-- An exec can keep the pid, the start time and even the comm while argv
-- changes, so a "no" from before the exec must not stick to the program after.
proc(530, "launcher", 1, 93, "/usr/bin/launcher --pick")
expect(open(530, "same-comm-pre"), "", "a launcher before its exec")
proc(530, "launcher", 1, 93, "/opt/ue/Engine/Binaries/Linux/launcher /p/Game.uproject")
expect(open(530, "same-comm-post"), "+unreal-engine", "the same comm after an exec into an engine binary")

-- Who tears, by the last matching immediate rule, without Game Mode and then
-- with it: the editor, its pop-ups and Parsec never, Unreal game windows and
-- Steam games always, whoever launched them.
local pie = "Lyra Preview [NetMode: Standalone 0]  (64-bit/Vulkan SM6)"
local cases = {
    { "the editor", { tags = { "unreal-engine" }, title = "Lyra - Unreal Editor" }, false, false },
    { "an editor pop-up", { tags = { "unreal-engine" }, title = "" }, false, false },
    { "an editor Steam launched", { tags = { "steam-game", "unreal-engine" } }, false, false },
    { "a UE -game window", { tags = { "unreal-engine", "unreal-game" } }, true, true },
    { "a UE -game window Steam launched", { tags = { "steam-game", "unreal-engine", "unreal-game" } }, true, true },
    { "the PIE window", { tags = { "unreal-engine" }, title = pie }, true, true },
    { "Parsec", { tags = { "parsec" }, class = "parsecd" }, false, false },
    { "a Parsec Steam launched", { tags = { "steam-game", "parsec" }, class = "parsecd" }, false, false },
    { "a Steam game", { tags = { "steam-game" } }, true, true },
    { "a steam_app window", { class = "steam_app_42" }, true, true },
    { "Bodycam", { class = "steam_app_2406770", tags = { "steam-game" } }, false, false },
    { "a game whose number starts like Bodycam's", { class = "steam_app_24067701" }, true, true },
    { "a plain window", { class = "zenity" }, nil, nil },
}
for _, c in ipairs(cases) do
    assert(tears(c[2]) == c[3], c[1] .. " tears " .. tostring(tears(c[2])) .. " without Game Mode")
end
game_mode()
for _, c in ipairs(cases) do
    assert(tears(c[2]) == c[4], c[1] .. " tears " .. tostring(tears(c[2])) .. " with Game Mode on")
end
load()

-- Parsec, always opaque and untorn, by process.
local parsec_rule = rules["parsec"]
assert(parsec_rule and parsec_rule.match.tag == "parsec", "no rule carries the parsec tag")
for _, prop in ipairs({ "no_blur", "no_shadow", "opaque", "idle_inhibit" }) do
    assert(parsec_rule[prop] == rules["steam-native"][prop], "parsec rule differs on " .. prop)
end
assert(parsec_rule.immediate == nil, "the look rule must leave tearing to modules/tearing.lua")
proc(1296, "systemd", 1, 2, "/usr/lib/systemd/systemd --user")
proc(700, "parsecd", 1296, 100, "/usr/bin/parsecd")
proc(701, "parsecd-helper", 1, 101, "/usr/bin/parsecd-helper")
proc(702, "sh", 700, 102)
proc(703, "kitty", 702, 103)
expect(open(700, "parsec"), "+parsec", "Parsec under the user's systemd")
expect(open(701, "parsec-lookalike"), "", "a program whose name only starts with parsecd")
expect(open(703, "kitty-from-parsec"), "", "a terminal Parsec started through a shell")

-- A config reload tags the windows already open.
load({ { pid = 220, address = "open-at-reload", tags = {} } })
expect(tags_for("open-at-reload"), "+steam-game", "the sweep over open windows")

print("hyprland-process-tag: OK")
