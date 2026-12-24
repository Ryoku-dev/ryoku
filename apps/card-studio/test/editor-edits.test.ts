// How edits behave (parity.md G6): Project.qml's rules as src/editor/edits.ts ports them.
import * as Morph from "@hub/studio/editor/Morph.js";
import assert from "node:assert/strict";
import { test } from "node:test";
import * as edits from "../src/editor/edits.ts";
import type { Layer, Project } from "../src/shared/project.ts";

const palette = { ink: "#111111", accent: "#ff0000", plate: "#eeeeee", rim: "#222222" };
function design(layers: Partial<Layer>[] = [], card: Partial<Project["card"]> = {}): Project {
  return {
    version: 1, name: "Test", loop: 2.4,
    card: { scene: { preset: "" }, sticker: { enabled: false, x: 0.5, y: 0.5, large: false, details: false }, palette, effects: [], words: { tagline: "", epithet: "" }, badge: { title: "", kanji: "", accent: "#ff0000" }, ...card },
    planes: { background: {}, frame: {}, emblem: {}, art0: { depth: 0, blend: "normal" }, art1: { depth: 0, blend: "normal" }, art2: { depth: 0, blend: "screen" }, art3: { depth: 0, blend: "normal" } },
    layers: layers.map((l, i) => ({ ...edits.makeLayer({ plane: "art0", ...l }, { layers: [], card: { palette } } as unknown as Project), id: l.id ?? `l${i}` })),
    assets: { "0123456789abcdef.png": { width: 200, height: 100, frames: 1, durations: [0] } },
  } as unknown as Project;
}

test("new layers get default names, fit pictures to the plane and stop at 64", () => {
  const p = design();
  const text = edits.addLayer(p, { kind: "text", plane: "art0" })!;
  assert.equal(edits.layerOf(text.project, text.id)!.name, "RYOKU");
  const picture = edits.addLayer(p, { kind: "image", src: "0123456789abcdef.png", plane: "art0" })!;
  const made = edits.layerOf(picture.project, picture.id)!;
  assert.equal(made.name, "Picture");
  assert.equal(made.color, "");
  // a 2:1 picture on the 1120 x 780 plane: 0.6 high would be 0.84 wide, so it is held to 0.8 wide
  assert.ok(Math.abs(made.w - 0.8) < 1e-9 && made.h < 0.6);
  assert.equal(edits.layerOf(edits.addLayer(p, {})!.project, edits.addLayer(p, {})!.id), null, "ids are fresh each time");
  const fullDesign = design(Array.from({ length: 64 }, (_, i) => ({ id: `f${i}` })));
  assert.equal(edits.addLayer(fullDesign, { kind: "shape" }), null);
  const star = edits.addLayer(p, { kind: "shape", src: "shape/star-5", plane: "frame" })!;
  assert.ok(edits.layerOf(star.project, star.id)!.h < 0.3, "a shape on the whole card leaves the art in sight");
});

test("a new layer goes to the frame with a sticker, else the front normal art plane in use", () => {
  assert.equal(edits.homePlane(design()), "art0");
  assert.equal(edits.homePlane(design([{ id: "a", plane: "art2" }])), "art0", "art2 blends, so it is skipped");
  assert.equal(edits.homePlane(design([{ id: "a", plane: "art1" }, { id: "b", plane: "art3" }])), "art3");
  const sticker = design([], { sticker: { enabled: true, x: 0.5, y: 0.5, large: false, details: false } });
  assert.equal(edits.homePlane(sticker), "frame");
});

test("duplicate offsets by 0.03, regroups copies and points copied parts at copied parents", () => {
  const p = design([{ id: "a", group: "g1", x: 0.5 }, { id: "b", group: "g1", parentPart: "a" }, { id: "c" }]);
  const { project, ids } = edits.duplicate(p, ["a", "b"]);
  assert.equal(ids.length, 2);
  assert.deepEqual(project.layers.map(l => l.id).slice(0, 2), ["a", ids[0]], "each copy sits just above its original");
  const [ca, cb] = ids.map(id => edits.layerOf(project, id)!);
  assert.ok(Math.abs(ca.x - 0.53) < 1e-9);
  assert.notEqual(ca.group, "g1");
  assert.equal(ca.group, cb.group);
  assert.equal(cb.parentPart, ca.id);
});

