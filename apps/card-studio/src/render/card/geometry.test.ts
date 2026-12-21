import assert from "node:assert/strict";
import test from "node:test";
import type { CardScene, Project } from "../../shared/project.ts";
import type { CardSource, CardState } from "../core/types.ts";
import { art, buildsWorld, card, corner, designOf, entranceScale, flipProgress, glimmer, markPaths, phase, pinBox, planeBox, planeRect, rect, sceneOf,
  stampBox, stickerOf, TYPE, worldOf, worldShown } from "./geometry.ts";

const classic = { source: { kind: "classic" }, profile: null } as CardState;
const sticker = { enabled: true, x: .5, y: .5, large: false, details: true, pinX: .5, pinY: .5, pinMoved: true, pinStyle: "halo" };
const free = { ...classic, source: { kind: "design", project: { card: { sticker } } }, editingPin: true, previewPin: true } as CardState;

test("the background clips at the plate, frame at the card, art inside the window", () => {
  assert.deepEqual(planeBox(classic, "background"), rect(14, 14, 602, 852));
  assert.deepEqual(planeBox(classic, "frame"), card);
  assert.deepEqual(planeBox(classic, "art0"), art);
  assert.deepEqual(planeRect(classic, "background", 1, 0), rect(-111, 14, 852));
  assert.deepEqual(planeRect(free, "background", 1, 0), card);
  for (const [state, box] of [[classic, art], [free, card]] as const) {
    for (const aspect of [.5, 1, 1120 / 780]) {
      const result = planeRect(state, "art3", aspect, 1);
      assert.equal(result.width, Math.max(box.width, box.height * aspect) * (1.025 + .12));
      assert.equal(result.x + result.width / 2, box.x + box.width / 2);
      assert.equal(result.y + result.height / 2, box.y + box.height / 2);
    }
  }
});

test("a moved pin clears the stamp, and the live emblem stays on its new centre", () => {
  const pin = pinBox(free)!, stamp = stampBox(sticker);
  assert.ok(pin.x + pin.width + 6 <= stamp.x || pin.y + pin.height + 6 <= stamp.y ||
    pin.x >= stamp.x + stamp.width + 6 || pin.y >= stamp.y + stamp.height + 6);
  const mark = planeBox(free, "emblem");
  assert.equal(mark.width, 116 * .78 * .27);
  assert.ok(Math.abs(mark.x + mark.width / 2 - pin.x - 58) < 1e-9);
  assert.equal(pinBox({ ...free, turn: .5 }), null);
  assert.equal(planeBox(classic, "emblem").width, 104 * .27);
});

test("a flip swaps halfway, an atlas wraps, and corner steps follow the desktop", () => {
  assert.deepEqual([0, 97.5, 195, 292.5, 390].map(ms => flipProgress(ms)), [0, .0625, .5, .9375, 1]);
  assert.deepEqual([0, 1, 3.99, 4].map(t => Math.floor(phase(t, 4000) * 48)), [0, 12, 47, 0]);
  assert.deepEqual((["lithic", "material", "adwaita", "fluent"] as const).map(s => corner(s, 22, card)), [22, 28, 18, 8]);
});

test("preview stickers accept neither a ruler nor a card profile", async () => {
  const { readFile } = await import("node:fs/promises");
  const renderer = await readFile(new URL("./sticker.ts", import.meta.url), "utf8");
  assert.doesNotMatch(renderer, /\b(levels|code|CardCode|CardProfile|CardState|BinderEntry)\b/);
});

test("the face's type tokens match each style's in LithicStyles.qml", async () => {
  const { readFile } = await import("node:fs/promises");
  const qml = await readFile(new URL("../../../../../docs/lithic/library/qml/Lithic/LithicStyles.qml", import.meta.url), "utf8");
  for (const style of ["lithic", "material", "adwaita", "fluent"] as const) {
    const { type } = JSON.parse(new RegExp("readonly property var " + style + ": \\((\\{.*\\})\\)\\s*$", "m").exec(qml)![1]);
    for (const [role, token] of Object.entries(TYPE[style]))
      assert.deepEqual(token, { weight: type[role].weight, line: type[role].line }, style + " " + role);
  }
});

test("a sparkle dims and brightens in turn, then rests bright, as TradingCard's glimmer does", () => {
  const near = (a: number, b: number) => Math.abs(a - b) < 1e-9;
  assert.equal(glimmer(5, 2, false), .85);
  // the first pulse leaves .85, every later one rests at .95 and starts from it
  for (const [time, value] of [[0, .85], [.35, .5], [.7, .15], [1.4, .95], [2, .95], [2.6, .95], [3.3, .15]])
    assert.ok(near(glimmer(time, 0, true), value), String(time));
  assert.ok(near(glimmer(.2, 1, true), .85) && near(glimmer(3.2, 1, true), .95));
});

