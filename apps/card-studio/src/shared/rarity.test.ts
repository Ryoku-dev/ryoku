import assert from "node:assert/strict";
import { test } from "node:test";
import type { CardFacts } from "./api/card.ts";
import { asSent, rarityOf, tierName } from "./rarity.ts";
import { Rarity } from "./studio/index.ts";

const facts = { threads: 16, cpu: "Ryzen 7 5700X", ramGb: 16, gpu: "NVIDIA GeForce RTX 3060 Laptop GPU", gpu2: "", displays: [{ name: "A", width: 1920, height: 1080, refresh: 60 }],
  refresh: 60, width: 1920, refreshRate: 60, displayWidth: 1920, strongestGpu: "NVIDIA GeForce RTX 3060 Laptop GPU", graphicsClass: 3, builtInBeside: false } as unknown as CardFacts;

test("rarity comes from the card's own facts through the Hub's registry", () => {
  const rarity = rarityOf(facts);
  assert.equal(rarity.points, rarity.parts.reduce((sum, part) => sum + part.points, 0));
  assert.equal(tierName(rarity.tier), rarity.tier.name);
  assert.ok(rarity.level >= 0);
});

test("Compare reads this machine the way a friend's binder reads its card", () => {
  // the code carries the short GPU name, so both sides of a comparison must
  assert.equal(asSent(facts).gpu, "RTX 3060");
  const received = { threads: 16, ramGb: 16, refresh: 60, width: 1920, gpuClass: 3, igpu: false, gpu: "RTX 3060" };
  assert.equal(Rarity.of(asSent(facts)).points, Rarity.of(received).points);
});
