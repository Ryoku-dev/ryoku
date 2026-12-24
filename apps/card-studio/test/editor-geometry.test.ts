// The stage's maths (src/editor/geometry.ts): fitting, plane points both ways, picking with
// mirror copies and locks, the selection's handles and snapping (Canvas.qml's rules).
import assert from "node:assert/strict";
import test from "node:test";
import * as Studio from "@hub/studio/editor/Studio.js";
import * as edits from "../src/editor/edits.ts";
import * as geo from "../src/editor/geometry.ts";
import type { CardProfile } from "../src/shared/api/card.ts";
import type { Layer, Project } from "../src/shared/project.ts";

const blank = { version: 1, name: "T", loop: 2.4, face: "", layers: [], assets: {},
  card: { palette: { ink: "#ffffff", accent: "#ff0000", plate: "#000000", rim: "#888888" }, sticker: { enabled: false, x: 0, y: 0, large: false, details: false }, scene: { preset: "" }, effects: [], words: { tagline: "", epithet: "" }, badge: { title: "", kanji: "", accent: "" } },
  planes: { background: {}, frame: {}, emblem: {}, art0: { depth: 0, blend: "normal" }, art1: { depth: 0, blend: "normal" }, art2: { depth: 0, blend: "normal" }, art3: { depth: 0, blend: "normal" } } } as unknown as Project;
const withLayers = (...specs: Partial<Layer>[]) => specs.reduce((p, spec) => edits.addLayer(p, { kind: "shape", src: "shape/square", ...spec })!.project, blank);
const stageOf = (p: Project, width = 700, height = 1000, focus: geo.Stage["focus"] = "") => {
  const at = geo.place(width, height, 1, { x: 0, y: 0 }, focus);
  return { project: p, seconds: 0, focus, back: false, previewPin: false, profile: null, left: at.left, top: at.top, scale: at.scale };
};

test("the card fits at 94 percent and plane points go both ways", () => {
  const at = geo.place(700, 1000, 1, { x: 0, y: 0 }, "");
  assert.equal(Math.round(at.scale * 1000) / 1000, Math.round(Math.min(700 / 630, 1000 / 880) * 0.94 * 1000) / 1000);
  const s = stageOf(blank);
  for (const name of ["art0", "frame", "emblem"] as const) {
    const v = geo.planeToView(s, name, 123, 45), back = geo.viewToPlane(s, name, v.x, v.y);
    assert.ok(Math.abs(back.x - 123) < 1e-6 && Math.abs(back.y - 45) < 1e-6, name);
  }
  // focused, the plane fills the stage in its own units
  const f = stageOf(blank, 700, 1000, "art1"), v = geo.planeToView(f, "art1", 0, 0);
  assert.deepEqual([v.x, v.y], [f.left, f.top]);
});

test("the stage uses the card's boxes: a deep art plane's zoom, and the emblem only where the card mounts it", () => {
  const deep = { ...blank, planes: { ...blank.planes, art2: { depth: 1, blend: "normal" } } } as Project;
  const s = stageOf(deep), window = geo.planeBox(s, "art2");
  // deeper planes are drawn bigger than the window they show through
  assert.ok(geo.planeToView(s, "art2", 0, 0).x < geo.cardToView(s, window.x, window.y).x - 1);
  assert.equal(geo.onView(s, "emblem"), false); // a classic card wears the seal only with a badge
  const holder = { badge: { badge: { role: "member" } } } as unknown as CardProfile;
  assert.equal(geo.onView({ ...s, profile: holder }, "emblem"), true);
  assert.equal(geo.onView({ ...s, profile: holder, project: { ...deep, face: "Rain.qml" } }, "emblem"), false);
  const free = { ...blank, card: { ...blank.card, sticker: { enabled: true, x: 1, y: 1, large: false, details: false } } } as Project;
  assert.equal(geo.onView(stageOf(free), "emblem"), false);
  const pinned = { ...stageOf(free), previewPin: true };
  assert.equal(geo.onView(pinned, "emblem"), true);
  assert.equal(geo.onView({ ...pinned, back: true }, "emblem"), false);
});

