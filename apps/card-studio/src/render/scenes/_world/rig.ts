// World.qml's camera rig (:41-51) and its pickers: hitGround (:19-26) and mapFrom3DScene, which
// Grove's branchAt reads, ported from World.qml at 1f47947a0 (origin/unstable-dev). Plain
// three.js math, so node --test can check it.
import * as THREE from "three";

export interface Pose { yaw: number; pitch: number; zoom: number; opening: number }

/** The plane hitGround meets (:24): the aurora's field, else the water or the street. */
export const groundY = (presetId: number) => presetId === 3 ? -36 : 1;

/** The rig for World's preset index (SceneView's `worlds`): city is 1, aurora 3, cloud 6. */
export function createRig(presetId: number) {
  const city = presetId === 1;
  const turn = new THREE.Object3D(), tilt = new THREE.Object3D();
  const lens = new THREE.PerspectiveCamera(38, 1260 / 1760, 10, 5000);
  turn.position.y = city ? 126 : 124;
  turn.add(tilt);
  tilt.add(lens);
  const base = city ? 5 : presetId === 6 ? 8 : 24;
  const ground = groundY(presetId);
  const near = new THREE.Vector3(), far = new THREE.Vector3();
  return {
    root: turn,
    lens,
    pose({ yaw, pitch, zoom, opening }: Pose) {
      turn.rotation.y = THREE.MathUtils.degToRad(city ? 3.5 * Math.tanh(yaw / 32) : yaw);
      tilt.rotation.x = -THREE.MathUtils.degToRad(Math.max(2, Math.min(65, base + pitch)));
      lens.position.z = (city ? 828 : 1080) / zoom + opening * 180;
      turn.updateMatrixWorld(true);
    },
    /** A view point on the ground plane as {x, y: z}; {0, 0} when the ray never comes down. */
    hitGround(x: number, y: number, width: number, height: number) {
      near.set(x / width * 2 - 1, 1 - y / height * 2, -1).unproject(lens);
      far.set(x / width * 2 - 1, 1 - y / height * 2, 1).unproject(lens);
      if (far.y >= near.y) return { x: 0, y: 0 };
      const t = (ground - near.y) / (far.y - near.y);
      return { x: near.x + (far.x - near.x) * t, y: near.z + (far.z - near.z) * t };
    },
    /** A world point in view units (View3D.mapFrom3DScene). */
    project(point: THREE.Vector3, width: number, height: number) {
      const p = near.copy(point).project(lens);
      return { x: (p.x + 1) / 2 * width, y: (1 - p.y) / 2 * height };
    },
  };
}
