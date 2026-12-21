import assert from "node:assert/strict";
import { test } from "node:test";
import { railTarget, type RailFacts } from "./rail.ts";

const id = "0123456789ab", other = "ba9876543210";
const facts = (open: RailFacts["open"], worn: Awaited<ReturnType<RailFacts["worn"]>> | Error): RailFacts =>
  ({ open, worn: () => worn instanceof Error ? Promise.reject(worn) : Promise.resolve(worn) });

test("the rail's Share opens the open design's share dialog when it has a video", async () => {
  assert.deepEqual(await railTarget("share", facts({ id, video: true }, { worn: null, video: false })), { section: "share", project: id });
});

test("the rail's Share opens the worn design's share dialog when only it has a video", async () => {
  assert.deepEqual(await railTarget("share", facts({ id, video: false }, { worn: { id: other }, video: true })), { section: "share", project: other });
  assert.deepEqual(await railTarget("share", facts({ id: null, video: false }, { worn: { id: other }, video: true })), { section: "share", project: other });
});

test("the rail's Share stays the Share place without a video, or when worn cannot be read", async () => {
  const place = { section: "share", project: null };
  assert.deepEqual(await railTarget("share", facts({ id, video: false }, { worn: { id: other }, video: false })), place);
  assert.deepEqual(await railTarget("share", facts({ id: null, video: true }, new Error("no hub"))), place);
});

test("another place is only itself", async () => {
  assert.deepEqual(await railTarget("design", facts({ id, video: true }, { worn: { id: other }, video: true })), { section: "design", project: null });
});
