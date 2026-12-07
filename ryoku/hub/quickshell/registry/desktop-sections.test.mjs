import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";

const registry = vm.createContext({});
vm.runInContext(fs.readFileSync(new URL("registry.js", import.meta.url), "utf8").replace(/^\.pragma .*$/gm, ""), registry);

test("appearance contains the three independent design pages", () => {
    const pages = registry.categories.find(c => c.id === "appearance").pages;
    for (const id of ["dock", "bar", "launcher"]) {
        assert.ok(pages.includes(id), id);
        assert.equal(registry.pages[id].category, "appearance");
    }
});

test("desktop exposes a real subshell page and every page occurs once", () => {
    assert.equal(registry.resolve("subshells"), "subshells");
    assert.ok(registry.categories.find(c => c.id === "desktop").pages.includes("subshells"));
    const ids = registry.categories.flatMap(c => Array.from(c.pages));
    assert.equal(ids.length, new Set(ids).size);
    for (const id of ids) assert.ok(registry.pages[id], id);
});

test("Oni System is a native Desktop settings page", () => {
    const desktop = registry.categories.find(c => c.id === "desktop");
    assert.ok(desktop.pages.includes("oni-system"));
    assert.equal(registry.page("oni-system").file, "OniSystem");
    assert.equal(registry.page("oni-system").category, "desktop");
    assert.equal(registry.gloss("oni-system"), "鬼");
    assert.equal(registry.page("oni-system").glyph, "face");
});

test("the Oni page is found by what moved into the Ryoni app", () => {
    const words = Array.from(registry.page("oni-system").keywords);
    for (const word of ["oni", "gate", "kura", "keys", "variables", "logins", "harness"])
        assert.ok(words.includes(word), word);
});

const oni = vm.createContext({});
vm.runInContext(fs.readFileSync(new URL("../schema/oni-system.js", import.meta.url), "utf8").replace(/^\.pragma .*$/gm, ""), oni);

test("the Oni page keeps the switch and the way into Ryoni's Oni area, and nothing that moved there", () => {
    assert.deepEqual(Array.from(oni.rows, r => r.id), ["oni-on", "open-oni"]);
    for (const row of oni.rows)
        assert.ok(oni.sections.some(s => s.id === row.section), row.id);

    const power = oni.rows[0];
    assert.equal(power.control, "toggle");
    assert.deepEqual({ ...power.bind }, { store: "settings", key: "oni.on", fallback: false });
    assert.equal(power["default"], false);

    // the app opens with Oni off too, so the row carries no condition
    const open = oni.rows[1];
    assert.equal(open.control, "handoff");
    assert.deepEqual(Array.from(open.command), ["ryoni", "app", "overview"]);
    assert.equal(open.label, "Open Ryoni");
    for (const gate of ["when", "needs", "bind"])
        assert.equal(open[gate], undefined, gate);
});

test("the new pages carry their header gloss and navigation mark", () => {
    for (const id of ["dock", "subshells"]) {
        assert.ok(registry.gloss(id), id + " gloss");
        assert.notEqual(registry.page(id).glyph, "article", id + " glyph");
    }
});

test("a component kind lands on the page it names, or on Desktop parts", () => {
    assert.equal(registry.kindPage({ id: "clipboard", hubPage: "clipboard" }), "clipboard");
    assert.equal(registry.kindPage({ id: "overview", hubPage: "" }), "parts");
    assert.equal(registry.kindPage({ id: "future", hubPage: "no-such-page" }), "parts");
    // a hand-off page draws nothing in the Hub
    assert.equal(registry.kindPage({ id: "picker", hubPage: "wallpaper-colours" }), "parts");
    for (const id of ["parts", "subshell-settings"])
        assert.equal(registry.pages[id].category, "desktop", id);
});
