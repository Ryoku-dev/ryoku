import assert from "node:assert/strict";
import { test } from "node:test";
import { planOpen } from "./open-target.ts";

const id = "0123456789ab";

test("share/<id> shows Design, opens the design, then its Share dialog", () => {
  assert.deepEqual(planOpen("share", id, null), { place: "design", load: id, share: true, start: false });
  assert.deepEqual(planOpen("share", id, id), { place: "design", load: null, share: true, start: false });
});

test("plain share stays the Share place", () => {
  assert.deepEqual(planOpen("share", null, null), { place: "share", load: null, share: false, start: false });
});

test("submit/<id> opens the design in the Submit place", () => {
  assert.deepEqual(planOpen("submit", id, null), { place: "submit", load: id, share: false, start: false });
});

test("Design with no design and no target starts the remembered one, a targeted load does not", () => {
  assert.equal(planOpen("design", null, null).start, true);
  assert.equal(planOpen("design", id, null).start, false);
  assert.equal(planOpen("design", null, id).start, false);
  assert.equal(planOpen("create", null, null).start, false);
});
