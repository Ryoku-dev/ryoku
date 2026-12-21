import assert from "node:assert/strict";
import { test } from "node:test";
import type { Draft } from "../../shared/api/account.ts";
import { budget, cardConsentReady, draftFits, draftText, planeLine, sizeText } from "./submit.ts";

test("sizes read in whole kilobytes under a megabyte", () => {
  assert.equal(sizeText(0), "0 KB");
  assert.equal(sizeText(10), "1 KB");
  assert.equal(sizeText(2048), "2 KB");
  assert.equal(sizeText(3 * 1048576 + 400000), "3.4 MB");
  assert.equal(planeLine("art0", 1), "Art 1 · Still");
  assert.equal(planeLine("background", 60), "Background · 60 frames");
});

test("the motion budget names the heaviest plane only when it matters", () => {
  const base = { pixelLimit: 100, frames: { background: 60, frame: 1 } };
  assert.deepEqual(budget({ ...base, pixels: 40, heaviest: "background" }), { fraction: 0.4, over: false, near: false, hint: "Background uses the most while it moves" });
  assert.equal(budget({ ...base, pixels: 90, heaviest: "frame" }).near, true);
  assert.equal(budget({ ...base, pixels: 90, heaviest: "frame" }).hint, "Frame uses the most");
  assert.equal(budget({ ...base, pixels: 120, heaviest: "frame" }).over, true);
  assert.equal(budget({ pixelLimit: 0, frames: {}, pixels: 5 }).fraction, 0);
});

test("consent and draft rules", () => {
  assert.equal(cardConsentReady({ state: "signed_in", cardConsentReady: false, consent: { account: { accepted: true }, cards: { accepted: true } } }), false);
  assert.equal(cardConsentReady({ state: "signed_in", consent: { account: { accepted: true }, cards: { accepted: true } } }), true);
  assert.equal(cardConsentReady({ state: "signed_in", consent: { account: { accepted: true } } }), false);
  const draft = { kind: "design", files: [{ name: "design.json", bytes: 3, sha: "s" }], accountID: "a", cardID: "c", gate: "g", originalSha: "o", termsVersion: "t", attestationVersion: "v", nonce: "n" } as Draft;
  assert.equal(draftFits(draft, { state: "signed_in", accountID: "a", cardID: "c" }), true);
  assert.equal(draftFits(draft, { state: "signed_in", accountID: "a", cardID: "other" }), false);
  assert.equal(draftFits(null, { state: "signed_in" }), false);
  assert.match(draftText(draft), /^Prepared design · 1 files\nAccount a · card c\nGate g\nOriginal ZIP SHA-256 o\n/);
});
