// The shared badge state against a fake window.studio: each job answers with the status after
// it, a failed check keeps its report, one job runs at a time, and the switch's wish survives a
// failure so Retry knows what to ask again.
import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";
import * as badge from "./store.ts";

type Reply = { ok: true; value: unknown } | { ok: false; error: { kind: string; message: string; data?: unknown } };
let calls: { channel: string; payload: unknown }[] = [];
let answer: (channel: string, payload: unknown) => Reply | Promise<Reply>;
beforeEach(() => {
  calls = [];
  badge.reset();
  answer = () => ({ ok: true, value: { result: {}, status: { online: true } } });
  (globalThis as { window?: unknown }).window = { studio: { invoke: async (channel: string, payload: unknown) => { calls.push({ channel, payload }); return answer(channel, payload); }, on: () => () => {} } };
});

test("a job stores the status that follows it and its own message", async () => {
  assert.equal(await badge.unwear(), true);
  assert.deepEqual(calls[0], { channel: "studio:badge:job", payload: { action: "unwear" } });
  assert.equal(badge.snapshot().status?.online, true);
  assert.match(badge.snapshot().message, /classic look/);
  assert.equal(badge.snapshot().job, "");
});

test("a failed design check keeps its report, and the words are readable", async () => {
  answer = () => ({ ok: false, error: { kind: "refusal", message: "design needs changes", data: { ok: false, files: [], bytes: 0, errors: ["no design.json"] } } });
  assert.equal(await badge.check("/x"), false);
  const state = badge.snapshot();
  assert.deepEqual(state.checked?.errors, ["no design.json"]);
  assert.equal(state.errorFrom, "check");
  assert.equal(badge.words(new Error("dial tcp: no such host")), "Ryoku's servers could not be reached. Check your connection and try again.");
  assert.equal(badge.words(new Error("card service refused the card: too big")), "Ryoku's card service refused your card: too big");
});

test("one job at a time", async () => {
  let release!: () => void;
  answer = () => new Promise<Reply>(done => { release = () => done({ ok: true, value: { result: {}, status: {} } }); });
  const first = badge.unwear();
  await new Promise(done => setTimeout(done, 5));
  assert.equal(await badge.retire(), false);
  release();
  assert.equal(await first, true);
  assert.equal(calls.length, 1);
});

test("the switch remembers what was asked when the change fails, and clears it when it works", async () => {
  answer = () => ({ ok: false, error: { kind: "error", message: "boom" } });
  await badge.setOnline(false);
  assert.equal(badge.snapshot().wanted, false);
  assert.equal(badge.snapshot().errorFrom, "online");
  answer = () => ({ ok: true, value: { result: {}, status: { online: false } } });
  await badge.setOnline(false);
  assert.equal(badge.snapshot().wanted, null);
  assert.equal(badge.snapshot().error, "");
});

test("a status read keeps the newest answer, and a later good read clears its own error", async () => {
  answer = () => ({ ok: false, error: { kind: "timeout", message: "timed out" } });
  await badge.refresh(true);
  assert.equal(badge.snapshot().errorFrom, "status");
  assert.equal(badge.snapshot().loaded, true);
  answer = () => ({ ok: true, value: { online: false } });
  await badge.refresh();
  assert.equal(badge.snapshot().error, "");
  assert.deepEqual(calls.map(call => call.payload), [{ fresh: true }, { fresh: false }]);
});

// BadgeTab.qml's "Preview on my card" and "Clear preview": a checked folder or a fetched submitted
// design is shown on Your card until it is cleared or worn
const spec = { name: "Fox", badge: { emblem: "e.png" }, card: { art: [] } };
const reply = (result: unknown): Reply => ({ ok: true, value: { result, status: {} } });

test("a checked folder is previewed at once, can be cleared and switched back, and wearing ends it", async () => {
  answer = () => reply({ ok: true, files: [], bytes: 1, design: spec });
  await badge.check("/x");
  let state = badge.snapshot();
  assert.equal(state.previewing, true);
  assert.equal(badge.previewFace(state)?.name, "Fox");
  assert.deepEqual(badge.previewFace(state)?.source, { kind: "pack", spec, base: "preview", revision: state.candidate!.revision });
  badge.setPreview(false);
  assert.equal(badge.previewFace(badge.snapshot()), null);
  badge.setPreview(true);
  assert.equal(badge.snapshot().previewing, true);
  await badge.wear("/x");
  assert.equal(badge.snapshot().previewing, false);
  assert.equal(badge.snapshot().candidate?.name, "Fox");
});

test("a failed check drops the earlier preview, and no design means nothing to turn on", async () => {
  badge.setPreview(true);
  assert.equal(badge.snapshot().previewing, false);
  answer = () => reply({ ok: true, files: [], bytes: 1, design: spec });
  await badge.check("/x");
  const first = badge.snapshot().candidate!.revision;
  answer = () => ({ ok: false, error: { kind: "refusal", message: "no", data: { ok: false, files: [], bytes: 0, errors: ["no design.json"] } } });
  await badge.check("/y");
  assert.equal(badge.snapshot().previewing, false);
  assert.equal(badge.snapshot().candidate, null);
  answer = () => reply({ ok: true, files: [], bytes: 1, design: spec });
  await badge.check("/x");
  assert.notEqual(badge.snapshot().candidate!.revision, first, "a reload never reuses the old pictures");
});

test("a fetched submitted design is previewed and never worn", async () => {
  answer = () => reply({ dir: "/cache/abc", design: spec });
  await badge.fetchPending("abc");
  assert.equal(badge.snapshot().previewing, true);
  assert.equal(badge.snapshot().candidate?.name, "Fox");
  assert.match(badge.snapshot().message, /Preview only/);
  assert.ok(calls.every(call => (call.payload as { action: string }).action !== "wear"));
});
