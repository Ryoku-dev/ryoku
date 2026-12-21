// Your card's own rules, apart from the drawing: the tab a link opens, the figure's maths and hints
// (parity.md G19), the words Go refuses (design.md R33), the undo of a gesture (R33, G20), and the
// face Home draws (R31).
import assert from "node:assert/strict";
import { test } from "node:test";
import { tabFor } from "./tabs.ts";
import { FALLBACK, focal, GALLERY, heroOf, hintFor, zoomBy } from "./hero.ts";
import { listRefusal, refusal, splitWords } from "./words.ts";
import { pick, Undo, type Patch } from "./undo.ts";
import { faceOf, packOf } from "./card.ts";
import { cutoutWords, freshHero, pictureWords, posterOf } from "./adopt.ts";
import type { CardProfile } from "../../shared/api/card.ts";

// SAFETY: only the fields the area reads are filled in; the rest are never touched by these tests.
const card = (over: Record<string, unknown>) => over as unknown as CardProfile;

const IDS = ["card", "picture", "adjust", "words", "layout"];

test("the links open their tab and the rail opens the Card tab", () => {
  for (const id of IDS) assert.equal(tabFor(id, IDS), id, id);
  assert.equal(tabFor("current", IDS), "card");
  assert.equal(tabFor("", IDS), "card");
  assert.equal(tabFor("who-knows", IDS), null);
  // a tab that has no file yet is no tab: badge.tsx arrives with WP10b
  assert.equal(tabFor("badge", IDS), null);
  assert.equal(tabFor("badge", [...IDS, "badge"]), "badge");
});

test("the figure keeps its fallbacks and the hint follows what the pointer can do", () => {
  assert.deepEqual(heroOf(), FALLBACK);
  assert.deepEqual(heroOf({ kind: "custom", source: "hero.gif" }), { ...FALLBACK, kind: "custom", source: "hero.gif" });
  assert.equal(GALLERY.length, 10);
  assert.equal(hintFor({ world: true, dragon: true, custom: false }), "Drag sideways to orbit, up or down to change elevation");
  assert.equal(hintFor({ world: true, dragon: false, custom: true }), "Drag to look around, scroll to zoom");
  assert.equal(hintFor({ world: false, dragon: false, custom: true }), "Drag your picture to move it, scroll to zoom");
  assert.equal(hintFor({ world: false, dragon: false, custom: false }), "Choose your own picture to frame and adjust it");
});

test("the framing drag stays inside the picture and the wheel steps by 1.08", () => {
  assert.equal(focal(0.5, 10, 100, 2), 0.4);
  assert.equal(focal(0.5, -10, 100, 2), 0.6);
  assert.equal(focal(0.02, 10, 100, 2), 0);          // no room left to slide
  assert.equal(focal(0.98, -10, 100, 2), 1);
  assert.equal(zoomBy(1, 120), 1.08);
  assert.equal(zoomBy(1, -120), 1);                 // never below the picture's own size
  assert.equal(Math.round(zoomBy(4, 120) * 100) / 100, 4);
});

test("words are checked as Go checks them", () => {
  assert.equal(refusal("Mira", 128), "");
  assert.match(refusal("Mira <b>", 128), /markup or control/);
  assert.match(refusal("Power & Beauty", 128), /markup or control/);
  assert.match(refusal("a\u0007b", 128), /markup or control/);
  assert.match(refusal("x".repeat(129), 128), /128/);
  assert.equal([...refusal("あ".repeat(128), 128)].length, 0, "characters, not bytes");
  assert.deepEqual(splitWords(" Daybreak ,, Kite "), ["Daybreak", "Kite"]);
  assert.match(listRefusal(Array.from({ length: 17 }, (_, n) => `W${n}`)), /16/);
  assert.match(listRefusal(["good", "<b>bad</b>"]), /markup/);
});

