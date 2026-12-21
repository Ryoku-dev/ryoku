// The rig's pure half held to Qt Quick 3D 6.12 as measured (README.md) and to World.qml's
// numbers. Run: node --import ./src/qmljs/hook.mjs --test src/render/scenes/_world/world.test.ts
import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { test } from "node:test";
import * as Diorama from "@hub/components/about/scenes/Diorama.js";
import * as THREE from "three";
import { hub } from "../../../qmljs/transform.mjs";
import type { CardScene } from "../../../shared/project.ts";
import type { RenderContext } from "../../core/types.ts";
import { createSceneView } from "../view.ts";
import { disposeTree, qtBatch, qtColor, qtDefault, qtEuler, qtMesh, qtShader, qtSrgb } from "./qt.ts";
import { createRig } from "./rig.ts";
import { worldScene } from "./world.ts";

const close = (actual: number, expected: number, within: number, what: string) =>
  assert.ok(Math.abs(actual - expected) <= within, `${what}: ${actual} is not ${expected}`);
// a pixel Qt wrote: within 0.6 of a byte, as the GPU rounds its own floats
const pixel = (linear: number[], bytes: readonly number[], what: string) =>
  linear.forEach((c, i) => close(qtSrgb(c) * 255, bytes[i], 0.6, what));
const { qtLight, qtLightColor, qtAmbient } = qtDefault().uniforms;

test("colours go through Qt's linearization and back through its approximate sRGB", () => {
  // unlit DefaultMaterial and the clear colour, read back from Qt
  for (const [hex, out] of [["#101010", 11], ["#404040", 64], ["#808080", 128], ["#c0c0c0", 192]] as const)
    pixel([qtColor(hex).x], [out], hex);
  const clear = qtColor("#1e1938");
  pixel([clear.x, clear.y, clear.z], [28, 22, 55], "clear");
});

test("World's light: Qt's eulerRotation order and DefaultMaterial's diffuse sum", () => {
  // QQuaternion::fromEulerAngles(x, y, z), as qquaternion.cpp computes it
  for (const [x, y, z] of [[-52, -25, 0], [30, 60, 90], [-10, 170, 45]]) {
    const [p, w, r] = [x, y, z].map(v => THREE.MathUtils.degToRad(v) / 2);
    const [c1, s1, c2, s2, c3, s3] = [Math.cos(w), Math.sin(w), Math.cos(r), Math.sin(r), Math.cos(p), Math.sin(p)];
    const qt = [c1 * c2 * s3 + s1 * s2 * c3, s1 * c2 * c3 - c1 * s2 * s3, c1 * s2 * c3 - s1 * c2 * s3, c1 * c2 * c3 + s1 * s2 * s3];
    const ours = new THREE.Quaternion().setFromEuler(qtEuler(x, y, z)).toArray();
    qt.forEach((v, i) => close(ours[i], v, 1e-12, `${x},${y},${z}`));
  }
  const light = qtLight.value as THREE.Vector3;
  close(light.x, -0.26019, 1e-5, "x"), close(light.y, 0.78801, 1e-5, "y"), close(light.z, 0.55798, 1e-5, "z");
  // cubes Qt drew under World's light: a face's normal, its colour, the pixel read back
  const lit = (normal: THREE.Vector3, hex: string, bytes: number[]) => {
    const base = qtColor(hex), sun = Math.max(normal.dot(light), 0);
    pixel((["x", "y", "z"] as const).map(c => base[c] * (qtAmbient.value[c] + qtLightColor.value[c] * sun)), bytes, hex);
  };
  const front = new THREE.Vector3(0, 0, 1);
  lit(front, "#808080", [118, 102, 107]);
  lit(front, "#c89664", [185, 119, 83]);
  lit(front, "#ffffff", [236, 205, 215]);
  const turned = (x: number) => new THREE.Vector3(x, 0, 1).normalize(); // eulerRotation.y 45
  lit(turned(-1), "#ffffff", [239, 207, 217]);
  lit(turned(1), "#ffffff", [186, 160, 183]);
});

