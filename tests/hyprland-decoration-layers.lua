-- A full-output layer whose motion QML drives needs no_anim, or Hyprland animates
-- the whole surface on top of it (the ryoku-frame comment). Every surface that
-- owns its own motion is listed here, so a new one cannot be forgotten silently,
-- and no two layer rules share a name (a later hl.layer_rule with the same name
-- replaces the earlier one).
local source = "ryoku/hyprland/modules/decoration.lua"
local environment
environment = {
    hl = {
        config = function() end,
        window_rule = function() end,
        layer_rule = function(rule) environment.rules[#environment.rules + 1] = rule end,
    },
    rules = {},
}
setmetatable(environment, { __index = _G })
assert(loadfile(source, "t", environment))()

local motion = {
    "^launcher", "^ryoku-notifications$", "^ryoku-frame$", "^ryoku-bar$", "^ryoku-keys-hint$", "^ryogami-picker$",
    -- Oni Helper draws its pill, composer and answer in one full-output layer and
    -- places each surface at the selection itself; the probe is the pointer sample
    -- it pairs with that layer.
    "^(ryoku-oni-helper|oni-pointer-probe)$",
}
local named = {}
for _, rule in ipairs(environment.rules) do
    assert(rule.name, "a layer rule has no name")
    assert(not named[rule.name], "two layer rules are named " .. rule.name)
    named[rule.name] = rule
end
for _, pattern in ipairs(motion) do
    local found
    for _, rule in ipairs(environment.rules) do
        if rule.no_anim and rule.match and rule.match.namespace == pattern then
            assert(not found, "two no_anim rules match " .. pattern)
            found = rule
        end
    end
    assert(found, "no no_anim layer rule matches " .. pattern)
end

-- The probe must not be animated on its own either: it shares the helper's layer
-- namespace list, so a rule naming only one of the two would let the other pop.
local oni = named["oni-helper-noanim"]
assert(oni and oni.match.namespace:find("ryoku%-oni%-helper") and oni.match.namespace:find("oni%-pointer%-probe"),
    "the Oni Helper layer rule does not cover both surfaces")

print("hyprland-decoration-layers: OK")
