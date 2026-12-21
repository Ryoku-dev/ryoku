import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import vm from "node:vm";
import { Matrix4, Vector3 } from "three";
import * as Dragon from "@hub/components/about/scenes/Dragon.js";
import * as Island from "@hub/components/about/scenes/DragonIsland.js";
import * as Mesh from "@hub/components/about/scenes/DragonMesh.js";
import * as Raster from "@hub/components/about/scenes/DragonSoft.js";
import { createSceneView } from "../view.ts";
import { createRig, geometryFor, height, qtMatrix, span, width } from "./rig.ts";
import { fragmentNames, vertexNames } from "./shim.ts";

const scenes = new URL("../../../../../../ryoku/hub/quickshell/components/about/scenes/", import.meta.url);

test("Moonfang breathes, looks both ways, blinks and loops like the Hub", () => {
  const source = readFileSync(new URL("Dragon.js", scenes), "utf8");
  const pose = vm.runInNewContext(source + "\npose") as typeof Dragon.pose;
  for (const phase of [0, 1.57, 3.71]) assert.deepEqual(Dragon.pose(phase), { ...pose(phase) });
  const rest = Dragon.pose(0), end = Dragon.pose(2 * Math.PI);
  for (const key of Object.keys(rest) as (keyof Dragon.Pose)[]) assert.ok(Math.abs(rest[key] - end[key]) < 1e-6);
  assert.ok(Dragon.pose(3.71).lid < 0.06 && rest.lid > 0.99);
  const left = Dragon.pose(1.65), right = Dragon.pose(4.8);
  assert.ok(left.yaw > 12 && right.yaw < -12 && left.gaze > 0.9 && right.gaze < -0.9);
  assert.ok(right.gape > left.gape + 5 && Math.abs(left.rise - rest.rise) > 1);
});

test("the eight joints fit the triangle budget and have finite, coloured buffers", () => {
  const { parts } = createRig();
  assert.equal(parts.length, 8);
  let count = 0;
  for (const part of parts) {
    assert.ok(part.triangles.length > 0);
    count += part.triangles.length;
    for (const [a, b, c, color] of part.triangles) {
      assert.match(color, /^#[0-9a-f]{6}$/i);
      for (const point of [a, b, c]) assert.ok(point.length === 3 && point.every(n => Math.abs(n) <= 200));
    }
    for (const vectors of Object.values(Mesh.buffers(part))) {
      assert.equal(vectors.length, part.triangles.length * 3);
      assert.ok(vectors.every(v => Object.values(v).every(Number.isFinite)));
    }
  }
  assert.ok(count < 16000);
});

test("Moonfang keeps Qt's faceted skull instead of interpolating the JS vertex normals", () => {
  const skull = geometryFor(createRig().parts[2]);
  const normal = skull.getAttribute("normal");
  assert.equal(normal.count, skull.getAttribute("position").count);
  assert.ok(normal.count > 0);
  for (let i = 0; i < normal.count; i += 3) {
    const face = new Vector3().fromBufferAttribute(normal, i);
    assert.deepEqual(new Vector3().fromBufferAttribute(normal, i + 1), face);
    assert.deepEqual(new Vector3().fromBufferAttribute(normal, i + 2), face);
  }
  skull.dispose();
});

test("jaw and eyes inherit the skull pose and both flames stay on their wicks through a full orbit", () => {
  const rig = createRig();
  const state = createSceneView({ settings: { preset: "dragon", wind: 0.45 } }).state();
  const radians = Math.PI / 180;
  for (const phase of [0, 1.57, 3.71]) {
    const pose = Dragon.pose(phase);
    const camera = rig.move({ ...state, phase, yaw: 360, pitch: 80 });
    assert.deepEqual(camera, { azimuth: 425, elevation: 60 });
    const [, body, head, jaw, iris, pupil, left, right] = rig.matrices;
    assert.equal(iris, pupil);
    const neck = new Vector3(0, 153, 0).applyMatrix4(body);
    const m = qtMatrix(head);
    assert.ok(Math.abs(neck.y - m.m24) < 1e-8 && m.m14 === 0 && m.m34 === 5);
    const local = head.clone().invert();
    const bite = new Matrix4().multiplyMatrices(local, jaw);
    const eye = new Matrix4().multiplyMatrices(local, iris);
    assert.ok(Math.abs(qtMatrix(bite).m32 - Math.sin(pose.gape * radians)) < 1e-8);
    assert.ok(Math.abs(qtMatrix(eye).m22 - pose.lid) < 1e-8);
    assert.ok(Math.abs(qtMatrix(eye).m34 - 25 - 2 * pose.gaze) < 1e-8);
    assert.deepEqual(new Vector3().setFromMatrixPosition(left).toArray(), Island.wick(-1));
    assert.deepEqual(new Vector3().setFromMatrixPosition(right).toArray(), Island.wick(1));
    assert.equal(rig.move({ ...state, phase, pitch: -50 }).elevation, 1);
    assert.deepEqual(qtMatrix(head), m);
  }
});

test("the software rasterizer projects the same skull, with translation in Qt's last column", () => {
  const rig = createRig();
  const { azimuth, elevation } = rig.move(createSceneView().state());
  const ctx = {
    createImageData: () => ({ data: new Uint8ClampedArray(width * height * 4) }),
    clearRect() {}, putImageData() {},
  } as unknown as CanvasRenderingContext2D;
  const frame = Raster.prepare(ctx, width, height, rig.parts);
  Raster.paint(ctx, frame, rig.matrices.map(qtMatrix), azimuth, elevation, span);
  const skull = frame.parts[2];
  const point = new Vector3().fromArray(skull.vertices).applyMatrix4(rig.matrices[2]);
  point.y -= 105;
  point.applyAxisAngle(new Vector3(0, 1, 0), -azimuth * Math.PI / 180);
  point.applyAxisAngle(new Vector3(1, 0, 0), elevation * Math.PI / 180);
  assert.ok(Math.abs(skull.projected[0] - ((width - 1) / 2 + point.x * width / span)) < 0.001);
  assert.ok(Math.abs(skull.projected[1] - ((height - 1) / 2 - point.y * width / span)) < 0.001);
  assert.ok(frame.colors.some(color => color > 384));
});

test("the shim names every Qt Quick 3D built-in the Hub's Moonfang shaders use", () => {
  for (const [file, names] of [["Dragon.vert", vertexNames], ["Dragon.frag", fragmentNames]]) {
    const named = new Set(Array.from(names.matchAll(/#define (\w+)/g), match => match[1]));
    for (const [word] of readFileSync(new URL(file, scenes), "utf8").matchAll(/\b[A-Z][A-Z0-9_]+\b/g))
      assert.ok(named.has(word), `${file} uses ${word}, which shim.ts does not name`);
  }
});
