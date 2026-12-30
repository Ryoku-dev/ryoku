import assert from "node:assert/strict";
import test from "node:test";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const {
    MAX_NODES, MAX_LINES, MAX_METEORS, SIGNS,
    shootingTarget, skyVeil, shouldAnimate, placeSign, randomChain
} = require("./stars.js");

test("shootingTarget scales exponentially from 0 to 5", () => {
    assert.equal(shootingTarget(0), 0);
    assert.equal(shootingTarget(1), MAX_METEORS);
    assert.equal(shootingTarget(-0.5), 0);
    assert.equal(shootingTarget(2), MAX_METEORS);
    let prev = 0;
    for (let r = 0; r <= 10; r++) {
        const cur = shootingTarget(r / 10);
        assert.ok(cur >= prev, "monotonic at " + (r / 10));
        prev = cur;
    }
    assert.ok(shootingTarget(0.5) < 3, "curve stays gentle in the lower half");
});

test("every sign fits shader uniform limits with valid line indices", () => {
    assert.equal(SIGNS.length, 13);
    for (const sign of SIGNS) {
        assert.ok(sign.nodes.length >= 3 && sign.nodes.length <= MAX_NODES,
            sign.name + " node count out of bounds");
        assert.ok(sign.lines.length >= 2 && sign.lines.length <= MAX_LINES,
            sign.name + " line count out of bounds");
        for (const [a, b] of sign.lines) {
            assert.ok(a >= 0 && a < sign.nodes.length, sign.name + " bad line start");
            assert.ok(b >= 0 && b < sign.nodes.length, sign.name + " bad line end");
        }
    }
});

test("placeSign stays inside [0.02, 0.98] across landscape, portrait and square", () => {
    const viewports = [[1920, 1080], [1080, 1920], [3840, 2160], [600, 600]];
    for (const [w, h] of viewports) {
        for (const sign of SIGNS) {
            for (const [rx, ry] of [[0, 0], [0.5, 0.5], [1, 1]]) {
                const placed = placeSign(sign, w, h, rx, ry);
                for (const n of placed.nodes) {
                    assert.ok(n.x >= 0.02 && n.x <= 0.98, sign.name + " x out of bounds");
                    assert.ok(n.y >= 0.02 && n.y <= 0.98, sign.name + " y out of bounds");
                }
                assert.ok(placed.box.minX <= placed.box.maxX);
                assert.ok(placed.box.minY <= placed.box.maxY);
            }
        }
    }
});

test("shouldAnimate rests on silence and stops when dark, frozen, or reduced", () => {
    // Playing music runs.
    assert.equal(shouldAnimate(true, true, false, false, false, false, true, false), true);
    // Stage preview demo runs even when silent/frozen.
    assert.equal(shouldAnimate(true, true, false, true, false, true, false, false), true);
    // Silence with no transients rests (stops timer).
    assert.equal(shouldAnimate(true, true, false, false, false, false, false, false), false);
    // Silence with active fade-out keeps ticking briefly to finish fade.
    assert.equal(shouldAnimate(true, true, false, false, false, false, false, true), true);
    // Dark (locked/displays off) stops immediately even with music or demo.
    assert.equal(shouldAnimate(true, true, true, false, false, false, true, true), false);
    assert.equal(shouldAnimate(true, true, true, false, false, true, true, true), false);
    // Frozen (idle/saver/gaming) stops immediately when not demoing.
    assert.equal(shouldAnimate(true, true, false, true, false, false, true, true), false);
    // Reduce motion stops immediately.
    assert.equal(shouldAnimate(true, true, false, false, true, true, true, true), false);
    // Hidden or inactive stops immediately.
    assert.equal(shouldAnimate(false, true, false, false, false, false, true, false), false);
    assert.equal(shouldAnimate(true, false, false, false, false, false, true, false), false);
});

test("skyVeil scales stars and constellations together", () => {
    assert.equal(skyVeil(0, 0), 0);
    assert.equal(skyVeil(1, 0), 0);
    assert.ok(skyVeil(0, 1) > 0 && skyVeil(0, 1) < skyVeil(1, 1));
    assert.ok(Math.abs(skyVeil(1, 2) - 2 * skyVeil(1, 1)) < 1e-9);
});

test("randomChain builds a bounded connected chain", () => {
    let seed = 0.4317;
    const rng = () => {
        seed = (seed * 16807.0) % 2147483647.0;
        return seed / 2147483647.0;
    };
    const chain = randomChain(4, rng);
    assert.equal(chain.nodes.length, 4);
    assert.equal(chain.lines.length, 3);
    for (const n of chain.nodes) {
        assert.ok(n.x >= 0.05 && n.x <= 0.95);
        assert.ok(n.y >= 0.05 && n.y <= 0.95);
    }
});
