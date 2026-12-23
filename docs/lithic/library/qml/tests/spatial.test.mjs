import fs from "node:fs";
import vm from "node:vm";
import assert from "node:assert/strict";
import test from "node:test";

// spatial.js as the QML engine loads it: one scope, no exports
const source = fs.readFileSync(new URL("../Lithic/spatial.js", import.meta.url), "utf8")
    .replace(/^\.pragma library\s*$/m, "");
const names = ["bezier", "curve", "outline", "inset", "morph", "revealed", "openerShown", "bendAt", "drawer",
    "drawerShown", "dropdown", "dropdownShown", "swell", "swellIn", "swellOut", "glideAt", "glideDuration",
    "liquidLook", "wake", "wakeStep", "blade", "bladeAt", "seal", "stillSeal"];
const S = vm.runInNewContext(source + `;({${names.join(",")}})`);

const close = (a, b, eps = 0.02) => Math.abs(a - b) <= eps;

function points(path) {
    const numbers = path.match(/-?\d+(\.\d+)?/g).map(Number);
    const result = [];
    for (let i = 0; i < numbers.length; i += 2)
        result.push([numbers[i], numbers[i + 1]]);
    return result;
}

// whether a point lies on the edge of the cut box
function onCut(point, box, cut) {
    const [x, y] = point;
    const { left, top, right, bottom } = box;
    const onSegment = (ax, ay, bx, by) => {
        const cross = (bx - ax) * (y - ay) - (by - ay) * (x - ax);
        const length = Math.hypot(bx - ax, by - ay);
        const within = x >= Math.min(ax, bx) - 0.02 && x <= Math.max(ax, bx) + 0.02
            && y >= Math.min(ay, by) - 0.02 && y <= Math.max(ay, by) + 0.02;
        return within && Math.abs(cross) / Math.max(length, 1e-9) < 0.02;
    };
    const corners = [[left + cut, top], [right - cut, top], [right, top + cut], [right, bottom - cut],
        [right - cut, bottom], [left + cut, bottom], [left, bottom - cut], [left, top + cut]];
    for (let i = 0; i < corners.length; ++i) {
        const a = corners[i], b = corners[(i + 1) % corners.length];
        if (onSegment(a[0], a[1], b[0], b[1]))
            return true;
    }
    return false;
}

test("easing matches CSS cubic-bezier", () => {
    const ease = S.bezier(0.25, 0.1, 0.25, 1);
    assert.ok(close(ease(0.5), 0.8024, 0.001));
    const chisel = S.curve([0.2, 0, 0, 1]);
    assert.equal(chisel(0), 0);
    assert.equal(chisel(1), 1);
    let last = 0;
    for (let t = 0.05; t <= 1; t += 0.05) {
        assert.ok(chisel(t) >= last);
        last = chisel(t);
    }
});

test("an outline at rest is exactly the plain cut", () => {
    const box = { left: 10, top: 20, right: 210, bottom: 68 };
    for (const point of points(S.outline(box, 8, 0, 0, false)))
        assert.ok(onCut(point, box, 8), `off the cut: ${point}`);
});

test("a bowed outline swells each edge out by its bow", () => {
    const box = { left: 0, top: 0, right: 200, bottom: 100 };
    const all = points(S.outline(box, 8, 10, 1, false));
    assert.ok(all.some(([x, y]) => close(x, 100) && close(y, -10)), "top crest");
    assert.ok(all.some(([x, y]) => close(x, 210) && close(y, 50)), "right crest");
    assert.ok(all.some(([x, y]) => close(x, 100) && close(y, 110)), "bottom crest");
    assert.ok(all.some(([x, y]) => close(x, -10) && close(y, 50)), "left crest");
});

test("a pill's ends never bow", () => {
    const box = { left: 0, top: 0, right: 120, bottom: 32 };
    const all = points(S.outline(box, 16, 6, 0, true));
    assert.ok(all.every(([x]) => x <= 120.01 && x >= -0.01), "no nub past the ends");
});

test("the anchored morph starts on the opener and ends as the card", () => {
    const opener = { left: 40, top: 600, right: 140, bottom: 632, cut: 8 };
    const card = { left: 380, top: 200, right: 900, bottom: 480, cut: 8 };
    const start = S.morph(opener, card, 0, 19);
    const end = S.morph(opener, card, 1, 19);
    assert.deepEqual([start.left, start.top, start.right, start.bottom, start.cut, start.bow], [40, 600, 140, 632, 8, 0]);
    assert.deepEqual([end.left, end.top, end.right, end.bottom, end.cut, end.bow], [380, 200, 900, 480, 8, 0]);
    const middle = S.morph(opener, card, 0.5, 19);
    assert.ok(close(middle.bow, 19) && close(middle.soften, 1));
    assert.ok(middle.cut < 8, "the cut shortens as the face swells");
});

