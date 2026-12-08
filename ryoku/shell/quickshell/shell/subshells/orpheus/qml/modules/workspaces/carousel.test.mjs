import assert from "node:assert/strict";
import { createRequire } from "node:module";
import test from "node:test";

const require = createRequire(import.meta.url);
const { fitSlots, carouselOn, middleSlots, chase, slotOrigin } = require("./carousel.js");

test("three marks is the smallest window, and a strip that fits does not scroll", () => {
    assert.equal(fitSlots(240, 41), 5);
    assert.equal(fitSlots(80, 41), 3);
    assert.equal(carouselOn(true, 11, 240, 41), true);
    assert.equal(carouselOn(true, 5, 240, 41), false);
    assert.equal(carouselOn(false, 11, 240, 41), false);
    assert.equal(carouselOn(true, 11, 0, 41), false);
    assert.equal(middleSlots(true, 11, 240, 41), 3);
});

test("the window shows 3 4 5 between the ends, then chases to the edge that was crossed", () => {
    // Workspaces 1..11. Index 4 is workspace 5. Three middle slots.
    const slots = 3;
    const count = 11;
    const aroundFive = chase(0, 4, count, slots);
    assert.equal(aroundFive, 1);

    const toSix = chase(aroundFive, 5, count, slots);
    assert.equal(toSix, 2);

    const toTwo = chase(aroundFive, 1, count, slots);
    assert.equal(toTwo, 0);

    assert.equal(chase(aroundFive, 3, count, slots), aroundFive);
    // Workspace 1 and workspace 11 pull the window to that end.
    assert.equal(chase(aroundFive, 0, count, slots), 0);
    assert.equal(chase(aroundFive, 10, count, slots), 6);
    // A direct jump puts the target on the near edge of the window.
    assert.equal(chase(aroundFive, 8, count, slots), 5);
    assert.equal(chase(6, 3, count, slots), 2);
});

test("the fixed ends keep their places while a chased middle slides into the edge slot", () => {
    const pitch = 10;
    const slots = 3;
    assert.equal(slotOrigin(0, 11, 1, pitch, true, slots), 0);
    assert.equal(slotOrigin(10, 11, 1, pitch, true, slots), 40);
    assert.equal(slotOrigin(4, 11, 1, pitch, true, slots), 30);
    assert.equal(slotOrigin(5, 11, 2, pitch, true, slots), 30);
    assert.equal(slotOrigin(1, 11, 0, pitch, true, slots), 10);
    // endPad opens the inner side of each fixed end without moving the ends apart
    // from the strip edges.
    const pad = 4;
    assert.equal(slotOrigin(0, 11, 0, pitch, true, slots, pad), 0);
    assert.equal(slotOrigin(1, 11, 0, pitch, true, slots, pad), 14);
    assert.equal(slotOrigin(10, 11, 0, pitch, true, slots, pad), 10 + pad + slots * pitch + pad);
});
