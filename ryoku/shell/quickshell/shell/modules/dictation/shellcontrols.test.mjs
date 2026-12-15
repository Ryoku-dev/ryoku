import assert from "node:assert/strict";
import test from "node:test";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { zoneEdge, usableArea, place, tidy } = require("./shellcontrols.js");

const none = { top: 0, bottom: 0, left: 0, right: 0 };

test("a zone counts only on one edge, alone or with both neighbours", () => {
    assert.equal(zoneEdge({ top: true, left: true, right: true, bottom: false }), "top");
    assert.equal(zoneEdge({ top: false, left: false, right: true, bottom: false }), "right");
    assert.equal(zoneEdge({ top: true, left: true, right: false, bottom: false }), "");
    assert.equal(zoneEdge({ top: true, left: true, right: true, bottom: true }), "");
});

test("a popout under a top bar is placed below it, pinned right", () => {
    const area = usableArea(1280, 800, [{ edge: "top", size: 32 }, { edge: "left", size: 0 }]);
    assert.deepEqual(area, { x: 0, y: 32, w: 1280, h: 768 });
    const at = place({ anchors: { top: true, right: true }, margins: { ...none, top: 8, right: 10 }, w: 300, h: 400 }, area);
    assert.deepEqual(at, { x: 970, y: 40 });
});

test("a window anchored to no edge, or to both, is centred", () => {
    const area = { x: 0, y: 0, w: 1280, h: 800 };
    assert.deepEqual(place({ anchors: {}, margins: none, w: 200, h: 100 }, area), { x: 540, y: 350 });
    assert.deepEqual(place({ anchors: { left: true, right: true, bottom: true }, margins: { ...none, bottom: 6 }, w: 1280, h: 48 }, area),
        { x: 0, y: 746 });
});

test("tidy drops twins, catchers and backdrops, and reads top to bottom", () => {
    const rects = [
        { x: 600, y: 4, w: 30, h: 24 },     // a bar button
        { x: 600, y: 4, w: 30, h: 24 },     // the mouse area filling it
        { x: 10, y: 5, w: 40, h: 22 },      // the bar's first button
        { x: 0, y: 0, w: 1280, h: 800 },    // a click catcher behind a popout
        { x: 900, y: 40, w: 300, h: 200 },  // a popout's backdrop
        { x: 910, y: 50, w: 80, h: 40 },    //   its wifi tile
        { x: 1000, y: 50, w: 80, h: 40 },   //   its bluetooth tile
        { x: 1270, y: 300, w: 40, h: 40 },  // half off the output
        { x: 50, y: 50, w: 2, h: 30 },      // too thin to hit
    ];
    assert.deepEqual(tidy(rects, 1280, 800), [
        [10, 5, 40, 22], [600, 4, 30, 24],
        [910, 50, 80, 40], [1000, 50, 80, 40],
        [1270, 300, 10, 40],
    ]);
});
