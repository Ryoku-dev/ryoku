// Qt Quick 3D's look in three.js for World.qml and the presets on it, measured against Qt 6.12
// (README.md): colour properties, instance colours and the clear colour are linearized by Qt's
// polynomial, DefaultMaterial ends with Qt's approximate linear to sRGB, and an unshaded
// CustomMaterial writes FRAGCOLOR as it is. Built-in meshes keep Qt's sizes and tessellation.
import type { Piece } from "@hub/components/about/scenes/Diorama.js";
import * as THREE from "three";

export type { Piece };

/** A "#rrggbb" colour as Qt Quick 3D hands it to a shader: linearized, alpha 1. */
export function qtColor(hex: string): THREE.Vector4 {
  const n = parseInt(hex.slice(1), 16);
  const lin = (c: number) => c * (c * (c * 0.305306011 + 0.682171111) + 0.012522878);
  return new THREE.Vector4(lin((n >> 16 & 255) / 255), lin((n >> 8 & 255) / 255), lin((n & 255) / 255), 1);
}

/** Qt's linear to sRGB (qt_linearTosRGB), for the colours a built-in material writes. */
export function qtSrgb(c: number): number {
  const s1 = Math.sqrt(c), s2 = Math.sqrt(s1), s3 = Math.sqrt(s2);
  return 0.585122381 * s1 + 0.783140355 * s2 - 0.368262736 * s3;
}
const SRGB = `vec3 qtSrgb(vec3 c) {
  vec3 s1 = sqrt(c), s2 = sqrt(s1), s3 = sqrt(s2);
  return 0.585122381 * s1 + 0.783140355 * s2 - 0.368262736 * s3;
}`;

/** Qt's built-in meshes (#Cube, #Rectangle, #Cylinder, #Sphere): 100 units across, shared, never disposed. */
export const qtMesh = {
  cube: new THREE.BoxGeometry(100, 100, 100),
  rectangle: new THREE.PlaneGeometry(100, 100),
  cylinder: new THREE.CylinderGeometry(49.98, 49.98, 99.96, 40),
  sphere: new THREE.SphereGeometry(49.476, 50, 50, Math.PI / 50),
};
const shared = new Set<THREE.BufferGeometry>(Object.values(qtMesh));

/** Frees what everything drawn under `root` holds (meshes and their instance buffers, points,
 *  lines, sprites): geometries and materials. Qt's shared meshes stay; textures are their maker's. */
export function disposeTree(root: THREE.Object3D) {
  root.traverse(node => {
    if (node instanceof THREE.InstancedMesh) node.dispose();
    const { geometry, material } = node as Partial<THREE.Mesh>;
    if (geometry && !shared.has(geometry)) geometry.dispose();
    if (material) for (const each of [material].flat()) each.dispose();
  });
}

/** Qt's eulerRotation in degrees: Z first, then X, then Y (QQuaternion::fromEulerAngles). */
export const qtEuler = (x: number, y: number, z: number) =>
  new THREE.Euler(THREE.MathUtils.degToRad(x), THREE.MathUtils.degToRad(y), THREE.MathUtils.degToRad(z), "YXZ");

// World.qml's one DirectionalLight (:119-123): Qt lights along the node's -Z.
const light = {
  qtLight: { value: new THREE.Vector3(0, 0, 1).applyEuler(qtEuler(-52, -25, 0)) },
  qtLightColor: { value: new THREE.Vector3().copy(qtColor("#ffdfca")) },
  qtAmbient: { value: new THREE.Vector3().copy(qtColor("#917ba0")) },
};

/** DefaultMaterial with diffuseColor `color` times the instance colour, lit by World's light or
 *  unlit (NoLighting), for meshes and instanced batches alike. */
export function qtDefault(color = "#ffffff", lit = true): THREE.ShaderMaterial {
  return new THREE.ShaderMaterial({
    defines: lit ? { LIT: "" } : {},
    uniforms: { ...light, diffuse: { value: new THREE.Vector3().copy(qtColor(color)) } },
    vertexShader: `uniform vec3 diffuse;
      varying vec3 tint;
      varying vec3 surface;
      void main() {
        mat4 model = modelMatrix;
        tint = diffuse;
      #ifdef USE_INSTANCING
        model = modelMatrix * instanceMatrix;
      #endif
      #ifdef USE_INSTANCING_COLOR
        tint *= instanceColor;
      #endif
        surface = transpose(inverse(mat3(model))) * normal;
        gl_Position = projectionMatrix * viewMatrix * model * vec4(position, 1.0);
      }`,
    fragmentShader: `uniform vec3 qtLight;
      uniform vec3 qtLightColor;
      uniform vec3 qtAmbient;
      varying vec3 tint;
      varying vec3 surface;
      ${SRGB}
      void main() {
        vec3 light = vec3(1.0);
      #ifdef LIT
        light = qtAmbient + qtLightColor * max(dot(normalize(surface), qtLight), 0.0);
      #endif
        gl_FragColor = vec4(qtSrgb(tint * light), 1.0);
      }`,
  });
}

