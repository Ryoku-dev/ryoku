-- Which tagged windows may tear, whatever turned tearing on before them. A
-- rule that sets immediate for a broad match (the steam-game tag, Game Mode's
-- every-window rule) also reaches the Unreal editor and Parsec, and a torn
-- editor UI or remote desktop looks broken. Each caller registers these after
-- its own broad rule: window_rules.lua with no prefix, game_mode.lua (at load
-- and from the live Game Mode action) with its own, so the names stay unique.
-- Unreal game windows still tear: a process run with -game, and the Play In
-- Editor window, whose title is UE's PlayInEditor_WindowTitleFormat.
local M = {}

M.pie_title = "^.* Preview \\[NetMode: .*$"

function M.apply(prefix)
    prefix = prefix or ""
    for _, tag in ipairs({ "unreal-engine", "parsec" }) do
        hl.window_rule({ name = prefix .. tag .. "-untorn", match = { tag = tag }, immediate = false })
    end
    hl.window_rule({ name = prefix .. "unreal-game", match = { tag = "unreal-game" }, immediate = true })
    hl.window_rule({
        name      = prefix .. "unreal-play-in-editor",
        match     = { tag = "unreal-engine", title = M.pie_title },
        immediate = true,
    })
end

return M