test("a focused print arrives from its reveal scale over 900 ms", () => {
  const turn = { preset: "print", reveal: "turn" }, settle = { preset: "print", reveal: "" };
  assert.deepEqual([0, 450, 900, 2000].map(ms => entranceScale(turn as never, ms)), [.78, 1 - .22 / 8, 1, 1]);
  assert.equal(entranceScale(settle as never, 0), 1.15);
  assert.equal(entranceScale({ preset: "city", reveal: "" } as never, 0), 1);
  assert.equal(entranceScale({ preset: "print", reveal: "none" } as never, 0), 1);
  assert.equal(entranceScale(null, 0), 1);
});

test("the set mark reads both of RyokuMark.qml's paths, whole", async () => {
  const { readFile } = await import("node:fs/promises");
  const qml = await readFile(new URL("../../../../../docs/lithic/library/qml/Lithic/RyokuMark.qml", import.meta.url), "utf8");
  const paths = markPaths(qml);
  assert.equal(paths.length, 2);
  for (const path of paths) assert.match(path, /^M[\d.\sMCLHVZ-]+Z$/);
  assert.equal(paths.join("").split("M").length - 1, (qml.match(/M\d/g) ?? []).length);
});

test("a video card keeps its words but none of its planes, scene, effects or own face", () => {
  const project = { name: "Clip", face: "face.qml", loop: 4, layers: [{ plane: "art0", visible: true }], card: {
    scene: { preset: "pond", finish: "glass", filter: "pixel", zoom: 2 }, effects: [{ id: "foil" }],
    sticker: { enabled: false, x: .2, y: .3 }, palette: { plate: "#102030" }, words: { tagline: "Hi" },
  } } as unknown as Project;
  const source: CardSource = { kind: "design", projectId: "0123456789ab", project, video: { cover: "studio://cover", width: 9, height: 16 } };
  const shown = designOf(source)!;
  assert.deepEqual([shown.face, shown.layers, shown.card.effects], ["", [], []]);
  const { preset, zoom, finish, filter } = shown.card.scene;
  assert.deepEqual({ preset, zoom, finish, filter }, { preset: "print", zoom: 1, finish: "", filter: "" });
  assert.equal(worldShown(shown), false);
  assert.equal(sceneOf(source), shown.card.scene);
  assert.equal(shown.card.palette, project.card.palette);
  assert.equal(shown.card.words, project.card.words);
  assert.equal(designOf(source), shown);
  // LiveDesign.qml: an Orbit sticker on the back when the design has none
  assert.deepEqual(stickerOf(source), { enabled: true, back: true, finish: "orbit", x: 1, y: 1, large: false, details: false });
  const own = { ...project, card: { ...project.card, sticker: { enabled: true, x: .4, y: .6, large: true, details: true } } };
  assert.equal(stickerOf({ ...source, project: own }), own.card.sticker);
  assert.equal(designOf({ kind: "design", projectId: "", project }), project);
});

test("a received print turns a world only when its scene is not the flat print preset", () => {
  const print = (scene: unknown): CardSource => ({ kind: "print", entry: { scene } } as unknown as CardSource);
  assert.equal(worldOf(print({ preset: "pond" })), true);
  assert.equal(worldOf(print({ preset: "print" })), false);
  assert.equal(worldOf(print(undefined)), false);
  assert.equal(worldOf({ kind: "classic" } as CardSource), false);
});

test("the look's motion scale stretches the flip and the entrance", () => {
  assert.deepEqual([0, 195, 390, 780].map(ms => flipProgress(ms, 2)), [0, .0625, .5, 1]);
  assert.equal(flipProgress(195), .5);
  const turn = { reveal: "turn" } as CardScene;
  assert.equal(entranceScale(turn, 900, 2) < entranceScale(turn, 900), true);
  assert.equal(entranceScale(turn, 450, 1).toFixed(6), entranceScale(turn, 900, 2).toFixed(6));
});

test("a Binder tile builds no world, the focused print does", () => {
  const entry = { id: "0123456789abcdef", scene: { preset: "city" } } as never;
  const focused: CardSource = { kind: "print", entry }, tile: CardSource = { kind: "print", entry, focused: false };
  assert.deepEqual([worldOf(focused), buildsWorld(focused)], [true, true]);
  assert.deepEqual([worldOf(tile), buildsWorld(tile)], [false, false]);
  assert.equal(buildsWorld({ kind: "classic" }), true);
});
