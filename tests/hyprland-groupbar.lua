local files, group = {}, nil
local original = io.open
io.open = function(path)
    local data = files[path:match("[^/]+$")]
    if data then return { read = function() return data end, close = function() end } end
end
hl = {
    get_config = function(key) return key end,
    config = function(options) group = options.group end,
}
local apply = dofile("ryoku/hyprland/modules/groupbar.lua")
apply()
assert(group.groupbar.gradient_rounding == 3)
files["colors.json"] = [[{"surfaceContainer":"#2b2b2b","secondaryContainer":"#2b2b2b",
    "onSecondaryContainer":"#b1b1b1","onSurface":"#f5f5f5","onSurfaceVariant":"#b1b1b1"}]]
for style, radius in pairs({material=8, fluent=4, adwaita=9, lithic=3}) do
    files["shell.json"] = ('{"theme":{"design":"%s","colours":"wallpaper"}}'):format(style)
    apply()
    local bar = group.groupbar
    assert(bar.gradient_rounding == radius)
    assert(bar.gaps_out == 0)
    assert(bar["col.active"] ~= bar["col.inactive"])
    assert(bar["col.locked_active"] == bar["col.active"])
    assert(group["col.border_active"] == "general.col.active_border")
    assert(bar.text_color == "rgb(f5f5f5)")
end
files["shell.json"] = '{"theme":{"design":"material","theme":"fixed"}}'
files["colors.json"] = [[{"surface":"#ffffff","onSurface":"#111111",
    "secondaryContainer":"#ddddff","onSecondaryContainer":"#101020"}]]
apply()
assert(group.groupbar["col.active"] == "rgb(ddddff)")
assert(group.groupbar.text_color == "rgb(101020)")
files["shell.json"] = '{"theme":{"design":"material","contrast":"high","colours":"wallpaper"}}'
apply()
assert(group.groupbar["col.active"] == "rgb(111111)")
assert(group.groupbar.text_color == "rgb(ffffff)")
io.open = original
