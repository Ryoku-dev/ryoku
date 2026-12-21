// What the splat presets draw, from the Hub's own generators: the cosmos' 2340 splats and the cloud's
// one splat per point, sized min(12, 2.1 * sqrt(4096 * 8 / length)) at scale 1.76 (Cosmos.js).
// Run: node --import ./src/qmljs/hook.mjs --test src/render/scenes/cosmos/cosmos.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";
import * as Diorama from "@hub/components/about/scenes/Diorama.js";

test("the cosmos is 2340 splats, the same by day and night in count", () => {
  assert.equal(Diorama.draw("cosmos", false).lights.length, 2340);
  assert.equal(Diorama.draw("cosmos", true).lights.length, 2340);
  assert.deepEqual(Diorama.draw("cosmos", true).lights, Diorama.draw("cosmos", true).lights);
});

test("the cloud is one splat per point, at the card's size and scale", () => {
  const n = 1000;
  const data = Buffer.alloc(n * 6, 90).toString("base64"); // 8 characters a point
  const { lights } = Diorama.draw("cloud", false, data);
  assert.equal(lights.length, n);
  const size = Math.min(12, 2.1 * Math.sqrt(4096 * 8 / data.length));
  assert.equal(lights[0][3], size);
  assert.equal(lights[0][0], (((90 << 16 | 90 << 8 | 90) >> 16) - 127.5) * 1.76);
  assert.equal(Diorama.draw("cloud", false, "not points").lights.length, 0);
});
