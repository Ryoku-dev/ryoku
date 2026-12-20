import fs from "node:fs";
import vm from "node:vm";
import assert from "node:assert/strict";
import test from "node:test";

function read(name) {
    const context = {};
    const src = fs.readFileSync(new URL("./" + name + ".js", import.meta.url), "utf8");
    vm.runInNewContext(src.replace(/^\.pragma library\s*/, ""), context);
    return context;
}

const morph = read("Morph"), motion = read("Motion"), studio = read("Studio");
const square = [{x: 0, y: 0}, {x: 1000, y: 0}, {x: 1000, y: 1000}, {x: 0, y: 1000}];

test("a different origin or winding does not fold a closed contour", () => {
    const swapped = [square[1], square[0], square[3], square[2]];
    const pair = morph.pair(square, swapped, true);
    assert.equal(morph.frame(pair, .5, 100, 200), "M0 0L100 0L100 200L0 200Z");
    assert.equal(morph.single("M0 0L1 1ZM1 1L0 0Z"), false);
    assert.equal(morph.single("m0 0l1 1z "), true);
});

test("open strokes preserve endpoints and interpolate their interiors", () => {
    const p = morph.sample({pointAtPercent: t => ({x: t * 1000, y: 50})}, false);
    assert.equal(p[0].x, 0);
    assert.equal(p.at(-1).x, 1000);
    const pair = morph.pair(square.slice(0, 2), [square[2], square[3]], false);
    assert.equal(morph.frame(pair, 0, 600, 200), "M0 0L600 0");
    assert.equal(morph.frame(pair, .5, 600, 200), "M0 100L600 100");
    assert.equal(morph.frame(pair, 1, 600, 200), "M0 200L600 200");
});

test("morph runs on the project clock, bakes as motion and never overshoots", () => {
    const l = studio.clampLayer({kind: "path", plane: "art1", path: "M0 0L0 500", pathTo: "M0 0L100 100",
        motion: [{preset: "morph", amount: 2, speed: 2, phase: 0}]});
    assert.equal(l.motion[0].amount, 1);
    assert.equal(studio.planeAnimated({layers: [l]}, l.plane), true);
    assert.equal(motion.at(l, 0, 4).morph, 0);
    assert.equal(motion.at(l, 1, 4).morph, 1);
    assert.equal(motion.at(l, 4, 4).morph, 0);
    assert.equal(studio.clampLayer({...l, kind: "text"}).motion.length, 0);
});