test("the card's parts show in order and the opener's label wipes away first", () => {
    assert.equal(S.revealed(0.5, 0.53), 0);
    assert.equal(S.revealed(0.8, 0.53), 1);
    assert.ok(S.revealed(0.6, 0.53) > S.revealed(0.6, 0.63));
    assert.equal(S.openerShown(0), 1);
    assert.equal(S.openerShown(0.25), 0);
});

test("a docked drawer rests on its cut, square against the frame", () => {
    const all = points(S.drawer(300, 600, 1, 1, 8, 60, "right"));
    assert.ok(all.some(([x, y]) => x === 300 && y === 0) && all.some(([x, y]) => x === 300 && y === 600));
    assert.ok(all.some(([x, y]) => close(x, 8) && y === 0), "a cut corner facing the work");
    assert.ok(all.every(([x]) => x >= -0.01), "no bow at rest");
    const left = points(S.drawer(300, 600, 1, 1, 8, 60, "left"));
    assert.ok(left.some(([x, y]) => x === 0 && y === 0), "docked left mirrors it");
});

test("a drawer swells out as it opens and curls in as it shuts", () => {
    const opening = S.drawerShown(300, 0.5, 1, 60);
    const shutting = S.drawerShown(300, 0.5, -1, 60);
    assert.ok(close(opening, 150), "content shows up to the leading edge");
    assert.ok(shutting < opening, "the inward curl hides the content first");
    assert.ok(S.bendAt(0.1, 1, -1) > -1 && S.bendAt(0.3, 1, -1) === -1, "a reversed move turns its bow over");
});

test("a dropdown opens on its cut and keeps its trigger edge still", () => {
    const box = { left: 0, top: 0, right: 240, bottom: 200 };
    for (const point of points(S.dropdown(240, 200, 1, 1, 8, 29, "bottom")))
        assert.ok(onCut(point, box, 8), `off the cut: ${point}`);
    const half = points(S.dropdown(240, 200, 0.5, 1, 8, 29, "bottom"));
    assert.ok(half.every(([, y]) => y >= -0.01), "nothing above the trigger edge");
    assert.ok(S.dropdownShown(200, 0.5, -1, 29) < S.dropdownShown(200, 0.5, 1, 29), "shutting curls back first");
    const up = points(S.dropdown(240, 200, 0.5, 1, 8, 29, "top"));
    assert.ok(up.every(([, y]) => y <= 200.01), "above the trigger it unfurls upward");
});

test("a placard swells in from its foot and settles in place", () => {
    const first = S.swellIn(0, 8, 2);
    const last = S.swellIn(1, 8, 2);
    assert.deepEqual([first.hidden, first.rise], [1, 8]);
    assert.ok(close(last.hidden, 0) && close(last.rise, 0) && close(last.bow, 0));
    assert.ok(close(S.swellIn(0.45, 8, 2).bow, 1), "the swell peaks before it lands");
    assert.ok(S.swellIn(0.72, 8, 2).rise < 0, "it rises past its place once");
    const shut = S.swellOut(0.5, 8);
    assert.ok(shut.bow < 0, "it curls back in on the way down");
    const box = { left: 0, top: 0, right: 400, bottom: 48 };
    for (const point of points(S.swell(400, 48, 8, 0, 0)))
        assert.ok(onCut(point, box, 8), `off the cut: ${point}`);
});

test("a glide pulls the front loose, then the tail catches up and compresses once", () => {
    const from = { start: 0, end: 30, cross: 1, liquid: 0 };
    const to = { start: 120, end: 150 };
    const begin = S.glideAt(from, to, 0);
    assert.deepEqual([begin.start, begin.end], [0, 30]);
    const pulled = S.glideAt(from, to, 0.28);
    assert.ok(pulled.end > 60 && close(pulled.start, 2), "the front leads, the tail holds");
    const squeezed = S.glideAt(from, to, 0.84);
    assert.ok(close(squeezed.end, 150) && close(squeezed.start, 125), "the tail overshoots once");
    const end = S.glideAt(from, to, 1);
    assert.deepEqual([end.start, end.end, end.cross, end.liquid], [120, 150, 1, 0]);
    // a new choice mid-glide starts from what is painted
    const painted = S.glideAt(from, to, 0.4);
    const again = S.glideAt(painted, { start: 0, end: 30 }, 0);
    assert.ok(close(again.start, painted.start) && close(again.end, painted.end));
    assert.equal(S.glideDuration(40, 320, 420), 348);
    assert.equal(S.glideDuration(400, 320, 420), 420);
});

