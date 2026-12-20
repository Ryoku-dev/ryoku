import fs from "node:fs";
import vm from "node:vm";
import assert from "node:assert/strict";
import test from "node:test";

const source = fs
    .readFileSync(new URL("./Motion.js", import.meta.url), "utf8")
    .replace(/^\.pragma library\s*/, "");
const context = {};
vm.createContext(context);
vm.runInContext(source, context);
const { at, presets, animated, assetFrame } = context;

const layer = (...motion) => ({ motion });
const close = (a, b, msg) => {
    for (const k of Object.keys(a))
        assert.ok(Math.abs(a[k] - b[k]) < 1e-9, `${msg}: ${k} ${a[k]} vs ${b[k]}`);
};

test("every preset loops seamlessly at every whole speed", () => {
    for (const loop of [1, 29 / 12, 2.5, 6]) {
        for (const { id } of presets) {
            for (let speed = 1; speed <= 4; speed++) {
                for (const phase of [0, 0.25, 0.7]) {
                    const l = layer({ preset: id, amount: 1, speed, phase });
                    assert.deepEqual({ ...at(l, loop, loop) }, { ...at(l, 0, loop) }, `${id} speed ${speed} loop ${loop}`);
                    close(at(l, 2 * loop + 0.13, loop), at(l, 0.13, loop), `${id} second loop`);
                }
            }
        }
    }
});

test("a layer without motion stays at rest", () => {
    assert.deepEqual({ ...at({ motion: [] }, 1.3, 2.4) }, { dx: 0, dy: 0, rotation: 0, scale: 1, skewX: 0, opacity: 1 });
    assert.deepEqual({ ...at({}, 0.5, 2.4) }, { dx: 0, dy: 0, rotation: 0, scale: 1, skewX: 0, opacity: 1 });
});

test("spin turns 360 degrees per cycle, amount in whole turns", () => {
    assert.ok(Math.abs(at(layer({ preset: "spin", amount: 1, speed: 1 }), 0.6, 2.4).rotation - 90) < 1e-9);
    assert.ok(Math.abs(at(layer({ preset: "spin", amount: 1, speed: 2 }), 0.6, 2.4).rotation - 180) < 1e-9);
    assert.ok(Math.abs(at(layer({ preset: "spin", amount: -1, speed: 1 }), 0.6, 2.4).rotation + 90) < 1e-9);
});

test("a phase offset shifts the cycle by that fraction", () => {
    const loop = 2.4;
    const base = layer({ preset: "sway", amount: 1, speed: 1, phase: 0 });
    const shifted = layer({ preset: "sway", amount: 1, speed: 1, phase: 0.25 });
    close(at(shifted, 0, loop), at(base, 0.25 * loop, loop), "quarter phase");
    close(at(shifted, 1.0, loop), at(base, 1.0 + 0.25 * loop, loop), "quarter phase later");
    assert.ok(Math.abs(at(shifted, 0, loop).rotation - 25) < 1e-9);
});

test("presets start from the resting pose without a phase", () => {
    for (const id of ["sway", "pulse", "bob", "drift", "orbit", "wobble", "shimmer", "bounce", "float", "spin"]) {
        close(at(layer({ preset: id, amount: 1, speed: 1 }), 0, 2.4), { dx: 0, dy: 0, rotation: 0, scale: 1, skewX: 0, opacity: 1 }, id);
    }
});

test("flicker is deterministic and stays in range", () => {
    const l = layer({ preset: "flicker", amount: 1, speed: 4, phase: 0.3 });
    const first = [];
    const second = [];
    for (let i = 0; i < 29; i++) {
        first.push(at(l, i / 12, 29 / 12).opacity);
        second.push(at(l, i / 12, 29 / 12).opacity);
    }
    assert.deepEqual(first, second);
    assert.ok(first.every(o => o >= 0 && o <= 1));
    assert.ok(new Set(first).size > 1, "flicker varies over the loop");
    const other = layer({ preset: "flicker", amount: 1, speed: 4, phase: 0.6 });
    assert.notDeepEqual(first, Array.from({ length: 29 }, (_, i) => at(other, i / 12, 29 / 12).opacity));
});

