// The grove part without a GPU: Grove.qml's joints, branchAt, the flakes and the crown batches.
// Run: node --import ./src/qmljs/hook.mjs --test src/render/scenes/garden/garden.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";
import * as Diorama from "@hub/components/about/scenes/Diorama.js";
import * as THREE from "three";
import type { SceneState } from "../../core/types.ts";
import { createRig } from "../_world/rig.ts";
import type { World } from "../_world/world.ts";
import { grove } from "./index.ts";

const state = (over: Partial<SceneState> = {}): SceneState => ({
  seconds: 0, phase: 0, yaw: 0, pitch: 0, zoom: 1, opening: 0, ripple: 0, touch: { x: 0.5, y: 0.5 },
  ground: { x: 0, y: 0 }, grabbed: -1, bend: 0, releaseBend: 0, night: false, wind: 0.28, amount: 0.84,
  reducedMotion: false, ...over,
});
function make() {
  const rig = createRig(2);
  rig.pose({ yaw: 0, pitch: 0, zoom: 1, opening: 0 });
  const scene = new THREE.Scene();
  const world = {
    preset: "garden", scene, lens: rig.lens, width: 630, height: 880, pieces: Diorama.draw("garden", false),
    project: (p: THREE.Vector3) => rig.project(p, 630, 880),
  } as unknown as World;
  return { scene, part: grove(world), world };
}
const flakes = (scene: THREE.Scene) => scene.children[0].children.filter(c => c instanceof THREE.Mesh && !(c as THREE.Mesh).children.length).slice(-56) as THREE.Mesh[];

test("branchAt finds each of the 8 tips where World projects it, and nothing far from them", () => {
  const { part, world } = make();
  part.frame!(state());
  const tips: THREE.Vector3[] = [];
  world.scene.traverse(n => { if (n.children.some(c => c instanceof THREE.InstancedMesh)) tips.push(n.getWorldPosition(new THREE.Vector3())); });
  assert.equal(tips.length, 8);
  const hit = tips.map(t => { const p = world.project(t); return part.branchAt!(p.x, p.y); });
  assert.deepEqual([...hit].sort(), [0, 1, 2, 3, 4, 5, 6, 7]);
  assert.equal(part.branchAt!(2, 2), -1);
});

test("a grabbed branch bends and the release burst shows only while the ripple runs", () => {
  const { scene, part } = make();
  part.frame!(state());
  const before = scene.children[0].children[0].children[1].rotation.z;
  part.frame!(state({ grabbed: 1, bend: 30 }));
  assert.notEqual(scene.children[0].children[0].children[1].rotation.z, before);
  const burst = () => flakes(scene).slice(45).filter(f => f.visible).length;
  part.frame!(state({ grabbed: 1, ripple: 0 }));
  assert.equal(burst(), 0);
  part.frame!(state({ grabbed: 1, ripple: 0.5 }));
  assert.equal(burst(), 11);
  part.frame!(state({ grabbed: -1, ripple: 0.5 }));
  assert.equal(burst(), 0);
});

test("night rebuilds the 8 crowns from Garden.crown's night colours", () => {
  const { scene, part } = make();
  const crowns = () => { const out: THREE.InstancedMesh[] = []; scene.traverse(n => { if (n instanceof THREE.InstancedMesh) out.push(n); }); return out; };
  part.frame!(state());
  const day = crowns();
  assert.equal(day.length, 8);
  part.frame!(state({ night: true }));
  const night = crowns();
  assert.equal(night.length, 8);
  assert.notEqual(night[0], day[0]);
  assert.notDeepEqual([...night[0].instanceColor!.array.slice(0, 3)], [...day[0].instanceColor!.array.slice(0, 3)]);
});

test("under reduced motion the trees do not sway", () => {
  const { scene, part } = make();
  part.frame!(state({ phase: 1, reducedMotion: true }));
  assert.equal(scene.children[0].children[0].rotation.z, 0);
});