test("a change remembers what was there, and a gesture is one step", async () => {
  const written: Patch[] = [];
  let at = 0;
  let doc: Record<string, unknown> = { hero: { zoom: 1 }, text: { name: "Old" } };
  const steps = new Undo(() => doc as never, () => undefined, () => at, async patch => { written.push(patch); });
  await steps.set([["hero.zoom", 1.4]], "Zoom");
  at = 1000;
  await steps.set([["hero.zoom", 1.8]], "Zoom");     // the same slider, 1 s later: one step
  assert.deepEqual(written.map(patch => patch.set), [[["hero.zoom", 1.4]], [["hero.zoom", 1.8]]]);
  assert.equal(steps.steps.length, 1, "a gesture is one undo step");
  assert.deepEqual(steps.steps[0].back.set, [["hero.zoom", 1]], "the step keeps the value it started from");
  await steps.undo();
  assert.deepEqual(written.at(-1)?.set, [["hero.zoom", 1]]);
  await steps.redo();
  assert.deepEqual(written.at(-1)?.set, [["hero.zoom", 1.8]]);
  // a setting nobody wrote before is taken back by unsetting it
  at = 9000;
  await steps.set([["hero.invert", true]], "Card ink");
  assert.deepEqual(steps.steps[0].back.gone, ["hero.invert"]);
  await steps.undo();
  assert.deepEqual(written.at(-1), { set: [], gone: ["hero.invert"] });
  assert.equal(pick({ text: { name: "x" } }, "text.name"), "x");
  assert.equal(pick({ text: { name: "x" } }, "text.other"), undefined);
  assert.equal(pick({}, "__proto__"), undefined, "a dotted path reaches no prototype");
  doc = {};
});

test("a picture is kept only under the name Go gives it, in the reader's words", () => {
  assert.deepEqual(freshHero("hero.gif"), {
    kind: "custom", source: "hero.gif", style: "photo", fit: false, zoom: 1, focalX: 0.5, focalY: 0.5,
    brightness: 0, contrast: 0, saturation: 0, cutout: false,
  });
  assert.match(pictureWords(new Error("moving picture is 22.0 MB; moving pictures can be up to 10.0 MB")), /22\.0 MB.*10\.0 MB/s);
  assert.match(pictureWords(new Error("this file is named as a video")), /not what its name says/);
  assert.match(pictureWords(new Error("moving videos need ffmpeg")), /ffmpeg/);
  assert.match(pictureWords(new Error("")), /could not be used/);
  assert.match(cutoutWords(new Error("needs your picture's shape (400x600); this one is 512x512")), /400x600.*512x512/s);
  assert.match(cutoutWords(new Error("choose your own picture first")), /Choose your own picture first/);
  assert.equal(posterOf(card({ media: { poster: "/x/poster.png", digest: "a".repeat(64) } })), "studio://hero/poster.png?v=" + "a".repeat(64));
  assert.equal(posterOf(card({ media: {} })), "");
});

test("the card draws the worn design, then the pack, then the classic face", () => {
  const design = { name: "Mine", card: { scene: {}, sticker: {} } } as never;
  const worn = faceOf(null, design, null, "0123456789ab");
  assert.equal(worn.source.kind, "design");
  assert.equal(worn.name, "Mine");
  const spec = { version: 1, name: "Team", badge: { emblem: "", title: "" }, card: { palette: {}, art: [], effects: [], words: {} } } as never;
  const badge = { design: { spec }, worn: { spec } } as never;
  assert.deepEqual(packOf(card({ badge }).badge), { spec, base: "design" });
  assert.deepEqual(packOf(card({ badge: { worn: { spec } } }).badge), { spec, base: "worn" });
  assert.equal(packOf(null), null);
  const packed = faceOf(card({ badge }), null, null);
  assert.equal(packed.source.kind, "pack");
  assert.equal(packed.name, "Team");
  assert.equal(faceOf(null, null, null).source.kind, "classic");
  // a worn design that cannot be read is no design at all: the card falls back
  assert.equal(faceOf(card({ badge: null }), null, null, "0123456789ab").source.kind, "classic");
});
