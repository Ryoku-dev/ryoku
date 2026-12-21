// The moving face: which frames a moment needs, the crossfade, the thumbnail underlay, and when the
// placeholder shows. The browser's decoder is faked: one frame is an object with a close().
import assert from "node:assert/strict";
import test from "node:test";
import type { RenderContext } from "../core/types.ts";
import { failure, frameAt, moving } from "./moving.ts";

test("frame choice is the second times fps, wrapping at the frame count", () => {
  assert.deepEqual(frameAt(0, 12, 72), { a: 0, b: 1, mix: 0 });
  const x = frameAt(1.25, 12, 72);
  assert.equal(x.a, 15); assert.equal(x.b, 16); assert.ok(Math.abs(x.mix) < 1e-9);
  const y = frameAt(1.3, 12, 72);
  assert.equal(y.a, 15); assert.ok(Math.abs(y.mix - .6) < 1e-9);
  assert.deepEqual(frameAt(71.5 / 12, 12, 72).b, 0);
  assert.equal(frameAt(6, 12, 72).a, 0);
  assert.equal(frameAt(-3, 12, 72).a, 0);
});

test("the placeholder note shows for a failed render or an unreadable one, not while waiting", () => {
  const face = { url: "studio://face/x", fps: 12, frames: 4, loop: 1 };
  assert.equal(failure(undefined, false), "");
  assert.equal(failure(null, false), "");
  assert.equal(failure(face, false), "");
  assert.equal(failure({ failed: "no qs" }, false), "no qs");
  assert.notEqual(failure(face, true), "");
});

class Fake { closed = false; index: number; constructor(index: number) { this.index = index; } close() { this.closed = true; } }
const g = globalThis as unknown as Record<string, unknown>;
const saved = { fetch: g.fetch, ImageDecoder: g.ImageDecoder, createImageBitmap: g.createImageBitmap };
const made: Fake[] = [];
function fake(options: { thumb?: boolean } = {}) {
  g.fetch = async (url: string) => url.endsWith("thumb.png") && !options.thumb ? { ok: false } : { ok: true, arrayBuffer: async () => new ArrayBuffer(1), blob: async () => ({}) };
  g.createImageBitmap = async () => ({ thumb: true, close() {} });
  g.ImageDecoder = class {
    tracks = { ready: Promise.resolve(), selectedTrack: { frameCount: 6 } };
    async decode({ frameIndex }: { frameIndex: number }) { const f = new Fake(frameIndex); made.push(f); return { image: f }; }
    close() {}
  };
}
const settle = () => new Promise(r => setTimeout(r, 10));
const pen = () => {
  const calls: unknown[][] = [];
  return { calls, p: { drawImage: (...a: unknown[]) => calls.push(a), globalAlpha: 1 } as unknown as CanvasRenderingContext2D };
};
const ctx = () => ({ invalidate() {} }) as unknown as RenderContext;
const face = { url: "studio://face/aaaaaaaaaaaa/" + "0".repeat(32) + ".webp", fps: 12, frames: 6, loop: .5 };
test.after(() => Object.assign(g, saved));

test("the thumbnail is the underlay until a frame lands, then the frame by time, faded by the fraction", async () => {
  fake({ thumb: true });
  const m = moving(ctx());
  m.layer(face, "studio://project/aaaaaaaaaaaa/thumb.png", 0);
  await settle();
  let drawn = pen();
  m.layer(face, "studio://project/aaaaaaaaaaaa/thumb.png", 0).paint(drawn.p);
  assert.equal(drawn.calls.length, 1);
  assert.deepEqual((drawn.calls[0][0] as { thumb: boolean }).thumb, true);
  await settle();
  // 0.3 s at 12 fps is frame 3 and a 0.6 fade into frame 4
  m.layer(face, "", .3);
  await settle();
  const layer = m.layer(face, "", .3);
  drawn = pen();
  layer.paint(drawn.p);
  assert.equal((drawn.calls[0][0] as Fake).index, 3);
  assert.equal((drawn.calls[1][0] as Fake).index, 4);
  assert.equal(m.pending(face), false);
  m.end(); m.dispose();
});

test("only a few frames stay resident, and an unused face is freed", async () => {
  fake();
  made.length = 0;
  const m = moving(ctx());
  for (let i = 0; i < 6; i++) { m.layer(face, "", i / 12); await settle(); m.layer(face, "", i / 12); await settle(); m.end(); }
  const open = made.filter(f => !f.closed);
  assert.ok(open.length <= 3, `${open.length} frames open`);
  m.layer(null, "", 0); m.end();
  assert.ok(made.every(f => f.closed));
  m.dispose();
});

test("a missing render file is broken, so the placeholder can say so", async () => {
  g.fetch = async () => ({ ok: false });
  const m = moving(ctx());
  m.layer(face, "", 0);
  await settle();
  assert.equal(m.broken(face), true);
  assert.equal(m.pending(face), false);
  m.dispose();
});

test("a face freed while its render is still fetching leaves no decoder behind", async () => {
  fake();
  let opened = 0;
  g.ImageDecoder = class { constructor() { opened++; } tracks = { ready: Promise.resolve(), selectedTrack: { frameCount: 6 } }; close() {} };
  const m = moving(ctx());
  m.layer(face, "", 0);
  m.end(); m.end(); // a frame that did not use the layer frees the entry before the fetch lands
  await settle();
  assert.equal(opened, 0);
});

test("the thumbnail is fetched again when the face revision changes", async () => {
  fake({ thumb: true });
  let fetched = 0;
  const base = g.fetch as (u: string) => Promise<unknown>;
  g.fetch = (u: string) => { if (u.endsWith("thumb.png")) fetched++; return base(u); };
  const m = moving(ctx());
  const url = "studio://project/aaaaaaaaaaaa/thumb.png";
  m.layer(face, url, 0); await settle();
  m.layer(face, url, 0);
  assert.equal(fetched, 1);
  m.layer({ ...face, url: face.url.replace(/0+\.webp$/, "1.webp") }, url, 0); await settle();
  assert.equal(fetched, 2);
});

test("the thumbnail stays drawn while the next one loads, so the card never blinks empty", async () => {
  fake({ thumb: true });
  const m = moving(ctx());
  const url = "studio://project/aaaaaaaaaaaa/thumb.png";
  m.layer(null, url, 0); await settle();
  // the face arrives: its frames and the thumbnail for its revision are both still loading
  const drawn = pen();
  m.layer(face, url, 0).paint(drawn.p);
  assert.equal(drawn.calls.length, 1, "the earlier thumbnail is still drawn");
  assert.equal((drawn.calls[0][0] as { thumb: boolean }).thumb, true);
  m.dispose();
});