test("blink is off for the last 15% of each cycle", () => {
    const l = layer({ preset: "blink", amount: 1, speed: 1 });
    assert.equal(at(l, 0.5, 1).opacity, 1);
    assert.equal(at(l, 0.9, 1).opacity, 0);
});

test("motions combine and opacity never leaves 0..1", () => {
    const l = layer({ preset: "pulse", amount: 1, speed: 1 }, { preset: "bob", amount: 1, speed: 1 }, { preset: "shimmer", amount: 2, speed: 1 });
    const v = at(l, 0.25, 1);
    assert.ok(Math.abs(v.scale - 1.15) < 1e-9);
    assert.ok(Math.abs(v.dy + 0.06) < 1e-9);
    assert.ok(v.opacity >= 0 && v.opacity <= 1);
});

test("animated sees motion or a moving picture", () => {
    assert.equal(animated({ motion: [] }, null), false);
    assert.equal(animated({ motion: [{ preset: "spin" }] }, null), true);
    assert.equal(animated({ motion: [] }, { frames: 1, durations: [100] }), false);
    assert.equal(animated({ motion: [] }, { frames: 3, durations: [100, 100, 100] }), true);
});

test("assetFrame follows real frame durations and wraps", () => {
    const info = { frames: 3, durations: [100, 300, 100] };
    assert.equal(assetFrame(info, 0), 0);
    assert.equal(assetFrame(info, 0.099), 0);
    assert.equal(assetFrame(info, 0.1), 1);
    assert.equal(assetFrame(info, 0.399), 1);
    assert.equal(assetFrame(info, 0.4), 2);
    assert.equal(assetFrame(info, 0.5), 0);
    assert.equal(assetFrame(info, 1.15), 1);
    assert.equal(assetFrame(info, -0.05), 2);
    assert.equal(assetFrame([100, 300, 100], 0.45), 2);
});

test("assetFrame treats missing delays as 100 ms and stills as frame 0", () => {
    assert.equal(assetFrame({ frames: 4, durations: [0, 0, 0, 0] }, 0.25), 2);
    assert.equal(assetFrame({ frames: 2 }, 0.15), 1);
    assert.equal(assetFrame({ frames: 1, durations: [100] }, 5), 0);
    assert.equal(assetFrame(null, 5), 0);
});

test("a scrubbed frame lands on its duration boundary despite rounding", () => {
    const frames = [100, 100, 100, 100];
    assert.equal(assetFrame(frames, 0.19999999999999998), 2);
    assert.equal(assetFrame(frames, 0.199999), 1);
    assert.equal(assetFrame(frames, 0.39999999999999996), 0);
});

test("puppet hinges stay attached across nested parts and loop exactly", () => {
    const base = { id:"base", w:.1, h:.4, x:.5, y:.3, pivotY:0, rotation:0, skewX:0, motion:[{preset:"puppet"}] };
    const tip = {...base, id:"tip", y:.7, parentPart:"base", motion:[{preset:"puppet",phase:.1}]};
    const end = {...base,id:"end",y:.9,parentPart:"tip",motion:[]};
    const joint = (l,t) => context.joint(l,at(l,t,2),{base,tip,end},1000,1000,t,2);
    for (const t of [0,.25,.5,.75,1,1.25,1.75,2]) {
        const a=joint(base,t), b=joint(tip,t), c=joint(end,t);
        const offset = (p,sign) => [p.x-sign*200*Math.sin(p.rotation*Math.PI/180),p.y+sign*200*Math.cos(p.rotation*Math.PI/180)];
        const same=(a,b)=>assert.ok(Math.hypot(a[0]-b[0],a[1]-b[1]) < 1e-6);
        same(offset(a,-1),[500,100]);
        same(offset(a,1),offset(b,-1));
        same(offset(b,1),[c.x,c.y]);
    }
    assert.notEqual(joint(base,.5).x,500);
    assert.deepEqual(joint(end,0),joint(end,2));
});
