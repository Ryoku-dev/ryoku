// Your card's own rules, apart from the drawing: the tab a link opens, the figure's maths and hints
// (parity.md G19), the words Go refuses (design.md R33), the undo of a gesture (R33, G20), and the
// face Home draws (R31).
import assert from "node:assert/strict";
import { test } from "node:test";
import { tabFor } from "./tabs.ts";
import { FALLBACK, focal, GALLERY, heroOf, hintFor, worldOf, zoomBy } from "./hero.ts";
import { listRefusal, refusal, splitWords, unchanged } from "./words.ts";
import { pick, Undo, type Patch } from "./undo.ts";
import { faceFor, faceOf, packOf } from "./card.ts";
import { layoutPairs } from "./layout.ts";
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

test("one drag is one step even while its first write is still in flight", async () => {
  let doc: Record<string, unknown> = { hero: { zoom: 1, focalX: 0.5 } };
  const written: Patch[] = [];
  const slow = async (patch: Patch) => {
    await new Promise(resolve => setTimeout(resolve, 20));
    written.push(patch);
    for (const [path, value] of patch.set) doc = { ...doc, [path]: value };
  };
  const steps = new Undo(() => doc as never, () => undefined, () => 0, slow);
  await Promise.all([1.1, 1.2, 1.3, 1.4, 1.5].map((zoom, at) =>
    new Promise(resolve => setTimeout(resolve, at * 2)).then(() => steps.set([["hero", { zoom, focalX: 0.5 }]], "Zoom"))));
  assert.equal(steps.steps.length, 1, "a drag is one step");
  assert.deepEqual(written.map(patch => (patch.set[0][1] as { zoom: number }).zoom), [1.1, 1.2, 1.3, 1.4, 1.5], "writes keep their order");
  assert.deepEqual(steps.steps[0].back.set, [["hero", { zoom: 1, focalX: 0.5 }]], "undo goes back to before the drag");
  // a second key changed while the first is in flight builds on it instead of the stale profile
  const first = steps.set([["hero", { zoom: 2, focalX: 0.5 }]], "Zoom");
  assert.deepEqual(steps.view("hero"), { zoom: 2, focalX: 0.5 });
  assert.equal(steps.view("hero.zoom"), 2);
  await first;
});

test("a write Go refuses leaves the undo and redo lists as they were", async () => {
  let fail = false;
  const steps = new Undo(() => ({}), () => undefined, () => 0, async () => { if (fail) throw new Error("boom"); });
  await steps.set([["a", 1]], "A");
  fail = true;
  await assert.rejects(steps.undo(), /boom/);
  assert.equal(steps.canUndo, true);
  assert.equal(steps.canRedo, false);
  await assert.rejects(steps.set([["b", 1]], "B"), /boom/);
  assert.deepEqual(steps.steps.map(step => step.label), ["A"], "a refused change is no step");
  fail = false;
  await steps.undo();
  fail = true;
  await assert.rejects(steps.redo(), /boom/);
  assert.equal(steps.canRedo, true);
  assert.equal(steps.canUndo, false);
});

test("the Show choice writes the preset and its parts, which are settings Go has", () => {
  assert.deepEqual(layoutPairs("minimal"), [["preset", "minimal"], ["blocks.epithets", false], ["blocks.telemetry", false], ["blocks.specs", true]]);
  assert.deepEqual(layoutPairs("full").map(([path]) => path), ["preset", "blocks.epithets", "blocks.telemetry", "blocks.specs"]);
});

test("a word left as it was writes nothing, a big-words list compares by its words", () => {
  assert.equal(unchanged("Ana", "Ana"), true);
  assert.equal(unchanged("Ana ", "Ana"), false);
  assert.equal(unchanged("a,  b", "a, b", true), true);
  assert.equal(unchanged("a, b, ", "a, b", true), true);
  assert.equal(unchanged("a, c", "a, b", true), false);
});

test("a scene design takes the pointer whatever figure the profile holds, and the classic view does not", () => {
  const project = (preset: string) => ({ card: { sticker: { enabled: true }, scene: { preset } } }) as never;
  const design = (preset: string) => ({ kind: "design", projectId: "0123456789ab", project: project(preset), video: null }) as never;
  assert.deepEqual(worldOf(design("dragon"), false), { world: true, dragon: true });
  assert.deepEqual(worldOf(design("pond"), false), { world: true, dragon: false });
  assert.deepEqual(worldOf(design("print"), false), { world: false, dragon: false });
  assert.deepEqual(worldOf(design("dragon"), true), { world: false, dragon: false });
  assert.deepEqual(worldOf({ kind: "classic" }, false), { world: false, dragon: false });
});

test("a pack shows once the card arrives, and a design shows only for the id it was read for", () => {
  const pack = { spec: { name: "Pack", card: {} } };
  const baked = card({ worn: { live: null }, badge: { design: pack } });
  assert.equal(faceFor(null, null).source.kind, "classic");
  assert.equal(faceFor(baked, null).source.kind, "pack");
  const wearing = card({ worn: { live: { id: "0123456789ab" } }, badge: { design: pack } });
  const project = { name: "Mine", card: {} } as never;
  assert.equal(faceFor(wearing, null).source.kind, "pack", "not read yet");
  assert.equal(faceFor(wearing, { id: "other", project, video: null }).source.kind, "pack");
  assert.equal(faceFor(wearing, { id: "0123456789ab", project, video: null }).name, "Mine");
  assert.equal(faceFor(wearing, { id: "0123456789ab", project: null, video: null }).source.kind, "pack", "a design gone");
});
