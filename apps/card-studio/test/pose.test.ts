import assert from "node:assert/strict";
import test from "node:test";
import * as Motion from "@hub/studio/editor/Motion.js";
import { layerPose, type Pose } from "../src/shared/studio/pose.ts";

const close = (a: number, b: number, what: string) => assert.ok(Math.abs(a - b) < 1e-9, `${what}: ${a} vs ${b}`);
const layer = (extra: Partial<Motion.Part> = {}): Motion.Part =>
  ({ x: 0.5, y: 0.5, w: 0.2, h: 0.1, rotation: 0, skewX: 0, motion: [], ...extra });

// the box's matrix is rotation, then skew, then the flips and motion scale, as LayerItem draws it
function matrix(p: Pose) {
  const c = Math.cos(p.rotation), s = Math.sin(p.rotation);
  return [c * p.sx, (c * p.skew - s) * p.sy, s * p.sx, (s * p.skew + c) * p.sy];
}

test("a still layer sits where it rests, turned and flipped", () => {
  const p = layerPose(layer({ x: 0.25, y: 0.75, w: 0.5, h: 0.2, rotation: 90, flipY: true }), null, 800, 600, 1, 2.4);
  close(p.cx, 200, "cx");
  close(p.cy, 450, "cy");
  close(p.w, 400, "w");
  close(p.h, 120, "h");
  close(p.rotation, Math.PI / 2, "rotation");
  assert.deepEqual([p.skew, p.sx, p.sy], [0, 1, -1]);
  [0, 1, 1, 0].forEach((want, i) => close([p.a11, p.a12, p.a21, p.a22][i], want, `a${i}`));
  assert.equal(layerPose(layer({ w: 0.0001, h: 0 }), null, 800, 600, 0, 1).w, 1);
});

test("a moving layer takes Motion.js's offset and joint at every moment", () => {
  const l = layer({
    rotation: 12, skewX: 5, flipX: true,
    motion: [{ preset: "sway", amount: 0.7 }, { preset: "pulse", speed: 2 }, { preset: "wobble", phase: 0.3 }, { preset: "orbit" }],
  });
  for (const t of [0, 0.4, 1.1, 2.3]) {
    const p = layerPose(l, null, 1120, 780, t, 2.4);
    const m = Motion.at(l, t, 2.4), j = Motion.joint(l, m, null, 1120, 780, t, 2.4);
    close(p.cx, j.x, "cx");
    close(p.cy, j.y, "cy");
    close(p.rotation, (12 + j.rotation) * Math.PI / 180, "rotation");
    close(Math.atan(p.skew) * 180 / Math.PI, 5 + m.skewX, "skew");
    close(p.sx, -m.scale, "sx");
    close(p.sy, m.scale, "sy");
    matrix(p).forEach((v, i) => close([p.a11, p.a12, p.a21, p.a22][i], v, `a${i}`));
    close(p.a11 * p.a22 - p.a12 * p.a21, p.sx * p.sy, "determinant");
  }
});

test("skew stops at 80 degrees either way", () => {
  // wobble at a quarter cycle adds 12 degrees per unit of amount
  const wobble = (skewX: number) => layerPose(layer({ skewX, motion: [{ preset: "wobble", amount: 2 }] }), null, 630, 880, 0.6, 2.4);
  close(Math.atan(wobble(60).skew) * 180 / Math.PI, 80, "skew");
  close(Math.atan(wobble(-60).skew) * 180 / Math.PI, -60 + 24, "inside the limit");
  close(Math.atan(layerPose(layer({ skewX: -79 }), null, 630, 880, 0, 1).skew) * 180 / Math.PI, -79, "still");
  close(Math.atan(layerPose(layer({ skewX: -70, motion: [{ preset: "wobble", amount: -2 }] }), null, 630, 880, 0.6, 2.4).skew) * 180 / Math.PI, -80, "negative");
});

// the rig from ryoku/hub/quickshell/studio/editor/Motion.test.mjs
test("a puppet part hangs from its parent's joint", () => {
  const base = layer({ w: 0.1, h: 0.4, x: 0.5, y: 0.3, pivotY: 0, motion: [{ preset: "puppet" }] });
  const tip = { ...base, y: 0.7, parentPart: "base", motion: [{ preset: "puppet", phase: 0.1 }] };
  const end = { ...base, y: 0.9, parentPart: "tip", motion: [] };
  const parts = { base, tip, end };
  const ends = (p: Pose, sign: number) => [p.cx - sign * 200 * Math.sin(p.rotation), p.cy + sign * 200 * Math.cos(p.rotation)];
  const same = (a: number[], b: number[]) => assert.ok(Math.hypot(a[0] - b[0], a[1] - b[1]) < 1e-6, `${a} vs ${b}`);
  for (const t of [0, 0.25, 0.5, 1.25, 1.75]) {
    const [a, b, c] = [base, tip, end].map(l => layerPose(l, parts, 1000, 1000, t, 2));
    same(ends(a, -1), [500, 100]);
    same(ends(a, 1), ends(b, -1));
    same(ends(b, 1), [c.cx, c.cy]);
  }
});
