import assert from "node:assert/strict";
import test from "node:test";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { cardPlace } = require("./cardplace.js");

test("the card opens under the field, its plate lined up with it", () => {
    assert.deepEqual(cardPlace({ x: 400, y: 300, h: 30 }, 1280, 800, 344, 136, 8, 6), { left: 392, top: 328 });
});

test("a field near the right edge keeps the card on the output", () => {
    assert.deepEqual(cardPlace({ x: 1200, y: 100, h: 30 }, 1280, 800, 344, 136, 8, 6).left, 936);
});

test("a field near the bottom puts the card over it", () => {
    assert.deepEqual(cardPlace({ x: 400, y: 740, h: 30 }, 1280, 800, 344, 136, 8, 6), { left: 392, top: 606 });
});