test("pasted layers keep their links among themselves and skip pictures this design lacks", () => {
  const p = design([{ id: "a" }]);
  const copied = [
    { id: "x", kind: "shape", x: 0.5, y: 0.5, group: "gg" },
    { id: "y", kind: "shape", x: 0.2, y: 0.2, group: "gg", parentPart: "x" },
    { id: "z", kind: "image", src: "ffffffffffffffff.png" },
  ];
  const { project, ids } = edits.pasteLayers(p, copied);
  assert.equal(ids.length, 2);
  const [x, y] = ids.map(id => edits.layerOf(project, id)!);
  assert.ok(Math.abs(x.x - 0.53) < 1e-9, "aside from a layer at the same spot");
  assert.equal(y.parentPart, x.id);
  assert.equal(x.group, y.group);
  assert.notEqual(x.group, "gg");
});

test("a full design takes the copies that fit and says it is full; a paste that does not fit takes none", () => {
  const p = design(Array.from({ length: 63 }, (_, i) => ({ id: `f${i}` })));
  const copied = edits.duplicate(p, ["f0", "f1"]);
  assert.equal(copied.ids.length, 1);
  assert.equal(copied.full, true);
  assert.equal(copied.project.layers.length, 64);
  const pasted = edits.pasteLayers(p, [{ id: "x", kind: "shape" }, { id: "y", kind: "shape" }]);
  assert.deepEqual([pasted.project, pasted.ids, pasted.full], [p, [], true]);
  assert.equal(edits.pasteLayers(p, [{ id: "x", kind: "shape" }]).ids.length, 1);
  assert.equal(edits.pasteLayers(p, "not layers").full, undefined);
});

test("ungroup dissolves the whole group, and order restacks within each plane", () => {
  const p = design([{ id: "a", group: "g" }, { id: "b", group: "g" }, { id: "c", plane: "art1" }, { id: "d" }]);
  assert.deepEqual(edits.ungroup(p, ["a"]).layers.map(l => l.group), ["", "", "", ""]);
  assert.deepEqual(edits.order(p, ["a"], "front").layers.map(l => l.id), ["b", "d", "c", "a"]);
  assert.equal(edits.order(p, ["c"], "front"), p, "alone on its plane: nothing changes");
});

test("a palette change recolours the layers, effects and badge that wore the old colours", () => {
  const p = design([{ id: "a", color: "#ff0000" }, { id: "b", color: "#123456" }], {
    effects: [{ id: "foil", strength: 1, speed: 1, color: "#ff0000" }],
  });
  const next = edits.setPalette(p, { ink: "#000000", accent: "#00ff00", plate: "#ffffff", rim: "#333333" });
  assert.deepEqual(next.layers.map(l => l.color), ["#00ff00", "#123456"]);
  assert.equal(next.card.effects[0].color, "#00ff00");
  assert.equal(next.card.badge.accent, "#00ff00");
});

test("a depth or cloud patch hides its layer and adds the new ones just above, as one edit", () => {
  const p = design([{ id: "a" }, { id: "b" }]);
  const next = edits.applyPatch(p, { hide: "a", layers: [{ kind: "image", src: "0123456789abcdef.png", name: "Subject", plane: "art0" }], assets: {}, card: { scene: { preset: "cloud" } } })!;
  assert.deepEqual(next.layers.map(l => l.name).slice(0, 3), [p.layers[0].name, "Subject", p.layers[1].name]);
  assert.equal(next.layers[0].visible, false);
  assert.equal(next.card.scene.preset, "cloud");
  assert.equal(edits.applyPatch(p, { hide: "gone", layers: [] }), null, "the layer went meanwhile");
});

