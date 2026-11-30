import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";

const ctx = vm.createContext({});
const file = new URL("gallery.js", import.meta.url);
if (fs.existsSync(file)) vm.runInContext(fs.readFileSync(file, "utf8").replace(/^\.pragma .*$/gm, ""), ctx);

test("only explicitly independent subshell bars appear with bar designs", () => {
    const cards = [{ id: "thin", category: "subshells", standaloneBar: true, componentsOnly: true }, { id: "legacy", category: "subshells" }, { id: "modular", category: "subshells", standaloneBar: true }];
    assert.deepEqual(Array.from(ctx.forMode(cards, "bar"), c => c.id), ["thin", "modular"]);
    assert.deepEqual(Array.from(ctx.forMode(cards, "subshells"), c => c.id), ["legacy", "modular"]);
});

test("a mixed launcher is not marked as the complete subshell preset", () => {
    const chosen = picks => kind => kind in picks ? picks[kind] : null;
    assert.equal(ctx.presetMatches({ launcher: "search" }, chosen({ launcher: "other", dock: "ryoku" })), false);
    assert.equal(ctx.presetMatches({ launcher: "search" }, chosen({ launcher: "search", dock: "custom-dock" })), true);
    assert.equal(ctx.presetMatches({ dock: "paper", clipboard: "paper-clip" }, chosen({ dock: "paper", clipboard: "paper-clip" })), true);
    assert.equal(ctx.presetMatches({ clipboard: "paper-clip" }, chosen({ clipboard: "" })), false);
    // a kind never chosen (data kinds) does not break the match
    assert.equal(ctx.presetMatches({ colorscheme: "paper" }, chosen({})), true);
});

test("gallery search matches every word across name, summary and supplied parts", () => {
    const cards = [
        { id: "iris", name: "Shima", summary: "Glass panels", previews: [{ kind: "launcher", name: "Spotlight" }] },
        { id: "python", name: "Python", summary: "Floating desktop" }
    ];
    assert.deepEqual(Array.from(ctx.search(cards, "shima spotlight"), c => c.id), ["iris"]);
    assert.deepEqual(Array.from(ctx.search(cards, "  GLASS   panels  "), c => c.id), ["iris"]);
    assert.deepEqual(Array.from(ctx.search(cards, "glass python")), []);
    assert.equal(ctx.search(cards, "").length, 2);
});

test("no item id is special: retired items are left out by the index and the catalogue", () => {
    const cards = ["nacre", "obi", "sumi", "chroma"].map(id => ({ id, category: "subshells", standaloneBar: true, componentsOnly: true }));
    assert.deepEqual(Array.from(ctx.forMode(cards, "bar"), c => c.id), ["nacre", "obi", "sumi", "chroma"]);
});

test("gallery search reads catalogue tags", () => {
    const cards = [{ id: "paper", name: "Paper", tags: ["minimal", "e-ink"] }, { id: "glass", name: "Glass" }];
    assert.deepEqual(Array.from(ctx.search(cards, "e-ink"), c => c.id), ["paper"]);
});

test("an item's default preset contribution wins over its [shell.preset]", () => {
    const record = { id: "paper", preset: { dock: "old" },
        provides: { preset: [{ id: "paper-default", data: { components: { dock: "paper-dock", clipboard: "paper-clip" } } }] } };
    assert.deepEqual(ctx.presetOf(record), { dock: "paper-dock", clipboard: "paper-clip" });
    assert.deepEqual(ctx.presetOf({ id: "plain", preset: { dock: "old" } }), { dock: "old" });
    assert.equal(JSON.stringify(ctx.presetOf(null)), "{}");
});
