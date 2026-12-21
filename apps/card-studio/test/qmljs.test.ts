import assert from "node:assert/strict";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import ts from "typescript";
import { build, createLogger, createServer, type Rollup } from "vite";
import * as Dragon from "@hub/components/about/scenes/Dragon.js";
import * as DragonBody from "@hub/components/about/scenes/DragonBody.js";
import * as DragonIsland from "@hub/components/about/scenes/DragonIsland.js";
import * as DragonMesh from "@hub/components/about/scenes/DragonMesh.js";
import * as PinLayout from "@hub/components/about/PinLayout.js";
import * as Motion from "@hub/studio/editor/Motion.js";
import * as Studio from "@hub/studio/editor/Studio.js";
import { hub, hubFile, toModule } from "../src/qmljs/transform.mjs";

const app = fileURLToPath(new URL("..", import.meta.url));
const load = (code: string) => import("data:text/javascript," + encodeURIComponent(code));

test("@hub/ names this desktop tree's Hub, nothing else", () => {
  assert.equal(hub, fileURLToPath(new URL("../../../ryoku/hub/quickshell/", import.meta.url)));
  assert.equal(hubFile("@hub/studio/editor/Studio.js"), hub + "studio/editor/Studio.js");
  assert.equal(hubFile("./Studio.js"), null);
  assert.equal(hubFile("three"), null);
});

test("the transform keeps every line, imports, shims Qt and exports each top-level name", async () => {
  const source = [
    ".pragma library",
    '.import "Pond.js" as Pond',
    "var a = 1, b = 2;",
    "let c = 3",
    "const d = 4;",
    "function f() { return Qt.vector3d(a, b, c) }",
    "function g() { return Qt.vector4d(1, 2, 3, d) }",
    "// Qt.rgba in a comment is no use of Qt",
  ];
  const lines = toModule(source.join("\n"), "x.js").split("\n");
  assert.match(lines[0], /^const Qt = \{ vector3d: .*, vector4d: .* \}; $/);
  assert.equal(lines[1], 'import * as Pond from "./Pond.js";');
  assert.deepEqual(lines.slice(2, 8), source.slice(2));
  assert.equal(lines[8], "export { a, b, c, d, f, g };");
  const m = await load(toModule(source.filter((_, i) => i !== 1).join("\n"), "x.js"));
  assert.deepEqual(m.f(), { x: 1, y: 2, z: 3 });
  assert.deepEqual(m.g(), { x: 1, y: 2, z: 3, w: 4 });
  assert.equal(toModule("function f() {}", "x.js"), "function f() {}\nexport { f };\n");
});

test("the transform refuses what it cannot carry over, naming the file", () => {
  assert.throws(() => toModule("var p = Qt.point(1, 2);", "a.js"), /^Error: a\.js: Qt\.point has no shim$/);
  assert.throws(() => toModule(".import QtQuick.LocalStorage 2.0 as Sql\n", "b.js"), /^Error: b\.js: /);
  assert.throws(() => toModule("const { x } = {};", "c.js"), /^Error: c\.js: a top-level ObjectPattern has no export here$/);
});

// the exports each src/qmljs/<path>.d.ts declares: [name, is a function]
function declared(path: string): [string, boolean][] {
  const file = ts.createSourceFile(path, readFileSync(`${app}src/qmljs/${path.replace(/\.js$/, ".d.ts")}`, "utf8"), ts.ScriptTarget.Latest);
  return file.statements.flatMap((s): [string, boolean][] => ts.isFunctionDeclaration(s) ? [[s.name!.text, true]]
    : ts.isVariableStatement(s) ? s.declarationList.declarations.map(d => [d.name.getText(file), false]) : []);
}

test("every Hub module the app uses imports through the hook with what its types declare", async () => {
  const modules = [
    "studio/editor/Studio.js", "studio/editor/Motion.js", "studio/editor/Arrange.js", "studio/editor/Lettering.js",
    "studio/editor/Morph.js", "studio/editor/Pen.js", "studio/panels/Palettes.js", "studio/panels/PlaneNames.js",
    "studio/panels/AssistantTools.js", "studio/panels/GuideContent.js", "studio/panels/Resources.js",
    "components/about/PinLayout.js", "components/about/Shimmer.js", "registry/rarity.js",
    ...["Diorama", "Pond", "City", "Garden", "Cosmos", "Dragon", "DragonMesh", "DragonBody", "DragonIsland",
      "DragonSoft", "Tidepool"].map(name => `components/about/scenes/${name}.js`),
  ];
  for (const path of modules) {
    const m = await import(`@hub/${path}`);
    const names = declared(path);
    assert.ok(names.length > 0, path);
    for (const [name, fn] of names) {
      assert.ok(name in m && m[name] !== undefined, `${path} exports ${name}`);
      assert.equal(typeof m[name] === "function", fn, `${path}: ${name} is ${fn ? "" : "not "}a function`);
    }
  }
});

