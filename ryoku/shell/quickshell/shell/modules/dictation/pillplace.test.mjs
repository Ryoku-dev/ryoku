import assert from "node:assert/strict";
import test from "node:test";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { underPill, covers } = require("./pillplace.js");

// a 1920 px wide output, a 520 x 100 pill window at scale 1
test("the agent's pointer under the pill makes it step aside", () => {
    assert.equal(underPill({ x: 1070, y: 75 }, 1920, 520, 100, 1), true); // Calc's menu, where it hit Stop
    assert.equal(underPill({ x: 960, y: 150 }, 1920, 520, 100, 1), true);
});

test("a pointer anywhere else leaves the pill for the owner", () => {
    assert.equal(underPill({ x: 300, y: 75 }, 1920, 520, 100, 1), false);
    assert.equal(underPill({ x: 960, y: 400 }, 1920, 520, 100, 1), false);
    assert.equal(underPill(null, 1920, 520, 100, 1), false);
});

test("the pill leaves what the owner is to press", () => {
    assert.equal(covers({ x: 1500, y: 90, box: [1000, 60, 1000, 60] }, 1920, 520, 100, 1), true, "a wide button that starts under it");
    assert.equal(covers({ x: 960, y: 600, box: [900, 580, 120, 40] }, 1920, 520, 100, 1), false);
    assert.equal(covers({ x: 960, y: 75 }, 1920, 520, 100, 1), true, "a point has no box");
    assert.equal(covers(null, 1920, 520, 100, 1), false);
});