test("a paste answer becomes one group; too many layers offers a picture", () => {
  const p = design();
  const answer = { ok: true, layers: [{ kind: "shape", src: "shape/circle" }, { kind: "image", src: "aaaaaaaaaaaaaaaa.png" }], assets: { "aaaaaaaaaaaaaaaa.png": { width: 10, height: 10 } } };
  const pasted = edits.addPasted(p, answer, "frame");
  assert.ok("ids" in pasted);
  const layers = pasted.ids.map(id => edits.layerOf(pasted.project, id)!);
  assert.equal(layers[0].plane, "frame");
  assert.ok(layers[0].group && layers[0].group === layers[1].group);
  assert.equal(pasted.project.assets!["aaaaaaaaaaaaaaaa.png"].frames, 1);
  const many = edits.addPasted(design(Array.from({ length: 63 }, (_, i) => ({ id: `f${i}` }))), answer, "art0");
  assert.ok("tooMany" in many && many.tooMany);
});

// the budget beside the loop reads Studio.budget; the brief's fixtures, through layers made here
test("the budget fixtures: three moving art planes fit, a moving background and two do not", async () => {
  const Studio = await import("@hub/studio/editor/Studio.js");
  const moving = (plane: string) => ({ plane, kind: "shape" as const, motion: [{ preset: "drift", amount: 1, speed: 1, delay: 0 }] }) as unknown as Partial<Layer>;
  const fits = { ...design(["art0", "art1", "art2"].map(moving)), loop: 6 };
  const over = { ...design(["background", "art0", "art1"].map(moving)), loop: 6 };
  assert.deepEqual([Studio.budget(fits).pixels, Studio.budget(fits).fraction <= 1], [47_436_544, true]);
  assert.deepEqual([Studio.budget(over).pixels, Studio.budget(over).fraction > 1], [71_628_544, true]);
});

test("a typed colour takes three or six hex digits, with or without #", () => {
  assert.equal(edits.parseHex("#CE5E32"), "#ce5e32");
  assert.equal(edits.parseHex(" c33 "), "#cc3333");
  for (const wrong of ["", "#12345", "red", "#ce5e3", "#ce5e32ff", "#ggg"]) assert.equal(edits.parseHex(wrong), null, wrong);
});

// textPath once took "arch" and the like, which Go refuses (one SVG contour), so every save failed
test("the ready shapes are one contour each: curves for words, and closed or open drawings to morph into", () => {
  for (const shape of [...edits.LETTERING, ...edits.CLOSED, ...edits.OPEN]) assert.ok(Morph.single(shape.path), shape.label());
  assert.ok(edits.CLOSED.every(shape => Morph.closed(shape.path)));
  assert.ok(edits.OPEN.every(shape => !Morph.closed(shape.path)));
  assert.deepEqual(edits.LETTERING.map(shape => shape.label()), ["Arch", "Bowl", "Wave", "Ring"]);
});

test("SVG morph adds one morph motion and a target other than the drawing itself", () => {
  const line = edits.OPEN[3].path;
  const [layer] = design([{ id: "p", kind: "path", path: line, motion: [{ preset: "pulse", amount: 1, speed: 1, phase: 0 }] } as Partial<Layer>]).layers;
  const on = edits.morphPatch(layer, true, edits.OPEN);
  assert.deepEqual(on.motion!.map(m => m.preset), ["pulse", "morph"]);
  assert.equal(on.pathTo, edits.OPEN[0].path);
  const off = edits.morphPatch({ ...layer, motion: on.motion!, pathTo: edits.OPEN[1].path }, false, edits.OPEN);
  assert.deepEqual([off.motion!.map(m => m.preset), off.pathTo], [["pulse"], edits.OPEN[1].path]);
  assert.equal(edits.morphPatch({ ...layer, path: edits.OPEN[0].path }, true, edits.OPEN).pathTo, edits.OPEN[1].path, "never itself");
});

test("words name their own layer until the person names it", () => {
  const made = edits.addLayer(design(), { kind: "text", text: "Your words" })!;
  const name = (p: Project) => p.layers.at(-1)!.name;
  let p = edits.updateMany(made.project, [made.id], { text: "" });
  assert.equal(name(p), "Text");
  p = edits.updateMany(p, [made.id], { text: "petals\nafter rain" });
  assert.equal(name(p), "petals after rain");
  p = edits.updateMany(p, [made.id], { name: "Title" });
  assert.equal(name(edits.updateMany(p, [made.id], { text: "moon" })), "Title");
});
