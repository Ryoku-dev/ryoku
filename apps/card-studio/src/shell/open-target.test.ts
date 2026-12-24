import assert from "node:assert/strict";
import { test } from "node:test";
import { planOpen } from "./open-target.ts";

const id = "0123456789ab";

test("share/<id> shows Design and leaves the opening to its Share dialog", () => {
  assert.deepEqual(planOpen("share", id, null), { place: "design", load: null, share: true, start: false });
  assert.deepEqual(planOpen("share", id, id), { place: "design", load: null, share: true, start: false });
});

test("plain share shares the worn card over Your card", () => {
  assert.deepEqual(planOpen("share", null, id), { place: "current", load: null, share: true, start: false });
});

test("Design with no design and no target starts the remembered one, a targeted load does not", () => {
  assert.equal(planOpen("design", null, null).start, true);
  assert.equal(planOpen("design", id, null).start, false);
  assert.equal(planOpen("design", null, id).start, false);
  assert.equal(planOpen("create", null, null).start, false);
});
