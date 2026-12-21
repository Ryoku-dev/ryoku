import assert from "node:assert/strict";
import { test } from "node:test";
import { StudioError } from "../../shared/bridge.ts";
import type { CardFacts } from "../../shared/api/card.ts";
import { explainer, rarityOf, refusal, result, tierName } from "./share.ts";

test("Go's errors become CardShare's sentences", () => {
  assert.match(refusal("save", new Error("write: no space left on device"), "~/Pictures"), /disk is full/);
  assert.match(refusal("copy", new Error("wl-copy: exit status 1"), "~/Pictures"), /clipboard/);
  assert.match(refusal("save", new Error("open /x: permission denied"), "~/Pictures"), /not allowed to write in ~\/Pictures/);
  assert.match(refusal("save", new Error("open /x: no such file or directory"), "~/Imágenes"), /^~\/Imágenes is not there/);
  assert.match(refusal("save", new Error("the video changed"), "~"), /video changed/);
  assert.match(refusal("save", new Error("picture exceeds the size limit"), "~"), /too large/);
  assert.match(refusal("save", new Error("???"), "~"), /could not be made/);
  assert.match(refusal("save", new StudioError("x", "timeout"), "~"), /took too long/);
  assert.match(refusal("save", new StudioError("x", "missing"), "~"), /card tool is missing/);
  // the refusals main raises itself already are sentences
  assert.equal(refusal("save", new StudioError("Share a video as the original PNG.", "input"), "~"), "Share a video as the original PNG.");
});

test("the result line for each kind of share", () => {
  assert.equal(result("png", "save", true, "~/Pictures/a.png"), "Saved to ~/Pictures/a.png");
  assert.match(result("png", "copy", true, ""), /^PNG file copied. Send it as an attachment/);
  assert.match(result("gif", "copy", true, ""), /^GIF file copied/);
  assert.match(result("png", "copy", false, ""), /^Picture copied. Send the original/);
  assert.match(result("gif", "copy", false, ""), /^GIF copied. It moves in chat/);
  assert.match(result("sticker", "copy", true, ""), /^Picture copied/);
  assert.match(result("card", "copy", true, ""), /^Playable file copied/);
});

test("the explainer follows the worn design", () => {
  assert.doesNotMatch(explainer(true, true) + explainer(false, true), /video, its sound|music clip/);
  assert.match(explainer(true, true), /original PNG/);
  assert.match(explainer(false, true), /Binder verifies the signature/);
  assert.match(explainer(false, false), /collect your classic card/);
});

test("rarity comes from the card's own facts through the Hub's registry", () => {
  const facts = { threads: 16, cpu: "Ryzen 7 5700X", ramGb: 16, gpu: "NVIDIA GeForce RTX 3060", gpu2: "", displays: [{ name: "A", width: 1920, height: 1080, refresh: 60 }], refresh: 60, width: 1920 } as unknown as CardFacts;
  const rarity = rarityOf(facts);
  assert.equal(rarity.points, rarity.parts.reduce((sum, part) => sum + part.points, 0));
  assert.equal(tierName(rarity.tier), rarity.tier.name);
  assert.ok(rarity.level >= 0);
});
