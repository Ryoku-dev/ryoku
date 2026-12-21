// The renderer core checked without a GPU: LayerItem's texel steps and outline ring,
// MultiEffect's blur plan, weights and mask edges, Qt's Fit for text, PlaneView's entries, the
// frame scheduler and clock, the loads a plane holds, a card view's fit, and the defects found
// while porting and in review (each test says which).
import * as Studio from "@hub/studio/editor/Studio.js";
import assert from "node:assert/strict";
import test, { type TestContext } from "node:test";
import * as THREE from "three";
import type { CardProfile } from "../../shared/api/card.ts";
import { blurPlan, blurWeights, maskEdges, PIECE, pieceMaterial, uvBox } from "./effect.ts";
import { outlineOffsets, rasterSize } from "./layer.ts";
import { createPlaneRenderer, planeEntries, qmlLayers } from "./planes.ts";
import { cssFont, fitText, fontReady, RELEASED, texels, typeface, webpBackground, type Metrics } from "./raster.ts";
import type { Layer, Project } from "../../shared/project.ts";
import { clock, framesDrawn, invalidate, onFrame, redraw, watchScale } from "./context.ts";
import type { CardCanvasProps, RenderContext } from "./types.ts";
import { cardState, fit, sceneKeysOn } from "./view.ts";

const close = (a: number, b: number, what: string, within = 1e-9) => assert.ok(Math.abs(a - b) < within, `${what}: ${a} vs ${b}`);

test("a vector is rasterised at twice its size in steps of 64, from 64 to 4096", () => {
  assert.deepEqual([1, 32, 33, 100, 2048, 5000].map(texels), [64, 64, 128, 256, 4096, 4096]);
});

test("the blur pads by 64 times one plus the multiplier and halves five times from half the padded size", () => {
  const plan = blurPlan(100, 50, 1);
  assert.equal(plan.padding, 128);
  assert.deepEqual(plan.outer, { width: 356, height: 306 });
  assert.deepEqual(plan.levels.map(l => [l.width, l.height]), [[184, 160], [92, 80], [46, 40], [23, 20], [11.5, 10]]);
  assert.deepEqual(plan.levels[0].offset, [2 / 184, 2 / 160]);
  assert.equal(blurPlan(10, 10, 0).padding, 64);
});

test("the blur's weights sum to one and keep the source alone at no blur", () => {
  for (const amount of [0, 0.3, 0.6, 1]) close(blurWeights(amount).reduce((a, b) => a + b), 1, `sum at ${amount}`);
  assert.deepEqual(blurWeights(0), [1, 0, 0, 0, 0, 0]);
  // a full blur leans on the two smallest levels
  const full = blurWeights(1);
  close(full[4], full[5], "levels 4 and 5");
  assert.ok(full[4] > full[3] && full[0] === 0);
});

test("LayerItem's mask (threshold 0.5, spread 1) is a smoothstep over the whole alpha", () => {
  const [a, b, c, d] = maskEdges(0.5, 1);
  close(a, 0.0001, "low edge", 1e-7);
  close(b, 1.0002, "high edge", 1e-7);
  assert.ok(c < 0 && d < 0, "the upper threshold never cuts");
});

test("uvBox maps a drawn rect into a texture whose top is its last row", () => {
  assert.deepEqual(uvBox({ x: 10, y: 20, width: 50, height: 40 }, { x: 0, y: 0, width: 100, height: 80 }), [0.1, 0.75, 0.5, -0.5]);
});

test("the outline is 8 to 24 copies a ring and up to three rings out to its width", () => {
  const thin = outlineOffsets(3);
  assert.equal(thin.length, 8);
  for (const o of thin) close(Math.hypot(o.x, o.y), 3, "thin ring");
  const wide = outlineOffsets(20);
  assert.equal(wide.length, 72);
  close(Math.hypot(wide[71].x, wide[71].y), 20, "outer ring");
  close(Math.hypot(wide[0].x, wide[0].y), 20 / 3, "inner ring");
  // each ring starts half a radian further round (LayerItem's angle)
  close(Math.atan2(wide[0].y, wide[0].x), 0.5, "first angle");
});