test("a press finds the topmost unlocked layer, mirror copies included", () => {
  const p = withLayers({ plane: "art0", x: 0.5, y: 0.5, w: 0.3, h: 0.3, name: "under" }, { plane: "art1", x: 0.5, y: 0.5, w: 0.1, h: 0.1, name: "over" },
    { plane: "frame", x: 0.2, y: 0.8, w: 0.1, h: 0.1, mirror: true, name: "pair" });
  const s = stageOf(p);
  const [under, over, pair] = p.layers;
  const art = Studio.planeSize("art1")!, centre = geo.planeToView(s, "art1", 0.5 * art.width, 0.5 * art.height);
  assert.equal(geo.hitAt(s, centre.x, centre.y)?.id, over.id);
  const locked = { ...s, project: edits.updateMany(p, [over.id], { locked: true }) };
  assert.equal(geo.hitAt(locked, centre.x, centre.y)?.id, under.id);
  // the frame's mirror copy sits across the card's middle
  const size = Studio.planeSize("frame")!;
  const mirrored = geo.planeToView(s, "frame", size.width * 0.8, size.height * 0.8);
  assert.deepEqual(geo.hitAt(s, mirrored.x, mirrored.y), { id: pair.id, mirrored: true });
  assert.equal(geo.hitAt(s, 2, 2), null);
});

test("handles sit on one layer's corners or round several, and a marquee takes whole groups", () => {
  const p = edits.group(withLayers({ plane: "art0", x: 0.3, y: 0.5, w: 0.1, h: 0.1 }, { plane: "art0", x: 0.7, y: 0.5, w: 0.1, h: 0.1 }, { plane: "art0", x: 0.5, y: 0.2, w: 0.05, h: 0.05 }),
    []);
  const s = stageOf(p);
  const [a, b, c] = p.layers;
  const one = geo.marks(s, [a.id]);
  assert.equal(one.held.length, 4);
  assert.equal(one.several, false);
  const two = geo.marks(s, [a.id, b.id]);
  assert.equal(two.several, true);
  assert.ok(two.held[1].x > geo.cornersOf(s, b.id)![1].x - 1e-6);
  const grouped = { ...s, project: edits.group(p, [a.id, b.id]) };
  const box = geo.cornersOf(grouped, a.id)!;
  const picked = geo.pickInside(grouped, { x: box[0].x - 1, y: box[0].y - 1, width: 4, height: 4 }, [], id => edits.idsFor(grouped.project, id));
  assert.deepEqual(picked.sort(), [a.id, b.id].sort());
  assert.ok(!picked.includes(c.id));
});

test("a moved layer snaps its centre to the plane's within six stage pixels, and Ctrl is the caller's", () => {
  const p = withLayers({ plane: "art0", x: 0.3, y: 0.3, w: 0.1, h: 0.1 });
  const s = stageOf(p), layer = p.layers[0];
  const size = Studio.planeSize("art0")!;
  const pose = geo.poseOf(s, layer);
  const near = 0.5 * size.width - 0.3 * size.width + 2 / geo.planeScale(s, "art0");
  const snap = geo.snapLead(s, layer, pose, new Set([layer.id]), near, 0);
  assert.ok(Math.abs(layer.x * size.width + near + snap.dx - size.width / 2) < 1e-6);
  assert.equal(snap.lines.length, 1);
  assert.equal(snap.lines[0].vertical, true);
  const far = geo.snapLead(s, layer, pose, new Set([layer.id]), near + 40 / geo.planeScale(s, "art0"), 0);
  assert.equal(far.dx, 0);
});

test("free canvas shows a whole frame and only the middle of an art plane", () => {
  const free = edits.setCard(blank, { sticker: { enabled: true } });
  assert.deepEqual(geo.shownPart(free, "frame"), { x: 0, y: 0, width: 1, height: 1 });
  const art = geo.shownPart(free, "art0");
  assert.ok(art.width > 0.45 && art.width < 0.5 && art.height > 0.95 && art.height < 1, JSON.stringify(art));
  assert.ok(Math.abs(art.x + art.width / 2 - 0.5) < 1e-9);
  // the numbers the chat rules give for any depth (AssistantTools.js skill)
  const deep = geo.shownPart({ ...free, planes: { ...free.planes, art3: { depth: 1, blend: "normal" } } } as Project, "art3");
  assert.ok(deep.x <= 0.29 && deep.y <= 0.08, JSON.stringify(deep));
});
