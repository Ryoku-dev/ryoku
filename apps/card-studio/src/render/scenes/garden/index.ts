// The garden preset: Grove.qml (1f47947a0) in three.js, two jointed trees of voxel crowns, ambient
// flakes and the release burst, on World's rig. Garden.crown's blocks sit in joint space, so a
// whole crown bends as one; the 592 ground blocks are the rig's own.
import * as Garden from "@hub/components/about/scenes/Garden.js";
import * as THREE from "three";
import type { SceneState } from "../../core/types.ts";
import { qtBatch, qtDefault, qtEuler, qtMesh } from "../_world/qt.ts";
import { worldScene, type Part, type World } from "../_world/world.ts";

const deg = THREE.MathUtils.degToRad;
const JOINT_Z = [56, -46, 26, -11], JOINT_X = [-5, 10, 16, -14];

export function grove(world: World): Part {
  const materials = new Map<string, THREE.ShaderMaterial>();
  const cube = (color: string, lit: boolean, y: number, sx: number, sy: number, sz: number) => {
    const key = color + lit;
    if (!materials.has(key)) materials.set(key, qtDefault(color, lit));
    const mesh = new THREE.Mesh(qtMesh.cube, materials.get(key));
    mesh.position.y = y;
    mesh.scale.set(sx, sy, sz);
    return mesh;
  };
  const crownMaterial = qtDefault();
  const root = new THREE.Group();
  world.scene.add(root);

  const trees = [0, 1].map(index => {
    const node = new THREE.Group();
    node.position.set(index ? 131 : -120, 0, index ? -11 : -46);
    node.add(cube("#58333b", true, 43, 0.24, 0.89, 0.26));
    const joints = [0, 1, 2, 3].map(j => {
      const joint = new THREE.Group();
      joint.position.y = 67 + j * 6;
      joint.add(cube("#673637", true, 27, 0.122, 0.65, 0.12));
      const forearm = new THREE.Group();
      forearm.position.y = 55;
      forearm.add(cube("#754042", true, 19, 0.091, 0.41, 0.091));
      const tip = new THREE.Group();
      tip.position.y = 40;
      forearm.add(tip);
      joint.add(forearm);
      node.add(joint);
      return { joint, forearm, tip, z: 0 };
    });
    root.add(node);
    return { node, joints };
  });

  let crowns: THREE.InstancedMesh[] = [];
  let crownNight: boolean | null = null;
  function buildCrowns(night: boolean) {
    for (const crown of crowns) { crown.removeFromParent(); crown.dispose(); }
    crowns = [];
    crownNight = night;
    trees.forEach((tree, i) => tree.joints.forEach(({ tip }, j) => {
      const crown = qtBatch(Garden.crown(i * 4 + j, night), crownMaterial);
      if (!crown) return;
      crown.frustumCulled = false;
      tip.add(crown);
      crowns.push(crown);
    }));
  }

  // 45 ambient flakes by branch, then 11 for the release burst (:94-118)
  const flakeColors = [qtDefault("#ff98a1", false), qtDefault("#f8872e", false)];
  const flakes = Array.from({ length: 56 }, () => {
    const mesh = new THREE.Mesh(qtMesh.cube, flakeColors[0]);
    mesh.visible = false;
    root.add(mesh);
    return mesh;
  });

  const at = new THREE.Vector3();
  const tipAt = (branch: number) => trees[branch >> 2].joints[branch & 3].tip.getWorldPosition(at);

  function pose(s: SceneState) {
    if (s.night !== crownNight) buildCrowns(s.night);
    const wind = s.wind || 0.5 * Math.sin(s.phase);
    const sway = s.amount * (s.reducedMotion ? 0 : 1);
    const breeze = sway * (wind * 10 + Math.sin(2 * s.phase) * 2);
    const recoil = (1 - s.ripple) * 29;
    const shake = (s.releaseBend * Math.cos(recoil) + 9 * Math.sin(recoil)) * s.ripple * s.ripple;
    trees.forEach((tree, i) => {
      const treeBend = Math.floor(s.grabbed / 4) === i ? s.bend * 0.25 + shake * 0.24 : 0;
      tree.node.rotation.z = deg(breeze * 0.38 + treeBend);
      tree.joints.forEach((each, j) => {
        const number = i * 4 + j;
        const bend = s.grabbed === number ? s.bend + shake : treeBend;
        const flutter = Math.sin(s.phase * 2 + number) * 3 * sway;
        each.z = JOINT_Z[j] + breeze * 0.55 + bend * 0.58 + flutter;
        each.joint.rotation.copy(qtEuler(JOINT_X[j], 0, each.z));
        each.forearm.rotation.z = deg(bend * 0.62 + breeze * 0.65 - each.z * 0.48);
        each.tip.rotation.z = deg(-each.z * 0.31);
      });
    });
    root.updateMatrixWorld(true);
    flakes.forEach((flake, index) => {
      const released = index >= 45;
      flake.visible = !released || (s.grabbed >= 0 && s.ripple > 0);
      if (!flake.visible) return;
      const branch = released ? Math.max(0, s.grabbed) : index % 8;
      const p = released ? 1 - s.ripple : (s.seconds / 6 + index * 0.357) % 1;
      const size = 0.072 * Math.sin(Math.PI * p) * (released ? 1 : s.amount);
      const origin = tipAt(branch);
      flake.material = flakeColors[branch < 4 ? 0 : 1];
      flake.scale.set(size, size * 0.87, size * 0.38);
      flake.position.set(
        origin.x + Math.sin(index * 17) * (30 + p * 64) + p * wind * 97,
        origin.y + (28 - origin.y) * p,
        origin.z + Math.cos(index * 29) * (31 + p * 59) + p * 55);
      flake.rotation.copy(qtEuler(0, 720 * p, 420 * p + index * 31));
    });
    root.updateMatrixWorld(true);
  }

  return {
    frame: pose,
    branchAt(x, y) {
      let hit = -1, best = world.width * 0.127;
      for (let branch = 0; branch < 8; branch++) {
        const pos = world.project(tipAt(branch));
        const d = Math.hypot(x - pos.x, y - pos.y);
        if (d < best) { best = d; hit = branch; }
      }
      return hit;
    },
    dispose() {
      for (const material of [...materials.values(), ...flakeColors, crownMaterial]) material.dispose();
    },
  };
}

export default worldScene("garden", grove);