// a monospace face: every letter 0.6 of the size wide, ascent 0.8 and descent 0.2 of it
const mono: Metrics = {
  width: (text, size, spacing) => text.length * (size * 0.6 + spacing),
  ascent: size => size * 0.8,
  descent: size => size * 0.2,
};

test("text takes the largest whole size from 4 that fits its box, as Qt's Fit does", () => {
  assert.equal(fitText("abc", undefined, 0, 100, 50, mono).size, 50);
  assert.equal(fitText("abcdef", undefined, 0, 100, 50, mono).size, 27);
  assert.equal(fitText("ab\ncd", undefined, 0, 100, 50, mono).size, 25);
  assert.equal(fitText("a very long line of words", undefined, 0, 20, 50, mono).size, 4);
  // spacing is a share of the line height, added after every letter
  const spaced = fitText("ab", "left", 0.1, 100, 40, mono);
  assert.equal(spaced.spacing, 4);
  assert.equal(spaced.size, 40);
});

test("text lines centre in the box and sit left, right or centred", () => {
  const fit = fitText("ab\ncdef", "right", 0, 100, 40, mono);
  assert.equal(fit.size, 20);
  assert.deepEqual(fit.lines.map(l => l.x), [100 - 24, 100 - 48]);
  assert.deepEqual(fit.lines.map(l => l.baseline), [16, 36]);
  assert.deepEqual(fitText("ab", "left", 0, 100, 40, mono).lines[0].x, 0);
  assert.deepEqual(fitText("ab", undefined, 0, 100, 40, mono).lines[0].x, 26);
});

test("a text layer's face follows Lithic's roles unless it names its own", () => {
  const base = { font: "display", family: undefined, weight: undefined, italic: undefined } as unknown as Layer;
  assert.deepEqual(typeface(base, "lithic"), { family: "Geologica", weight: 700, italic: false });
  assert.deepEqual(typeface(base, "material"), { family: "Geologica", weight: 400, italic: false });
  assert.deepEqual(typeface({ ...base, font: "mono" }, "lithic"), { family: "Martian Mono", weight: 400, italic: false });
  assert.deepEqual(typeface({ ...base, family: "Inter", weight: 300, italic: true }, "fluent"), { family: "Inter", weight: 300, italic: true });
});

test("the face is asked for with a font the browser can parse", async () => {
  // the size was once written twice ("400 1px "Martian Mono" 100px"), the load failed and text
  // fell back to a serif
  const asked: string[] = [];
  const saved = globalThis.document;
  globalThis.document = { fonts: { load: async (font: string) => { asked.push(font); return []; } } } as unknown as Document;
  try {
    const face = { family: "Martian Mono", weight: 400, italic: false };
    assert.equal(fontReady(face, () => undefined), false);
    assert.deepEqual(asked, ['400 100px "Martian Mono"']);
    assert.equal(cssFont({ family: 'Odd "Name"', weight: 700, italic: true }, 12), 'italic 700 12px "Odd Name"');
  } finally {
    globalThis.document = saved;
  }
});

test("pieces draw both faces, so a mirrored or flipped layer is not culled", () => {
  assert.equal(pieceMaterial().side, THREE.DoubleSide);
});

const layer = (id: string, extra: Partial<Layer> = {}) => ({ id, plane: "art1", kind: "shape", visible: true, mirror: false, ...extra }) as Layer;

test("a plane draws its visible layers bottom first, each mirror copy just above its layer", () => {
  const project = { layers: [layer("a"), layer("b", { mirror: true }), layer("c", { visible: false }), layer("d", { plane: "art2" }), layer("e")] };
  assert.deepEqual(planeEntries(project, "art1").map(e => `${e.layer.id}${e.mirrored ? "'" : ""}`), ["a", "b", "b'", "e"]);
  assert.deepEqual(planeEntries(project, "emblem"), []);
  const own = { layers: [layer("q", { kind: "qml" }), layer("r", { kind: "qml", visible: false }), layer("s", { kind: "qml", plane: "emblem" })] };
  assert.deepEqual(qmlLayers(own).map(l => l.id), ["q", "s"]);
  assert.deepEqual(qmlLayers(own, "emblem").map(l => l.id), ["s"]);
});

