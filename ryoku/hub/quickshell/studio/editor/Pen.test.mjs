import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const source = readFileSync(new URL("./Pen.js", import.meta.url), "utf8").replace(".pragma library", "");
const Pen = new Function(source + "; return { scaled, simplify, layerFrom };")();

test("path data scales by command", () => {
    assert.equal(Pen.scaled("M0 0L1000 500Z", 200, 100), "M0 0L200 50Z");
    assert.equal(Pen.scaled("M100,100h200v-200", 500, 1000), "M50 100h100v-200");
    assert.equal(Pen.scaled("A500 500 0 01-5 10", 100, 200), "A50 100 0 0 1 -0.5 2");
    assert.equal(Pen.scaled("M.5.5", 2000, 2000), "M1 1");
    assert.equal(Pen.scaled("", 10, 10), "");
});

test("a drawn line keeps its corners and drops the rest", () => {
    const line = [{ x: 0, y: 0 }, { x: 5, y: 0.1 }, { x: 10, y: 0 }, { x: 10, y: 10 }];
    assert.deepEqual(Pen.simplify(line, 1), [line[0], line[2], line[3]]);
});

test("points become a layer that covers them", () => {
    const l = Pen.layerFrom([{ x: 10, y: 20 }, { x: 60, y: 20 }, { x: 60, y: 70 }], { width: 100, height: 100 }, true, false);
    assert.deepEqual([l.x, l.y, l.w, l.h], [0.35, 0.45, 0.5, 0.5]);
    assert.equal(l.path, "M0 0L1000 0L1000 1000L0 0Z");
    const curve = Pen.layerFrom([{ x: 0, y: 0 }, { x: 50, y: 0 }], { width: 100, height: 100 }, false, true);
    assert.match(curve.path, /^M0 0C/);
    // what it makes is what the backend takes
    assert.match(curve.path, /^[Mm][MmLlHhVvCcSsQqTtAaZz0-9eE .,+-]*$/);
});
