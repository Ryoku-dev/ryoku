// Run: node --import ./src/qmljs/hook.mjs --test src/render/scenes/aurora/geometry.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";
import * as THREE from "three";
import { fieldGeometry, haloGeometry } from "./geometry.ts";

test("the field is 176 quads a side in XZ, each cut along Qt's diagonal", () => {
  const g = fieldGeometry();
  const pos = g.attributes.position, index = g.index!.array;
  assert.equal(index.length, 176 * 176 * 6);
  assert.ok(pos.array.every((_, i) => i % 3 !== 1 || Math.abs(pos.array[i]) < 1e-6), "flat at y 0");
  const ref = new THREE.PlaneGeometry(1500, 1500, 176, 176).index!.array;
  // three cuts a-b-d / b-c-d; Qt's triangles share a-c instead
  const [a, b, c, d] = [ref[0], ref[1], ref[4], ref[2]];
  assert.deepEqual([...index.slice(0, 6)], [a, b, c, a, c, d]);
  for (let i = 0; i < index.length; i += 6) assert.ok(index[i] === index[i + 3] && index[i + 2] === index[i + 4], `quad ${i / 6} shares a-c`);
});

test("a halo lies flat in XZ and its radius steps 13 per halo", () => {
  for (const i of [0, 1, 2]) {
    const g = haloGeometry(i);
    g.computeBoundingBox();
    const box = g.boundingBox!;
    const r = 96 + 13 * i, tube = i === 1 ? 1.4 : 0.65;
    assert.ok(box.max.y > 0.5 * tube && box.max.y <= tube + 1e-3 && box.min.y >= -tube - 1e-3, `halo ${i} thickness is along y`);
    assert.ok(Math.abs(box.max.x - (r + tube)) < 1e-3, `halo ${i} radius`);
  }
});
