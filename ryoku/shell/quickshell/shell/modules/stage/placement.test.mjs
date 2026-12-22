import assert from "node:assert/strict";
import test from "node:test";
import { readFileSync } from "node:fs";

// The shell's libraries are QML .pragma files, so read the function out.
const source = readFileSync(new URL("./placement.js", import.meta.url), "utf8").replace(".pragma library", "");
const freeSpot = new Function(source + "\nreturn freeSpot;")();

const screen = { width: 1920, height: 1080 };
const overlaps = (a, b) => a.x < b.x + b.width && a.x + a.width > b.x && a.y < b.y + b.height && a.y + a.height > b.y;

test("a clear widget stays where it is", () => {
    assert.equal(freeSpot({ x: 64, y: 64, width: 300, height: 200 }, [{ x: 900, y: 500, width: 200, height: 200 }], screen, 48, 24), null);
});

test("a covered widget moves to the nearest clear spot on the screen", () => {
    const clock = { x: 64, y: 64, width: 300, height: 200 };
    const others = [clock, { x: 64, y: 300, width: 300, height: 200 }];
    const spot = freeSpot({ ...clock }, others, screen, 48, 24);
    const box = { ...spot, width: 300, height: 200 };
    assert.ok(others.every(other => !overlaps(box, other)));
    assert.ok(spot.x >= 48 && spot.y >= 48 && spot.x + 300 <= 1872 && spot.y + 200 <= 1032);
    assert.ok(spot.x - clock.x < 360, "the nearest side, not the far corner");
});

test("a full desktop leaves the widget alone", () => {
    assert.equal(freeSpot({ x: 64, y: 64, width: 300, height: 200 }, [{ x: 0, y: 0, width: 1920, height: 1080 }], screen, 48, 24), null);
});
