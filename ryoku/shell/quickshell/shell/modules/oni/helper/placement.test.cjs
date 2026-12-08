const test = require('node:test');
const assert = require('node:assert/strict');
const P = require('./placement.js');

const W = 1280, H = 800;

test('the pill sits under the last line, centred on the pointer-up point', () => {
    const at = P.pill({ x: 400, y: 300, rect: { x: 200, y: 280, w: 400, h: 40 } }, 240, 40, W, H, 1);
    assert.deepEqual([at.x, at.y, at.above], [280, 328, false]);
});

test('the pill goes above when there is no room below or the drag went up', () => {
    const low = P.pill({ x: 400, y: 770, rect: { x: 200, y: 750, w: 400, h: 30 } }, 240, 40, W, H, 1);
    assert.equal(low.y, 750 - 8 - 40);
    assert.equal(low.above, true);
    const up = P.pill({ x: 400, y: 300, up: true, rect: { x: 200, y: 280, w: 400, h: 40 } }, 240, 40, W, H, 1);
    assert.equal(up.y, 280 - 8 - 40);
});

test('the pill stays inside the margins', () => {
    const at = P.pill({ x: 5, y: 300 }, 240, 40, W, H, 1);
    assert.equal(at.x, 12);
    const right = P.pill({ x: 1279, y: 300 }, 240, 40, W, H, 1);
    assert.equal(right.x, W - 240 - 12);
});

test('a menu unfolds below, else above, else capped to the roomier side', () => {
    const t = { x: 100, y: 100, width: 32, height: 40 };
    assert.deepEqual(P.menu(t, 90, null, 292, 384, W, H, 1), { x: 90, y: 146, h: 384, edge: "bottom" });
    const low = { x: 100, y: 600, width: 32, height: 40 };
    assert.deepEqual(P.menu(low, 90, null, 292, 384, W, H, 1), { x: 90, y: 600 - 6 - 384, h: 384, edge: "top" });
    const mid = { x: 100, y: 380, width: 32, height: 40 };
    const capped = P.menu(mid, 90, null, 292, 600, W, H, 1);
    assert.equal(capped.edge, "bottom");
    assert.equal(capped.h, H - 12 - (380 + 40 + 6));
});

test('the × menu lines its right edge up with the pill', () => {
    const t = { x: 300, y: 100, width: 32, height: 40 };
    assert.equal(P.menu(t, 100, 340, 300, 212, W, H, 1).x, 40);
});

test('a list opens right of its row, else left', () => {
    const menuBox = { x: 100, y: 100, width: 292, height: 384 };
    assert.equal(P.side({ y: 200 }, menuBox, 248, 300, W, H, 1).edge, "right");
    const far = { x: 900, y: 100, width: 292, height: 384 };
    const left = P.side({ y: 200 }, far, 248, 300, W, H, 1);
    assert.deepEqual([left.edge, left.x], ["left", 900 - 6 - 248]);
});

test('a window keeps its top under the selection, else goes above, else caps its height', () => {
    const anchor = { x: 400, y: 300, rect: { x: 200, y: 280, w: 400, h: 40 } };
    assert.deepEqual(P.grow(280, 328, 460, 400, W, H, anchor, 1, 300), { x: 280, y: 328, h: 400 });
    const lowAnchor = { x: 400, y: 600, rect: { x: 200, y: 580, w: 400, h: 40 } };
    assert.deepEqual(P.grow(280, 628, 460, 400, W, H, lowAnchor, 1, 300), { x: 280, y: 580 - 8 - 400, h: 400 });
    const midAnchor = { x: 400, y: 400, rect: { x: 200, y: 380, w: 400, h: 40 } };
    const capped = P.grow(280, 428, 460, 560, W, H, midAnchor, 1, 300);
    assert.deepEqual(capped, { x: 280, y: 428, h: H - 12 - 428 });
});

test('a window too tall for either side is clamped over the selection', () => {
    const anchor = { x: 400, y: 400, rect: { x: 200, y: 200, w: 400, h: 400 } };
    const at = P.grow(280, 608, 460, 560, W, H, anchor, 1, 300);
    assert.equal(at.h, 560);
    assert.equal(at.y, H - 12 - 560);
});

test('a growing window moves up only when its bottom would cross the margin', () => {
    assert.equal(P.keepInside(300, 400, H, 1), 300);
    assert.equal(P.keepInside(500, 400, H, 1), H - 12 - 400);
});

test('the composer opens centred under the pointer', () => {
    assert.deepEqual(P.atPointer({ x: 640, y: 300 }, 520, 158, W, H, 1), { x: 380, y: 316 });
});

test('the composer over a cut region goes under it, else above it', () => {
    const under = P.atPointer({ x: 400, y: 300, rect: { x: 200, y: 200, w: 400, h: 100 } }, 520, 158, W, H, 1);
    assert.deepEqual(under, { x: 140, y: 308 });
    const low = P.atPointer({ x: 400, y: 760, rect: { x: 200, y: 660, w: 400, h: 100 } }, 520, 158, W, H, 1);
    assert.deepEqual(low, { x: 140, y: 660 - 8 - 158 });
    const tall = P.atPointer({ x: 640, y: 780, rect: { x: 0, y: 20, w: 1280, h: 760 } }, 520, 158, W, H, 1);
    assert.equal(tall.y, H - 12 - 158);
});

test('a dragged window comes back inside the margins', () => {
    assert.deepEqual(P.settle(-50, 790, 460, 400, W, H, 1), { x: 12, y: H - 12 - 400 });
});
