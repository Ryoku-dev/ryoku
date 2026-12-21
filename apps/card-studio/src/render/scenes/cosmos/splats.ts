// The splat part of World.qml (:166-198 at 1f47947a0), shared by cosmos and cloud: one Batch of
// camera facing rectangles, Splat.vert and Splat.frag, additive with no depth writes. The Node
// carries the wind drift and, for cosmos, the galaxy's tilt; the Batch's own turn is the local
// instance transform (README, the trap).
import splatFrag from "@hub/components/about/scenes/Splat.frag?raw";
import splatVert from "@hub/components/about/scenes/Splat.vert?raw";
import * as THREE from "three";
import { qtAdditive, qtBatch, qtEuler, qtMesh, qtShader } from "../_world/qt.ts";
import type { Part, Pieces, World } from "../_world/world.ts";

export function splats(cloud: boolean) {
  return (world: World): Part => {
    const material = qtShader(splatVert, splatFrag, {
      phase: ["float", 0], imported: ["bool", cloud], amount: ["float", 0], impact: ["float", 0],
      target: ["vec2", new THREE.Vector2()],
    }, { ...qtAdditive, side: THREE.DoubleSide });
    const node = new THREE.Group();
    node.position.y = 124;
    world.scene.add(node);
    let batch: THREE.InstancedMesh | null = null, built: Pieces | null = null;
    const u = material.uniforms;
    return {
      frame(state) {
        if (built !== world.pieces) {
          built = world.pieces;
          batch?.removeFromParent();
          batch?.dispose();
          batch = qtBatch(built.lights, material, qtMesh.rectangle);
          if (batch) { batch.frustumCulled = false; node.add(batch); }
        }
        node.position.x = state.wind * 16 * (1 - Math.cos(state.phase));
        if (!cloud) node.rotation.copy(qtEuler(9, 0, 44 + 3 * Math.sin(state.phase)));
        u.qtLocal.value.makeRotationFromEuler(qtEuler(0, (cloud ? 32 : 8) * Math.sin(state.phase) * state.amount, 0));
        u.phase.value = state.phase;
        u.amount.value = state.amount;
        u.impact.value = state.ripple;
        u.target.value.set(state.touch.x * 2 - 1, 1 - state.touch.y * 2);
      },
      dispose() { material.dispose(); },
    };
  };
}
