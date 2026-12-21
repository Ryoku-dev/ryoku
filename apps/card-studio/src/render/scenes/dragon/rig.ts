// Dragon.qml and DragonWorld.qml at 24b9a5eb3. The camera orbits the island
// independently of the six-second pose shared by both renderers.
import { BufferAttribute, BufferGeometry, Euler, MathUtils, Matrix4, Vector3 } from "three";
import * as Dragon from "@hub/components/about/scenes/Dragon.js";
import * as Body from "@hub/components/about/scenes/DragonBody.js";
import * as Island from "@hub/components/about/scenes/DragonIsland.js";
import * as Mesh from "@hub/components/about/scenes/DragonMesh.js";
import type { Matrix } from "@hub/components/about/scenes/DragonSoft.js";
import type { SceneState } from "../../core/types.ts";

export const width = 252, height = 352, span = 215;
const radians = MathUtils.degToRad;

function attribute(vectors: Mesh.Vector[]) {
  const attribute = new BufferAttribute(new Float32Array(vectors.length * 3), 3);
  vectors.forEach(({ x, y, z }, i) => attribute.setXYZ(i, x, y, z));
  return attribute;
}

export function geometryFor(part: Mesh.Joint) {
  const { positions, colors } = Mesh.buffers(part);
  const geometry = new BufferGeometry();
  geometry.setAttribute("position", attribute(positions));
  // Repeater3D drops the normal property on each JS array. The Hub
  // consequently draws face normals, even on the horns and ribs.
  geometry.computeVertexNormals();
  geometry.setAttribute("color", attribute(colors));
  return geometry;
}

export function createRig() {
  const parts = [
    Mesh.part("island", Island.island), Mesh.part("body", Body.body),
    Mesh.part("skull", Dragon.skull), Mesh.part("jaw", Dragon.jaw),
    Mesh.part("iris", Dragon.iris), Mesh.part("pupil", Dragon.pupil),
    Mesh.part("left", Island.flame), Mesh.part("right", Island.flame),
  ];
  const body = new Matrix4(), head = new Matrix4(), jaw = new Matrix4(), eyes = new Matrix4();
  const left = new Matrix4(), right = new Matrix4();
  const matrices = [new Matrix4(), body, head, jaw, eyes, eyes, left, right];
  const rotation = new Euler(), scale = new Vector3();

  function flame(matrix: Matrix4, side: number, phase: number, wind: number) {
    matrix.makeRotationZ(radians(wind * 15 + 5 * Math.sin(4 * phase + side)))
      .setPosition(...Island.wick(side))
      .scale(scale.set(1, 1 + 0.16 * Math.sin(8 * phase + side), 1));
  }

  function move({ phase, wind, yaw, pitch }: SceneState) {
    const pose = Dragon.pose(phase);
    body.makeScale(1, 1 + pose.rise / 153, 1);
    head.makeRotationFromEuler(rotation.set(radians(pose.nod), radians(pose.yaw), radians(pose.roll), "YXZ"))
      .setPosition(0, 153 + pose.rise, 5);
    jaw.makeRotationX(radians(pose.gape)).premultiply(head);
    eyes.makeTranslation(0, 7.5, 25 + pose.gaze * 2).scale(scale.set(1, pose.lid, 1)).premultiply(head);
    flame(left, -1, phase, wind);
    flame(right, 1, phase, wind);
    return { azimuth: 65 + yaw, elevation: MathUtils.clamp(15 + pitch, 1, 60) };
  }

  return { parts, matrices, move };
}

// Three and DOMMatrix store the translation in column-major slots 12..14.
// DragonSoft.project reads Qt's row-first names.
export function qtMatrix({ elements: m }: Matrix4): Matrix {
  return {
    m11: m[0], m12: m[4], m13: m[8], m14: m[12],
    m21: m[1], m22: m[5], m23: m[9], m24: m[13],
    m31: m[2], m32: m[6], m33: m[10], m34: m[14],
  };
}
