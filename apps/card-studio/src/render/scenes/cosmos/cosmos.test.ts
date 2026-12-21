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

// The web part: additive batch, rebuilt on new pieces, with the node's drift and tilt.
import * as THREE from "three";
import type { SceneState } from "../../core/types.ts";
import { createRig } from "../_world/rig.ts";
import type { World } from "../_world/world.ts";
import { qtAdditive } from "../_world/qt.ts";
import { splats } from "./splats.ts";

const state = (over: Partial<SceneState> = {}): SceneState => ({
  seconds: 0, phase: 1, yaw: 0, pitch: 0, zoom: 1, opening: 0, ripple: 0, touch: { x: 0.5, y: 0.5 },
  ground: { x: 0, y: 0 }, grabbed: -1, bend: 0, releaseBend: 0, night: false, wind: 0.28, amount: 0.84,
  reducedMotion: false, ...over,
});
function make(preset: string, pieces: ReturnType<typeof Diorama.draw>) {
  const rig = createRig(2);
  const scene = new THREE.Scene();
  const world = { preset, scene, lens: rig.lens, width: 630, height: 880, pieces } as unknown as World;
  return { scene, world, part: splats(preset === "cloud")(world) };
}
const batch = (scene: THREE.Scene) => scene.children[0].children[0] as THREE.InstancedMesh;

test("the splats are one additive batch with no depth write, rebuilt when the pieces change", () => {
  const { scene, world, part } = make("cosmos", Diorama.draw("cosmos", false));
  part.frame!(state());
  const first = batch(scene);
  assert.equal(first.count, 2340);
  const m = first.material as THREE.ShaderMaterial;
  assert.equal(m.depthWrite, false);
  assert.equal(m.blending, qtAdditive.blending);
  part.frame!(state());
  assert.equal(batch(scene), first);
  (world as { pieces: unknown }).pieces = Diorama.draw("cosmos", true);
  part.frame!(state());
  assert.notEqual(batch(scene), first);
  assert.equal(scene.children[0].children.length, 1);
});

test("the cosmos tilts and drifts with the wind; the cloud only drifts", () => {
  const cosmos = make("cosmos", Diorama.draw("cosmos", false));
  cosmos.part.frame!(state());
  const node = cosmos.scene.children[0];
  assert.equal(node.position.y, 124);
  assert.equal(node.position.x, 0.28 * 16 * (1 - Math.cos(1)));
  assert.notEqual(node.rotation.z, 0);
  const cloud = make("cloud", Diorama.draw("cloud", false, Buffer.alloc(60, 90).toString("base64")));
  cloud.part.frame!(state());
  assert.equal(cloud.scene.children[0].rotation.z, 0);
  assert.equal((batch(cloud.scene).material as THREE.ShaderMaterial).uniforms.imported.value, true);
});