test("the liquid look draws in and softens, and is the plain mark at rest", () => {
    const rest = S.liquidLook(0, 220, 8, 10, 2);
    assert.deepEqual([rest.inset, rest.cut, rest.bow, rest.soften], [0, 8, 0, 0]);
    const full = S.liquidLook(1, 220, 8, 10, 2);
    assert.deepEqual([full.inset, full.cut, full.bow, full.soften], [10, 4, 2, 1]);
    assert.ok(S.liquidLook(1, 28, 8, 10, 2).inset < 4, "a short cross keeps its body");
});

test("the wake swells behind the value and settles alike at any refresh rate", () => {
    assert.ok(!/C/.test(S.wake(200, 32, 6, 0.5, 0, 1, 120, 7)), "a still track is straight");
    const moving = points(S.wake(200, 32, 6, 0.5, 1, 1, 120, 7));
    assert.ok(moving.some(([, y]) => close(y, 13 - 7)), "the crest stands above the track");
    function settle(hz) {
        let state = { x: 0, energy: 1 };
        const dt = 1000 / hz;
        for (let time = 0; time < 300; time += dt)
            state = S.wakeStep(state, 1, dt, 75, 155);
        return state;
    }
    const slow = settle(60), fast = settle(165);
    assert.ok(close(slow.x, fast.x, 0.03) && close(slow.energy, fast.energy, 0.03));
    let state = { x: 0, energy: 1 };
    for (let i = 0; i < 400 && !state.resting; ++i)
        state = S.wakeStep(state, 0.7, 16, 75, 155);
    assert.ok(state.resting && state.x === 0.7 && state.energy === 0, "it comes to rest");
});

test("a progress blade never passes its value and rests flat", () => {
    let last = 0;
    for (let t = 0; t <= 1.0001; t += 0.05) {
        const step = S.bladeAt(0.25, 0.5, t);
        assert.ok(step.value >= last - 1e-9 && step.value <= 0.5 + 1e-9);
        last = step.value;
    }
    assert.ok(close(S.bladeAt(0.25, 0.5, 1).flex, 0));
    const all = points(S.blade(120, 20, 0));
    assert.ok(all.every(([x, y]) => x >= 0 && x <= 120 && y >= 0 && y <= 20));
});

test("the waiting seal loops without a seam and its lobe stays inside it", () => {
    assert.equal(S.seal(0, 40).outline, S.seal(1, 40).outline);
    for (const t of [0, 0.2, 0.36, 0.5, 0.7, 0.9]) {
        const shape = S.seal(t, 40);
        assert.ok(shape.lobe.length > 0);
        assert.ok(points(shape.lobe).every(([x, y]) => x >= -0.05 && x <= 40.05 && y >= -0.05 && y <= 40.05));
    }
    assert.equal(S.stillSeal(40).turn, 0);
});

test("the web draws the same outlines", async () => {
    const W = await import(new URL("../../web/spatial.js", import.meta.url));
    const box = { left: 3, top: 5, right: 203, bottom: 53 };
    const cases = [["outline", box, 5, 0, 0], ["outline", box, { tl: 5, tr: 2, br: 0, bl: 8 }, { top: 4, left: -3 }, 0.4],
        ["outline", box, 24, 6, 1], ["outline", box, 12, 3, 0.5, true]];
    for (const r of [0, 0.3, 0.8, 1])
        for (const b of [-1, 0, 1])
            cases.push(["drawer", 360, 600, r, b, 14, 26, "right"], ["drawer", 360, 600, r, b, 14, 26, "left"],
                ["dropdown", 240, 180, r, b, 8, 12, "top"], ["dropdown", 240, 180, r, b, 8, 12, "bottom"]);
    for (const hidden of [0, 0.4, 0.9])
        for (const bow of [-0.4, 0, 0.6])
            cases.push(["swell", 360, 48, 6, hidden, bow]);
    for (const [name, ...args] of cases)
        assert.equal(W[name](...args), S[name](...args), `${name}(${JSON.stringify(args)})`);
});