test("a batch is one instance per piece, sized from 100 units, turned and tinted", () => {
  assert.equal(qtBatch([], qtDefault()), null);
  const batch = qtBatch([[10, 20, 30, 50, 100, 200, "#808080", 0, 90, 0]], qtDefault())!;
  const matrix = new THREE.Matrix4();
  batch.getMatrixAt(0, matrix);
  const corner = new THREE.Vector3(50, 50, 50).applyMatrix4(matrix); // y 90 takes +z to +x
  [corner.x, corner.y, corner.z].forEach((v, i) => close(v, [10 + 100, 20 + 50, 30 - 25][i], 1e-9, "corner"));
  close(batch.instanceColor!.getX(0), qtColor("#808080").x, 1e-7, "tint");
});

test("the camera rig and hitGround follow World.qml (:19-26, :41-51)", () => {
  const eye = (presetId: number, pose: object) => {
    const rig = createRig(presetId);
    rig.pose({ yaw: 0, pitch: 0, zoom: 1, opening: 0, ...pose });
    return { rig, at: rig.lens.getWorldPosition(new THREE.Vector3()) };
  };
  const sin = (deg: number) => Math.sin(THREE.MathUtils.degToRad(deg)), cos = (deg: number) => Math.cos(THREE.MathUtils.degToRad(deg));
  const expect = (presetId: number, pose: object, [x, y, z]: number[]) => {
    const { at } = eye(presetId, pose);
    close(at.x, x, 1e-9, "x"), close(at.y, y, 1e-9, "y"), close(at.z, z, 1e-9, "z");
  };
  expect(0, {}, [0, 124 + 1080 * sin(24), 1080 * cos(24)]);
  expect(1, {}, [0, 126 + 828 * sin(5), 828 * cos(5)]);
  expect(6, { zoom: 2, opening: 1 }, [0, 124 + 720 * sin(8), 720 * cos(8)]);
  expect(0, { pitch: 90 }, [0, 124 + 1080 * sin(65), 1080 * cos(65)]);
  expect(0, { pitch: -90 }, [0, 124 + 1080 * sin(2), 1080 * cos(2)]);
  expect(0, { yaw: 90 }, [1080 * cos(24), 124 + 1080 * sin(24), 0]);
  const turn = 3.5 * Math.tanh(40 / 32);
  expect(1, { yaw: 40 }, [828 * cos(5) * sin(turn), 126 + 828 * sin(5), 828 * cos(5) * cos(turn)]);

  // the view's centre meets the water where the camera's axis does; above the horizon, nothing
  const { rig } = eye(0, {});
  const hit = rig.hitGround(315, 440, 630, 880);
  close(hit.x, 0, 1e-6, "x"), close(hit.y, 1080 * cos(24) - (124 + 1080 * sin(24) - 1) / Math.tan(THREE.MathUtils.degToRad(24)), 1e-6, "z");
  assert.deepEqual(eye(1, {}).rig.hitGround(315, 0, 630, 880), { x: 0, y: 0 });
  for (const [presetId, height] of [[0, 1], [3, -36]]) {
    const { rig } = eye(presetId, { yaw: 20, pitch: 6 });
    const at = rig.hitGround(200, 700, 630, 880);
    const back = rig.project(new THREE.Vector3(at.x, height, at.y), 630, 880);
    close(back.x, 200, 1e-6, "x"), close(back.y, 700, 1e-6, "y");
  }
});

test("a tap meets the ground under it whatever size the card draws the world at", () => {
  // CardCanvas runs SceneView in card units, and the card sizes the scene to its pixels (twice
  // the card's units at a pixel ratio of 2): the tap must still land where it was
  const settings = { preset: "city", yaw: 10 } as CardScene;
  const scene = worldScene("city").create({} as RenderContext, settings); // nothing here draws
  const rig = createRig(1);
  rig.pose({ yaw: 10, pitch: 0, zoom: 1, opening: 0 });
  const under = rig.hitGround(0.5 * 630, 0.7 * 880, 630, 880);
  for (const [w, h] of [[630, 880], [1260, 1760], [300, 419]]) {
    scene.resize(w, h);
    const view = createSceneView({ settings, scene });
    view.tap(0.5, 0.7);
    const { ground } = view.state();
    assert.ok(Math.hypot(ground.x - under.x, ground.y - under.y) < 1e-9, `${w} x ${h}: ${ground.x}, ${ground.y}`);
  }
  scene.dispose();
});

