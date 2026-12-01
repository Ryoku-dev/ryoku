import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";
import vm from "node:vm";

const code = fs.readFileSync(new URL("WidgetKeys.js", import.meta.url), "utf8").replace(/^\.pragma .*$/gm, "");
const keys = {};
vm.runInNewContext(code + "\nkeys.rosterDefaults = rosterDefaults; keys.fallback = fallback;", { keys });

const sets = [
    { id: "e4pc-widgets", roster: [
        { id: "viz", prefix: "e4pcViz", style: "original" },
        { id: "clock", prefix: "e4pcClock", style: "ryoku" },
        { id: "notes", prefix: "e4pcNotes" },
        { id: "odd", prefix: "e4pcOdd", style: "fancy" },
    ] },
];

test("a record's style is what an unset <prefix>Style reads", () => {
    const defaults = keys.rosterDefaults(sets);
    // Original is stored as the set id, as the widget menu and inspector write it.
    assert.equal(keys.fallback("e4pcVizStyle", defaults), "e4pc-widgets");
    assert.equal(keys.fallback("e4pcClockStyle", defaults), "ryoku");
});

test("a record without a known style falls back to ryoku", () => {
    const defaults = keys.rosterDefaults(sets);
    assert.equal(keys.fallback("e4pcNotesStyle", defaults), "ryoku");
    assert.equal(keys.fallback("e4pcOddStyle", defaults), "ryoku");
    assert.equal(keys.fallback("e4pcVizStyle"), "ryoku");
});

test("other suffixes keep the suffix table", () => {
    const defaults = keys.rosterDefaults(sets);
    assert.equal(keys.fallback("e4pcVizBg", defaults), "card");
    assert.equal(keys.fallback("e4pcVizEnabled", defaults), false);
});
