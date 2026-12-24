// Where a shared picture's code lands when the person has not chosen: never on the design's words.
import assert from "node:assert/strict";
import test from "node:test";
import { quietCorner } from "../src/flows/corner.ts";
import { addLayer, setCard } from "../src/editor/edits.ts";
import type { Layer, Project } from "../src/shared/project.ts";

const blank = { version: 1, name: "T", loop: 2.4, face: "", layers: [], assets: {},
  card: { palette: { ink: "#ffffff", accent: "#ff0000", plate: "#000000", rim: "#888888" }, sticker: { enabled: true, back: true, finish: "orbit", x: .5, y: .5, large: false, details: false }, scene: { preset: "" }, effects: [], words: { tagline: "", epithet: "" }, badge: { title: "", kanji: "", accent: "" } },
  planes: { background: {}, frame: {}, emblem: {}, art0: { depth: 0, blend: "normal" } } } as unknown as Project;
const words = (p: Project, fields: Partial<Layer>) => addLayer(p, { kind: "text", plane: "frame", text: "Nova", ...fields })!.project;
// letters half as wide as they are high
const metrics = () => ({ width: (text: string, size: number) => text.length * size / 2, ascent: (size: number) => size * .8, descent: (size: number) => size * .2 });
const corner = (p: Project) => quietCorner(p, "lithic", metrics);

test("the code keeps off the words", () => {
  assert.equal(corner(blank), "br");
  assert.equal(corner(words(blank, { x: .5, y: .85, w: .8, h: .12 })), "br", "the box reaches the corner, its letters do not");
  assert.equal(corner(words(blank, { x: .7, y: .85, w: .5, h: .12 })), "bl");
  assert.equal(corner(words(words(blank, { x: .7, y: .85, w: .5, h: .12 }), { x: .3, y: .85, w: .5, h: .12 })), "tl");
  const full = [.2, .5, .8].reduce((p, x) => words(words(p, { x, y: .9, w: .4, h: .12 }), { x, y: .1, w: .4, h: .12 }), blank);
  assert.equal(corner(full), "br", "no quiet corner left");
  assert.equal(corner(words(blank, { x: .7, y: .85, w: .5, h: .12, visible: false })), "br");
  assert.equal(corner(setCard(words(blank, { x: .7, y: .85, w: .5, h: .12 }), { sticker: { back: false } })), "br", "a sticker placed on the front stays where it is");
});
