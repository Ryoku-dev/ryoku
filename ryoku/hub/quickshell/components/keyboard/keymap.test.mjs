import fs from "node:fs";
import vm from "node:vm";
import assert from "node:assert/strict";
import test from "node:test";

const source = fs.readFileSync(new URL("./keymap.js", import.meta.url), "utf8").replace(/^\.pragma library\s*$/m, "");
const sandbox = {};
vm.runInNewContext(source + "\nthis.api = { primary, secondary, secondaryVariant, slots, variantString, hasSwitchKey, withSwitchKey, layoutString };", sandbox);
const k = sandbox.api;

const styles = (layouts, variants) => k.variantString(k.slots(layouts, variants));

test("one layout keeps only its own style", () => {
    assert.equal(styles("fr", "azerty"), "azerty");
    assert.equal(styles("fr", ",winkeys"), "");
});

test("each style stands in the slot of its layout", () => {
    assert.equal(styles("fr,ir", "azerty"), "azerty,");
    assert.equal(styles("fr,ir", ",winkeys"), ",winkeys");
    assert.equal(styles("fr,ir", "azerty, winkeys"), "azerty,winkeys");
    assert.equal(styles("fr,ir", ","), "");
    assert.equal(styles("fr,ir,de", ",,nodeadkeys"), ",,nodeadkeys");
});

test("a blank slot takes its style with it", () => {
    const s = k.slots("us,,de", ",x,nodeadkeys");
    assert.equal(k.layoutString(s), "us,de");
    assert.equal(k.variantString(s), ",nodeadkeys");
    assert.equal(k.layoutString(k.slots("", "")), "");
});

test("the second style is read from its slot, never from the first", () => {
    assert.equal(k.secondaryVariant("azerty"), "");
    assert.equal(k.secondaryVariant("azerty,"), "");
    assert.equal(k.secondaryVariant(",winkeys"), "winkeys");
    assert.equal(k.secondaryVariant("azerty, winkeys "), "winkeys");
    assert.equal(k.primary(",winkeys"), "");
});

test("a second layout adds Alt+Shift only when nothing switches layouts yet", () => {
    assert.equal(k.withSwitchKey(""), "grp:alt_shift_toggle");
    assert.equal(k.withSwitchKey("caps:escape"), "caps:escape,grp:alt_shift_toggle");
    assert.equal(k.withSwitchKey("grp:win_space_toggle,caps:escape"), "grp:win_space_toggle,caps:escape");
    // a key the Settings controls do not offer still counts as a switch
    assert.equal(k.withSwitchKey("grp:ctrl_shift_toggle"), "grp:ctrl_shift_toggle");
    assert.equal(k.hasSwitchKey("ctrl:nocaps"), false);
    assert.equal(k.hasSwitchKey(""), false);
});