// Vite answers `?raw` with the file's text, and Moonfang takes the Hub's shaders that way
test("the hook answers a Hub file's ?raw import with its text, as Vite does", async () => {
  const shader = "components/about/scenes/Dragon.vert";
  assert.equal((await import(`@hub/${shader}?raw`)).default, readFileSync(hub + shader, "utf8"));
  assert.equal((await import("../src/render/scenes/dragon/index.ts")).default.preset, "dragon");
});

// from ryoku/hub/quickshell/studio/editor/Studio.test.mjs
test("Studio: planes, sizes, frames, budget and restacking as the Hub's tests expect", () => {
  assert.deepEqual(Studio.planes, ["background", "art0", "art1", "art2", "art3", "frame", "emblem"]);
  assert.deepEqual(Studio.planeSize("background"), { width: 1260, height: 1760 });
  assert.deepEqual(Studio.planeSize("emblem"), { width: 512, height: 512 });
  assert.deepEqual(Studio.planeRect("art0"), { x: 35, y: 112, width: 560, height: 390 });
  assert.deepEqual(Studio.bakedSize("art3", true), { width: 560, height: 390 });
  assert.equal(Studio.planeSize("nope"), null);
  assert.equal(Studio.framesFor(2.4), 29);
  assert.equal(Studio.framesFor("nonsense"), 12);
  assert.equal(Studio.snapLoop(9), 6);
  const still = (plane: string, extra = {}) => ({ id: "l" + plane, plane, kind: "icon", visible: true, motion: [], ...extra });
  const moving = (plane: string, extra = {}) => still(plane, { motion: [{ preset: "spin" }], ...extra });
  const refused = Studio.budget({
    loop: 2,
    layers: [moving("background"), moving("art0"), moving("art1"), still("art2", { kind: "image", src: "a.gif" }),
      still("art3", { kind: "text" }), still("emblem")],
    assets: { "a.gif": { width: 10, height: 10, frames: 12, durations: [] } },
    card: { effects: [{ id: "embers" }] },
  });
  assert.equal(refused.pixels, 630 * 880 * 24 + 3 * 560 * 390 * 24 + 1120 * 780 + 512 * 512 + 560 * 390);
  assert.equal(refused.heaviest, "background");
  assert.equal(refused.heaviestMoves, true);
  const all = Studio.budget({ loop: 6, layers: Studio.planes.map(name => moving(name)), card: { effects: [] } });
  assert.equal(all.pixels, 72 * (2 * 630 * 880 + 4 * 560 * 390 + 256 * 256));
  assert.ok(all.fraction > 1);
  const order = (ids: string[], how: Studio.Restack) => Studio.reorder(["a", "b", "c", "d"].map(id => ({ id })), ids, how).map(l => l.id).join("");
  assert.equal(order(["a", "c"], "front"), "bdac");
  assert.equal(order(["a", "b"], "forward"), "cabd");
  assert.equal(order(["c", "d"], "backward"), "acdb");
});

// from ryoku/hub/quickshell/studio/editor/Motion.test.mjs
test("Motion: presets, picture frames and puppet hinges as the Hub's tests expect", () => {
  const spin = (amount: number, speed: number) => Motion.at({ motion: [{ preset: "spin", amount, speed }] }, 0.6, 2.4).rotation;
  assert.ok(Math.abs(spin(1, 1) - 90) < 1e-9);
  assert.ok(Math.abs(spin(1, 2) - 180) < 1e-9);
  assert.ok(Math.abs(spin(-1, 1) + 90) < 1e-9);
  assert.deepEqual(Motion.at({}, 0.5, 2.4), { dx: 0, dy: 0, rotation: 0, scale: 1, skewX: 0, opacity: 1 });
  const blink = { motion: [{ preset: "blink", amount: 1, speed: 1 }] };
  assert.equal(Motion.at(blink, 0.5, 1).opacity, 1);
  assert.equal(Motion.at(blink, 0.9, 1).opacity, 0);
  const info = { frames: 3, durations: [100, 300, 100] };
  assert.deepEqual([0, 0.099, 0.1, 0.4, 0.5, 1.15, -0.05].map(t => Motion.assetFrame(info, t)), [0, 0, 1, 2, 0, 1, 2]);
  assert.equal(Motion.assetFrame([100, 100, 100, 100], 0.19999999999999998), 2);
  assert.equal(Motion.assetFrame({ frames: 4, durations: [0, 0, 0, 0] }, 0.25), 2);
  const base = { id: "base", w: 0.1, h: 0.4, x: 0.5, y: 0.3, pivotY: 0, rotation: 0, skewX: 0, motion: [{ preset: "puppet" }] };
  const tip = { ...base, id: "tip", y: 0.7, parentPart: "base", motion: [{ preset: "puppet", phase: 0.1 }] };
  const end = { ...base, id: "end", y: 0.9, parentPart: "tip", motion: [] };
  const parts = { base, tip, end };
  const joint = (l: Motion.Part, t: number) => Motion.joint(l, Motion.at(l, t, 2), parts, 1000, 1000, t, 2);
  const offset = (p: { x: number; y: number; rotation: number }, sign: number) =>
    [p.x - sign * 200 * Math.sin(p.rotation * Math.PI / 180), p.y + sign * 200 * Math.cos(p.rotation * Math.PI / 180)];
  const same = (a: number[], b: number[]) => assert.ok(Math.hypot(a[0] - b[0], a[1] - b[1]) < 1e-6);
  for (const t of [0, 0.25, 0.5, 0.75, 1, 1.25, 1.75, 2]) {
    const a = joint(base, t), b = joint(tip, t), c = joint(end, t);
    same(offset(a, -1), [500, 100]);
    same(offset(a, 1), offset(b, -1));
    same(offset(b, 1), [c.x, c.y]);
  }
  assert.notEqual(joint(base, 0.5).x, 500);
});

