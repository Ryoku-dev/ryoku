import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const source = readFileSync(new URL("./Arrange.js", import.meta.url), "utf8").replace(".pragma library", "");
const A = new Function(source + "; return { bounds, overlaps, align, spread, nearest, resize };")();
const r = (x, y, width, height) => ({ x, y, width, height });

test("align moves each rectangle to the same edge or middle", () => {
    const rects = [r(0, 0, 10, 10), r(30, 5, 20, 10)];
    assert.deepEqual(A.align(rects, "right", A.bounds(rects)).map(s => s.dx), [40, 0]);
    assert.deepEqual(A.align(rects, "middle", r(0, 0, 100, 100)).map(s => s.dy), [45, 40]);
});

test("spread makes the gaps equal and keeps the ends", () => {
    const rects = [r(0, 0, 10, 10), r(90, 0, 10, 10), r(12, 0, 20, 10)];
    assert.deepEqual(A.spread(rects, "across").map(s => s.dx), [0, 0, 28]);
    assert.deepEqual(A.spread(rects.slice(0, 2), "across").map(s => s.dx), [0, 0]);
});

const turned = (angle, flip) => {
    const c = Math.cos(angle), s = Math.sin(angle), f = flip ? -1 : 1;
    return { cx: 100, cy: 100, w: 40, h: 20, a11: c * f, a12: -s, a21: s * f, a22: c };
};
const corner = (p, w, h, dx, dy, sx, sy) => [p.cx + dx + p.a11 * sx * w / 2 + p.a12 * sy * h / 2, p.cy + dy + p.a21 * sx * w / 2 + p.a22 * sy * h / 2];

test("a dragged corner follows the pointer and the far one stays, turned and flipped too", () => {
    for (const p of [turned(0), turned(0.7), turned(2, true)]) {
        const point = { x: 140, y: 133 };
        const n = A.resize(p, 1, 1, point, false, false);
        if (n.w > 2 && n.h > 2)
            corner(p, n.w, n.h, n.dx, n.dy, 1, 1).forEach((v, i) => assert.ok(Math.abs(v - [point.x, point.y][i]) < 1e-6));
        const far = corner(p, n.w, n.h, n.dx, n.dy, -1, -1), was = corner(p, p.w, p.h, 0, 0, -1, -1);
        far.forEach((v, i) => assert.ok(Math.abs(v - was[i]) < 1e-6));
    }
});

test("keeping proportions and one side only", () => {
    const keep = A.resize(turned(0), 1, 1, { x: 160, y: 110 }, true, false);
    assert.equal(keep.w / keep.h, 2);
    const side = A.resize(turned(0), 1, 0, { x: 140, y: 500 }, true, false);
    assert.deepEqual([side.w, side.h, side.dx, side.dy], [60, 20, 10, 0]);
});
