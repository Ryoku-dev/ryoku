-- A Steam-launched editor or remote desktop also matches the game rules.
-- Keep tearing limited to actual game windows, including Play In Editor.
local M = {}

M.pie_title = "^.* Preview \\[NetMode: .*$"

function M.apply()
    for _, tag in ipairs({ "unreal-engine", "parsec" }) do
        hl.window_rule({ name = tag .. "-untorn", match = { tag = tag }, immediate = false })
    end
    hl.window_rule({ name = "unreal-game", match = { tag = "unreal-game" }, immediate = true })
    hl.window_rule({
        name      = "unreal-play-in-editor",
        match     = { tag = "unreal-engine", title = M.pie_title },
        immediate = true,
    })
end

return M
