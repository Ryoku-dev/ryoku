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
    assert.equal(ctx.presetMatches({ launcher: "search" }, "other", "ryoku"), false);
    assert.equal(ctx.presetMatches({ launcher: "search" }, "search", "custom-dock"), true);
    assert.equal(ctx.presetMatches({ dock: "paper" }, "anything", "paper"), true);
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

test("retired bars are excluded even from an older installed index", () => {
    const cards = ["nacre", "obi", "sumi", "chroma"].map(id => ({ id, category: "subshells", standaloneBar: true, componentsOnly: true }));
    assert.deepEqual(Array.from(ctx.forMode(cards, "bar"), c => c.id), ["chroma"]);
});