// from ryoku/hub/quickshell/components/about/PinLayout.test.mjs
test("PinLayout: the pin keeps its anchor and clears the code as the Hub's tests expect", () => {
  const at = (size: number) => PinLayout.position({ pinMoved: true, pinX: 0, pinY: 1 }, size, 630, 880, null);
  assert.deepEqual(at(70), { x: 0, y: 810 });
  assert.equal(at(161).y, 719);
  const sticker = { back: true, finish: "orbit", large: true, details: true, pinMoved: true, pinX: 1, pinY: 1 };
  const code = PinLayout.posterCode(sticker, 630, 880);
  assert.equal(code.width, 196);
  assert.equal(code.height, 239);
  const pin = PinLayout.position(sticker, 116, 630, 880, code);
  assert.ok(pin.x + 116 < code.x || pin.y + 116 < code.y);
});

// from ryoku/hub/quickshell/components/about/scenes/SceneView.test.mjs
test("Dragon: Moonfang's pose loops and its meshes stay bounded as the Hub's tests expect", () => {
  const rest = Dragon.pose(0), end = Dragon.pose(2 * Math.PI);
  for (const key of ["yaw", "nod", "roll", "gape", "lid", "rise", "gaze"] as const)
    assert.ok(Math.abs(rest[key] - end[key]) < 1e-6, key + " must loop");
  assert.ok(Dragon.pose(3.71).lid < 0.06 && rest.lid > 0.99);
  const left = Dragon.pose(1.65), right = Dragon.pose(4.8);
  assert.ok(left.yaw > 12 && right.yaw < -12 && left.gaze > 0.9 && right.gaze < -0.9);
  assert.ok(right.gape > left.gape + 5);
  const builders = { island: DragonIsland.island, body: DragonBody.body, skull: Dragon.skull, jaw: Dragon.jaw,
    iris: Dragon.iris, pupil: Dragon.pupil, flame: DragonIsland.flame };
  let count = 0;
  for (const [name, build] of Object.entries(builders)) {
    const { triangles } = DragonMesh.part(name, build);
    assert.ok(triangles.length > 0, name);
    count += triangles.length;
    for (const [a, b, c, color] of triangles) {
      assert.match(color, /^#[0-9a-f]{6}$/i);
      for (const vertex of [a, b, c]) assert.ok(vertex.length === 3 && vertex.every(n => Math.abs(n) <= 200));
    }
  }
  assert.ok(count < 16000);
  const { positions, colors } = DragonMesh.buffers(DragonMesh.part("iris", Dragon.iris));
  assert.deepEqual(Object.keys(positions[0]), ["x", "y", "z"]);
  assert.deepEqual(colors[0], { x: 0xfc / 255, y: 0x94 / 255, z: 0x51 / 255, w: 1 });
});

test("the Vite build bundles the Hub's own files from this tree", async () => {
  const result = await build({
    configFile: `${app}vite.config.ts`, logLevel: "silent",
    build: { write: false, outDir: tmpdir(), lib: { entry: `${app}src/shared/studio/index.ts`, formats: ["es"] } },
  });
  const [chunk] = ([result].flat() as Rollup.RollupOutput[])[0].output;
  assert.ok(chunk.type === "chunk");
  const ids = chunk.moduleIds.filter(id => id.endsWith(".js"));
  assert.ok(ids.includes(hub + "studio/editor/Studio.js"), ids.join("\n"));
  assert.ok(ids.every(id => id.startsWith(hub)), ids.join("\n"));
  const m = await load(chunk.code);
  assert.equal(m.Studio.framesFor(2.4), 29);
  assert.deepEqual(m.Studio.budget(null), Studio.budget(null));
});

// esbuild reads every source the app imports when the dev server starts; a raw Hub file
// stopped that scan at its `.pragma library` and left the dependencies unbundled
test("the dev server's dependency scan reads the Hub's files through the transform", async t => {
  const cacheDir = mkdtempSync(join(tmpdir(), "card-studio-scan-"));
  t.after(() => rmSync(cacheDir, { recursive: true, force: true }));
  const errors: string[] = [];
  const customLogger = createLogger("silent");
  customLogger.error = message => { errors.push(message); };
  const server = await createServer({
    configFile: `${app}vite.config.ts`, root: app, cacheDir, customLogger, server: { middlewareMode: true, ws: false },
  });
  try {
    await server.environments.client.depsOptimizer?.scanProcessing;
  } finally {
    await server.close();
  }
  assert.deepEqual(errors, []);
});