// RIFF, WEBP, a VP8X chunk with `flags`, then an ANIM chunk with a background in B, G, R, A
function webp(flags: number, background: number[]): Uint8Array {
  const bytes = new Uint8Array(12 + 18 + 14);
  const put = (at: number, text: string) => [...text].forEach((c, i) => { bytes[at + i] = c.charCodeAt(0); });
  put(0, "RIFF");
  put(8, "WEBP");
  put(12, "VP8X");
  bytes[16] = 10;
  bytes[20] = flags;
  put(30, "ANIM");
  bytes[34] = 6;
  bytes.set(background, 38);
  return bytes;
}

test("an animated WebP without alpha starts on its background colour, as Qt's reader does", () => {
  assert.equal(webpBackground(webp(0x02, [0x10, 0x20, 0x30, 0xff])), "rgba(48, 32, 16, 1)");
  assert.equal(webpBackground(webp(0x12, [0x10, 0x20, 0x30, 0xff])), null, "with alpha it starts clear");
  assert.equal(webpBackground(webp(0x00, [0x10, 0x20, 0x30, 0xff])), null, "a still is not composited");
  assert.equal(webpBackground(new Uint8Array(8)), null);
});

test("a body's canvas starts at its silhouette and the pieces read nothing outside it", () => {
  // found in review: a clear texel round every canvas left a layer that fills the plane with
  // alpha 215 on the plane's outer pixels, where Qt has 255
  const whole = rasterSize(100, 50, 0, 256, 128);
  assert.deepEqual([whole.width, whole.height, whole.rect.x === 0, whole.rect.y === 0, whole.rect.width, whole.rect.height], [256, 128, true, true, 100, 50]);
  const lined = rasterSize(100, 50, 3, 256, 128);
  assert.deepEqual([lined.rect.x, lined.rect.y], [-3, -3]);
  assert.ok(lined.rect.width >= 106 && lined.rect.height >= 56, "the line's reach is cut");
  // so the outline's ring and a moved shadow find nothing past the edge, not its last texels
  assert.match(PIECE, /inside\(source, /);
  assert.match(PIECE, /inside\(mask, /);
});

// ---- pictures ----

// What a page gives the loads, counted: fetch, createImageBitmap, canvases and an ImageDecoder of
// four frames that, as Chromium's, closes at the first frame it cannot decode (`broken`)
interface Page { fetched: string[]; closed: number; decoded: number[]; missing: Set<string> }
function fakePage(t: TestContext, broken = -1): Page {
  const page: Page = { fetched: [], closed: 0, decoded: [], missing: new Set() };
  const names = ["fetch", "createImageBitmap", "ImageDecoder", "document"] as const;
  const saved = Object.fromEntries(names.map(name => [name, globalThis[name]]));
  Object.assign(globalThis, {
    fetch: async (url: string) => {
      page.fetched.push(url);
      const type = url.endsWith(".webp") ? "image/webp" : "image/png";
      return { ok: !page.missing.has(url), status: 404, blob: async () => ({ type, arrayBuffer: async () => new ArrayBuffer(32) }) };
    },
    createImageBitmap: async () => ({ close: () => { page.closed++; } }),
    ImageDecoder: class {
      shut = false;
      tracks = { ready: Promise.resolve(), selectedTrack: { frameCount: 4 } };
      async decode({ frameIndex }: { frameIndex: number }) {
        page.decoded.push(frameIndex);
        if (this.shut || frameIndex === broken) {
          this.shut = true;
          throw new DOMException("The frame did not decode.", "EncodingError");
        }
        return { image: { close: () => undefined } };
      }
      close() { this.shut = true; }
    },
    document: { createElement: () => ({ width: 0, height: 0, getContext: () => new Proxy({}, { get: () => () => undefined, set: () => true }) }) },
  });
  t.after(() => Object.assign(globalThis, saved));
  return page;
}
// a context whose renderer draws nothing: planes are laid out and loaded, never drawn
const nothing = new Proxy({}, { get: () => () => undefined }) as unknown as THREE.WebGLRenderer;
const context = (invalidate: () => void): RenderContext => ({
  renderer: nothing, dpr: 1, reducedMotion: false, motionScale: 1, style: "lithic", dark: true, colors: {},
  assetUrl: (id, name) => `studio://project/${id}/asset/${name}`, libraryUrl: id => `studio://library/${id}.svg`,
  appUrl: path => `studio://app/${path}`, invalidate,
});
// a background plane with one picture filling half of it
function pictured(src: string, frames: number): Project {
  const picture = {
    id: "pic", name: "pic", plane: "background", kind: "image", src, text: "", font: "", x: 0.5, y: 0.5, w: 0.5, h: 0.5,
    rotation: 0, skewX: 0, flipX: false, flipY: false, opacity: 1, color: "", outline: { width: 0, color: "#000000" },
    mirror: false, visible: true, locked: false, group: "", motion: [],
  };
  return { layers: [picture], loop: 2.4, assets: { [src]: { width: 48, height: 48, frames, durations: Array(frames).fill(250) } } } as unknown as Project;
}
// every promise the fakes made has settled
const settle = () => new Promise(done => setImmediate(done));

test("an animation whose next frame will not decode is ready and asks for nothing more", async t => {
  // found in review: the failed frame was asked for again on every frame, forever, and the
  // plane never became ready
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const page = fakePage(t, 1);
  let lands = 0;
  const planes = createPlaneRenderer(context(() => { lands++; }));
  t.after(() => planes.dispose());
  const project = pictured("00000000000000b1.webp", 4);
  // at 0.3 s the picture shows its frame 1
  const draw = () => planes.plane(project, "p1", "background", 0.3, 63, 88);
  draw();
  await settle();
  assert.equal(planes.ready(), false);
  draw();
  await settle();
  draw();
  assert.equal(planes.ready(), true, "a broken animation never became ready");
  const asked = page.decoded.length, landed = lands;
  draw();
  draw();
  await settle();
  assert.equal(page.decoded.length, asked, "a frame was asked for again");
  assert.equal(lands, landed, "a frame was drawn again at rest");
});

test("a plane lets go of a picture it stops showing, which closes a moment later", async t => {
  // found in review: every picture stayed open for the window's life, and a failed one stayed
  // failed
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const page = fakePage(t);
  const planes = createPlaneRenderer(context(() => undefined));
  t.after(() => planes.dispose());
  const shown = pictured("00000000000000c1.png", 1), empty = { ...shown, layers: [] };
  const url = "studio://project/p2/asset/00000000000000c1.png";
  const draw = (project: Project) => planes.plane(project, "p2", "background", 0, 63, 88);
  draw(shown);
  await settle();
  draw(shown);
  t.mock.timers.tick(RELEASED * 2);
  assert.equal(page.closed, 0, "a picture closed while a plane showed it");
  // the layer goes, and comes back before the moment is over: nothing loads again
  draw(empty);
  t.mock.timers.tick(RELEASED - 1);
  draw(shown);
  t.mock.timers.tick(RELEASED);
  assert.deepEqual([page.fetched.length, page.closed], [1, 0]);
  // gone for good: it closes, and showing it again loads it again
  draw(empty);
  t.mock.timers.tick(RELEASED);
  assert.equal(page.closed, 1);
  page.missing.add(url);
  draw(shown);
  await settle();
  assert.equal(page.fetched.length, 2);
  // a failed picture stays failed while it is shown, and is tried again once it was let go
  draw(shown);
  await settle();
  assert.equal(page.fetched.length, 2, "a failed picture was fetched again while shown");
  page.missing.delete(url);
  planes.dispose();
  t.mock.timers.tick(RELEASED);
  draw(shown);
  await settle();
  draw(shown);
  assert.equal(page.fetched.length, 3);
  assert.equal(planes.ready(), true);
});

// ---- the frame scheduler and the clock ----

// requestAnimationFrame as a page has it, run by hand; what is left runs when the test ends, so
// the next test can ask for frames again
function frames(t: TestContext) {
  const queue: FrameRequestCallback[] = [];
  const saved = globalThis.requestAnimationFrame;
  globalThis.requestAnimationFrame = callback => queue.push(callback);
  const run = (now: number) => { for (const callback of queue.splice(0)) callback(now); };
  t.after(() => {
    run(1e9);
    globalThis.requestAnimationFrame = saved;
  });
  return { run, pending: () => queue.length };
}

test("a view draws when it starts and when asked, and nothing draws at rest", t => {
  const raf = frames(t);
  const drawn: string[] = [];
  const a = () => { drawn.push("a"); }, b = () => { drawn.push("b"); };
  const stops = [onFrame(a), onFrame(b)];
  t.after(() => stops.forEach(stop => stop()));
  raf.run(16);
  assert.deepEqual(drawn, ["a", "b"]);
  assert.equal(raf.pending(), 0, "a frame asked for at rest");
  const counted = framesDrawn();
  redraw(b);
  raf.run(32);
  invalidate();
  raf.run(48);
  assert.deepEqual(drawn.slice(2), ["b", "a", "b"], "redraw is one view's, invalidate every view's");
  assert.equal(framesDrawn(), counted + 2);
  stops[0]();
  invalidate();
  raf.run(64);
  assert.deepEqual(drawn.slice(5), ["b"], "a stopped view drew");
  assert.equal(raf.pending(), 0);
});

test("views that play show one moment, and a frame nobody plays in stops the clock", t => {
  const raf = frames(t);
  let playing = true;
  const play = (into: number[]) => {
    const draw = (now: number) => {
      if (!playing) return;
      into.push(clock(now));
      redraw(draw);
    };
    return onFrame(draw);
  };
  const a: number[] = [], b: number[] = [];
  const stops = [play(a), play(b)];
  for (const now of [1000, 1016, 1032, 2000]) raf.run(now);
  assert.deepEqual(a, b);
  close(a[2] - a[0], 0.032, "the clock follows the frames", 1e-9);
  close(a[3] - a[2], 0.1, "a long frame moves it 0.1 s at most", 1e-9);
  // paused for a frame: playing again goes on from the same moment
  playing = false;
  raf.run(3000);
  playing = true;
  invalidate();
  raf.run(9000);
  assert.equal(a[4], a[3]);
  stops.forEach(stop => stop());
});

test("a view that throws leaves the others drawn", t => {
  // found in review: the error once skipped every later view of that frame
  const raf = frames(t);
  const reported: unknown[] = [];
  const saved = globalThis.reportError;
  globalThis.reportError = error => { reported.push(error); };
  t.after(() => { globalThis.reportError = saved; });
  const drawn: string[] = [];
  const stops = [onFrame(() => { throw new Error("broken view"); }), onFrame(() => { drawn.push("b"); })];
  raf.run(16);
  stops.forEach(stop => stop());
  assert.deepEqual(drawn, ["b"]);
  assert.equal((reported[0] as Error).message, "broken view");
});

test("a new screen scale reaches the context and draws every view again", t => {
  // found in review: a view's size in CSS px stays, so only its resize observer once answered
  const raf = frames(t);
  const saved = { matchMedia: globalThis.matchMedia, devicePixelRatio: globalThis.devicePixelRatio };
  const asked: string[] = [], changes: (() => void)[] = [];
  globalThis.devicePixelRatio = 1;
  globalThis.matchMedia = (query: string) => {
    asked.push(query);
    return { addEventListener: (_type: string, change: () => void) => changes.push(change) } as unknown as MediaQueryList;
  };
  t.after(() => Object.assign(globalThis, saved));
  const ctx = { dpr: 1 } as RenderContext;
  watchScale(ctx);
  const seen: number[] = [];
  const stop = onFrame(() => { seen.push(ctx.dpr); });
  raf.run(16);
  globalThis.devicePixelRatio = 2;
  changes.shift()!();
  raf.run(32);
  stop();
  assert.deepEqual(seen, [1, 2]);
  assert.deepEqual(asked, ["(resolution: 1dppx)", "(resolution: 2dppx)"]);
});

// ---- a card view ----

test("a focused plane is drawn at its own aspect and no finer than its bake", () => {
  // found in review: the view once fitted the plane's box on the card, so a Free canvas design's
  // 1120 x 780 art planes showed twice too tall
  for (const name of ["background", "art1", "frame", "emblem"] as const) {
    const size = Studio.planeSize(name)!;
    const at = fit(name, null, 600, 600, 1);
    close(at.w / at.h, size.width / size.height, `${name} aspect`, 0.01);
    assert.equal(at.scale, Math.min(600 / size.width, 600 / size.height));
  }
  const art = fit("art1", null, 600, 600, 1);
  assert.deepEqual([art.w, art.h, art.left, Math.round(art.top)], [600, 418, 0, 91]);
  assert.deepEqual([fit("art1", null, 2000, 2000, 2).w, fit("art1", null, 2000, 2000, 2).h], [1120, 780]);
  // an explicit view counts in the focused plane's units, as the editor's stage does
  const zoomed = fit("emblem", { zoom: 2, x: 100, y: 50 }, 300, 300, 1);
  assert.deepEqual([zoomed.left, zoomed.top, zoomed.scale, zoomed.w], [-200, -100, 2, 512]);
  const card = fit(null, null, 315, 880, 2);
  assert.deepEqual([card.size.width, card.size.height, card.scale, card.top, card.w, card.h], [630, 880, 0.5, 220, 630, 880]);
});

test("a bleeding view draws the card's margin and keeps the card where it was", () => {
  const plain = fit(null, null, 315, 880, 2), bled = fit(null, null, 315, 880, 2, true);
  assert.deepEqual([bled.left, bled.top, bled.scale], [plain.left, plain.top, plain.scale]);
  assert.deepEqual([bled.margin, bled.extent], [{ x: 32, y: 200 }, { width: 694, height: 1280 }]);
  assert.deepEqual([bled.w, bled.h], [694, 1280]);
  // a focused plane never bleeds
  assert.deepEqual(fit("art1", null, 600, 600, 1, true).margin, { x: 0, y: 0 });
});

test("a view hands the card this machine's card and the editor's pin, and never captures", () => {
  // found in review: the view once drew every card with no profile and no pin; the contract
  // carries them, so a host passes them as props
  const profile = { facts: {} } as unknown as CardProfile;
  const props: CardCanvasProps = { source: { kind: "classic" }, profile, editingPin: true, previewPin: true, playing: true, turn: 1 };
  const state = cardState(props, 1.5, null, { x: 0.2, y: -0.1 });
  assert.equal(state.profile, profile);
  assert.deepEqual([state.editingPin, state.previewPin, state.capturing, state.playing, state.turn, state.seconds], [true, true, false, true, 1, 1.5]);
  assert.deepEqual(state.tilt, { x: 0.2, y: -0.1 });
  const bare = cardState({ source: { kind: "classic" } }, 0, null, { x: 0, y: 0 });
  assert.deepEqual([bare.profile, bare.editingPin, bare.previewPin], [null, false, false]);
});

test("arrows and Space go to the scene only while a world plays on the front and may be turned (G2)", () => {
  const on = { source: { kind: "design" }, sceneKeys: true, interactive: true, playing: true } as unknown as CardCanvasProps;
  assert.equal(sceneKeysOn(on, true), true);
  assert.equal(sceneKeysOn({ ...on, sceneKeys: false }, true), false, "the edit view keeps them");
  assert.equal(sceneKeysOn(on, false), false, "no world: the page keeps Space");
  assert.equal(sceneKeysOn({ ...on, playing: false }, true), false, "paused");
  assert.equal(sceneKeysOn({ ...on, turn: 1 }, true), false, "the back");
  assert.equal(sceneKeysOn({ ...on, interactive: false }, true), false);
});
