import assert from "node:assert/strict";
import test from "node:test";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { glyphs, layout } = require("./handwriting.js");
const still = () => 0.5;

test("every printable ASCII character has a glyph", () => {
    assert.equal(glyphs.length, 95);
    assert.deepEqual(glyphs[0][1], []);
});

test("a cap sits between the top and the cap height", () => {
    const { strokes } = layout("H", 26, 0, still);
    const ys = strokes.flat().map(p => p[1]);
    assert.ok(Math.abs(Math.min(...ys)) < 0.01);
    assert.ok(Math.abs(Math.max(...ys) - 26) < 0.01);
});

test("words wrap at the width and never split", () => {
    const one = layout("hello there", 26, 0, still).strokes.flat();
    assert.ok(Math.max(...one.map(p => p[1])) < 40);
    const two = layout("hello there", 26, 90, still).strokes.flat();
    assert.ok(Math.max(...two.map(p => p[1])) > 40);
    assert.ok(Math.max(...two.map(p => p[0])) < 90 + 26);
});

test("an unknown character is a space, and the length counts only ink", () => {
    const a = layout("aéb", 26, 0, still), b = layout("a b", 26, 0, still);
    assert.deepEqual(a, b);
    assert.ok(a.length > 0);
});

// The owner found joined cursive hard to read: letters are print, each one
// standing apart instead of running into the next.
test("letters are print, not joined script", () => {
    for (const c of "abcdefghijklmnopqrstuvwxyz") {
        const [advance, strokes] = glyphs[c.charCodeAt(0) - 32];
        const xs = strokes.flat().filter((_, i) => i % 2 === 0);
        assert.ok(Math.min(...xs) > 1 || Math.max(...xs) < advance - 1, `${c} runs edge to edge`);
    }
});