// The Qt keywords the scene snippets use (CustomMaterial's tables). Qt splits an instanced
// model's own rotation and scale out as the local instance transform, applied before the
// instance table (quick3d-instancing.html): qtLocal holds it, the identity unless set.
const VERTEX = `#define VARYING varying
#define MAIN main
#define POSITION gl_Position
#define VERTEX position
#define NORMAL normal
#define UV0 uv
#define MODEL_MATRIX modelMatrix
#define MODELVIEWPROJECTION_MATRIX (projectionMatrix * modelViewMatrix)
#define NORMAL_MATRIX transpose(inverse(mat3(modelMatrix)))
#define CAMERA_POSITION cameraPosition
#ifdef USE_INSTANCING
uniform mat4 qtLocal;
#define INSTANCE_MODEL_MATRIX (modelMatrix * instanceMatrix * qtLocal)
#define INSTANCE_MODELVIEWPROJECTION_MATRIX (projectionMatrix * viewMatrix * INSTANCE_MODEL_MATRIX)
#define INSTANCE_INDEX gl_InstanceID
#endif
#ifdef USE_INSTANCING_COLOR
#define INSTANCE_COLOR vec4(instanceColor, 1.0)
#else
#define INSTANCE_COLOR vec4(1.0)
#endif
`;
const FRAGMENT = `#define VARYING varying
#define MAIN main
#define FRAGCOLOR gl_FragColor
`;

export type QtProperty = ["bool", boolean] | ["int" | "float", number] | ["vec2", THREE.Vector2] | ["vec4", THREE.Vector4];

/**
 * An unshaded CustomMaterial from the Hub's own snippets (import them with `?raw`). `properties`
 * are the QML properties the snippets read, as [GLSL type, value]: a QML `color` is a vec4 from
 * qtColor, `vector2d` a vec2, `real` a float. Set values through `material.uniforms[name].value`.
 * `params` carries the blending, depth and culling the QML material sets.
 */
export function qtShader(vertex: string, fragment: string, properties: Record<string, QtProperty>,
  params: THREE.ShaderMaterialParameters = {}): THREE.ShaderMaterial {
  const declared = Object.entries(properties).map(([name, [type]]) => `uniform ${type} ${name};\n`).join("");
  const uniforms: Record<string, THREE.IUniform> = { qtLocal: { value: new THREE.Matrix4() } };
  for (const [name, [, value]] of Object.entries(properties)) uniforms[name] = { value };
  return new THREE.ShaderMaterial({
    ...params,
    uniforms,
    vertexShader: VERTEX + declared + vertex,
    fragmentShader: FRAGMENT + declared + fragment,
  });
}

/** Additive One/One with no depth writes, as World's atmosphere and the splats blend. */
export const qtAdditive: THREE.ShaderMaterialParameters = {
  transparent: true, depthWrite: false,
  blending: THREE.CustomBlending, blendSrc: THREE.OneFactor, blendDst: THREE.OneFactor,
};


/**
 * Batch.qml: one instanced draw of `pieces` on a 100 unit mesh, each scaled by size / 100,
 * turned by its rotation and tinted by its colour. Empty pieces give null (nothing to draw).
 */
export function qtBatch(pieces: readonly Piece[], material: THREE.Material,
  geometry: THREE.BufferGeometry = qtMesh.cube): THREE.InstancedMesh | null {
  if (!pieces.length) return null;
  const mesh = new THREE.InstancedMesh(geometry, material, pieces.length);
  const colors = new Float32Array(pieces.length * 3);
  const matrix = new THREE.Matrix4(), turn = new THREE.Quaternion();
  const at = new THREE.Vector3(), size = new THREE.Vector3();
  pieces.forEach(([x, y, z, w, h, d, tint, rx, ry, rz], i) => {
    mesh.setMatrixAt(i, matrix.compose(at.set(x, y, z), turn.setFromEuler(qtEuler(rx, ry, rz)), size.set(w / 100, h / 100, d / 100)));
    const color = qtColor(tint);
    colors.set([color.x, color.y, color.z], i * 3);
  });
  mesh.instanceColor = new THREE.InstancedBufferAttribute(colors, 3);
  return mesh;
}