test("Diorama gives the same pieces for the same input, tinted #rrggbb", () => {
  for (const preset of ["pond", "city", "garden", "aurora", "cosmos", "mesh"]) {
    for (const night of [false, true]) {
      const pieces = Diorama.draw(preset, night);
      assert.deepEqual(Diorama.draw(preset, night), pieces, preset);
      for (const piece of [...pieces.blocks, ...pieces.lights, ...pieces.drums]) assert.match(piece[6], /^#[0-9a-f]{6}$/i);
    }
  }
  const pond = Diorama.draw("pond", false);
  assert.deepEqual([pond.blocks.length, pond.lights.length, pond.drums.length], [618, 261, 11]);
});

test("every Qt keyword in World's shaders is one the preludes define", () => {
  // the shaders World.qml and the scene QML it builds on name: three.js only logs a shader that
  // fails to compile and draws nothing for it, where Qt draws it
  const scenes = `${hub}components/about/scenes/`;
  const read = (name: string) => readFileSync(scenes + name, "utf8");
  const shaders = new Set<string>(), qml = new Set(["World"]);
  for (const name of qml)
    for (const [, type, shader] of read(`${name}.qml`).matchAll(/\b([A-Z]\w*)\s*\{|"(\w+\.(?:vert|frag))"/g))
      if (shader) shaders.add(shader);
      else if (existsSync(`${scenes}${type}.qml`)) qml.add(type);
  assert.ok(shaders.has("Plane.vert") && shaders.has("Field.vert") && shaders.has("Splat.frag"), [...shaders].join(" "));
  const { vertexShader, fragmentShader } = qtShader("", "", {});
  for (const shader of shaders) {
    const code = read(shader).replace(/\/\/.*|\/\*[\s\S]*?\*\//g, "");
    const prelude = shader.endsWith(".vert") ? vertexShader : fragmentShader;
    const defined = new Set([...(prelude + code).matchAll(/#define (\w+)/g)].map(([, name]) => name));
    const missing = [...new Set(code.match(/\b[A-Z][A-Z0-9_]*\b/g))].filter(word => !defined.has(word));
    assert.deepEqual(missing, [], `${shader} names Qt keywords that qt.ts's preludes lack`);
  }
});

test("dispose frees what everything drawn under the world holds, never Qt's shared meshes", () => {
  const freed = new Set<object>();
  const watch = <T extends { addEventListener(type: "dispose", listener: () => void): void }>(what: T) => {
    what.addEventListener("dispose", () => freed.add(what));
    return what;
  };
  const sphere = new THREE.Mesh(qtMesh.sphere, watch(new THREE.MeshBasicMaterial()));
  const points = new THREE.Points(watch(new THREE.BufferGeometry()), watch(new THREE.PointsMaterial()));
  const lines = new THREE.LineSegments(watch(new THREE.BufferGeometry()), watch(new THREE.LineBasicMaterial()));
  const sprite = new THREE.Sprite(watch(new THREE.SpriteMaterial()));
  const batch = watch(qtBatch([[0, 0, 0, 10, 10, 10, "#808080", 0, 0, 0]], watch(qtDefault()))!);
  const root = new THREE.Group().add(sphere, new THREE.Group().add(points, lines), sprite, batch);
  const shared = () => assert.fail("disposed one of Qt's shared meshes");
  qtMesh.sphere.addEventListener("dispose", shared);
  qtMesh.cube.addEventListener("dispose", shared);
  try {
    disposeTree(root);
  } finally {
    qtMesh.sphere.removeEventListener("dispose", shared);
    qtMesh.cube.removeEventListener("dispose", shared);
  }
  const held: Record<string, object> = {
    "mesh material": sphere.material, "points geometry": points.geometry, "points material": points.material,
    "lines geometry": lines.geometry, "lines material": lines.material, "sprite material": sprite.material,
    "instance buffers": batch, "batch material": batch.material,
  };
  assert.deepEqual(Object.keys(held).filter(name => !freed.has(held[name])), []);
});
