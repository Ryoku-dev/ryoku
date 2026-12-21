// The harness's synthetic cloud (cloudn=N) must be points the Hub's own decoder accepts, one light each.
// Run: node --import ./src/qmljs/hook.mjs --test src/render/scenes/harness.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";
import * as Diorama from "@hub/components/about/scenes/Diorama.js";
import { syntheticCloud } from "./synthetic.ts";

test("syntheticCloud gives N points Cosmos.cloud decodes, the same every time", () => {
  for (const n of [1, 300, 2000, 4096]) {
    const data = syntheticCloud(n);
    assert.equal(data.length, n * 8);
    assert.equal(Diorama.draw("cloud", false, data).lights.length, n);
  }
  assert.equal(syntheticCloud(50), syntheticCloud(50));
  assert.equal(syntheticCloud(9999).length, 4096 * 8); // the decoder's own limit
});
