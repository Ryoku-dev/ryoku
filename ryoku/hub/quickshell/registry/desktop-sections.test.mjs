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
