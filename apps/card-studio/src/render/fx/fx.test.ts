// The ports against the Hub's shaders, the params a pass takes and the guards of the QML check.
// A Hub shader that changes fails here until someone ports it again. Run:
//   node --import ./src/qmljs/hook.mjs --test src/render/fx/fx.test.ts
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { mkdirSync, mkdtempSync, readdirSync, readFileSync } from "node:fs";
import { registerHooks } from "node:module";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import * as THREE from "three";
import { sandbox } from "../../../scripts/sandbox.mjs";
import type { PassModule, RenderContext } from "../core/types.ts";
import { cells } from "./fixtures.ts";

const fx = new URL("./", import.meta.url);
const shaders = new URL("../../../../../ryoku/hub/quickshell/shaders/", import.meta.url);
const app = fileURLToPath(new URL("../../../", import.meta.url));
const ids = readdirSync(fx, { withFileTypes: true }).filter(entry => entry.isDirectory() && entry.name !== "parity").map(entry => entry.name);
const port = (id: string) => readFileSync(new URL(`${id}/${id}.frag`, fx), "utf8");

// the passes as the app has them, their shaders read from disk where Vite's ?raw would bring them
registerHooks({
  load: (url, context, nextLoad) => url.endsWith(".frag?raw")
    ? { format: "module", source: `export default ${JSON.stringify(readFileSync(new URL(url), "utf8"))};`, shortCircuit: true }
    : nextLoad(url, context),
});
const passes: Record<string, PassModule> = {};
for (const id of ids) passes[id] = (await import(`./${id}/index.ts`)).default;

// the Hub's shader as its port must read: no #version or layout(), the block as plain uniforms
const wanted = (qt: string) => qt.replace("#version 440\n", "").replace(/layout\([^)]*\)\s*/g, "")
  .replace(/uniform buf \{([^}]*)\};/, (_, block: string) => block.split(";").map(line => line.trim())
    .filter(line => line && line !== "mat4 qt_Matrix").map(line => `uniform ${line};`).join("\n"));

// a port as the Hub wrote it: past its header, without the two helpers, tex() and sq(x) turned back
const HELPERS = ["vec4 tex(sampler2D s, vec2 c) { return texture(s, vec2(c.x, 1.0 - c.y)); }\n", "float sq(float x) { return x * x; }\n"];
function restored(text: string): string {
  text = text.split("precision highp float;\n")[1];
  for (const helper of HELPERS) text = text.replace(helper, "");
  text = text.replace(/\btex\(/g, "texture(");
  for (let at = text.search(/\bsq\(/); at >= 0; at = text.search(/\bsq\(/)) {
    let end = at + 3;
    for (let depth = 1; depth; end++) depth += text[end] === "(" ? 1 : text[end] === ")" ? -1 : 0;
    text = `${text.slice(0, at)}pow(${text.slice(at + 3, end - 1)}, 2.0)${text.slice(end)}`;
  }
  return text;
}

test("every port is its Hub shader but for the uniforms, tex() and sq(), and names its hash", () => {
  assert.equal(ids.length, 11);
  for (const id of ids) {
    const qt = readFileSync(new URL(`${id}.frag`, shaders), "utf8");
    assert.equal(restored(port(id)), wanted(qt), id);
    const hash = createHash("sha256").update(qt).digest("hex").slice(0, 12);
    assert.ok(port(id).includes(`shaders/${id}.frag (sha256 ${hash})`), `${id}.frag changed in the Hub: port it again`);
  }
});

// a renderer that keeps the material of a draw instead of drawing
function draw(id: string, params: Record<string, unknown>): THREE.RawShaderMaterial {
  let drawn: THREE.RawShaderMaterial | null = null;
  const renderer = {
    getDrawingBufferSize: (size: THREE.Vector2) => size.set(1260, 1760),
    setRenderTarget() {},
    render(scene: THREE.Scene) { drawn = (scene.children[0] as THREE.Mesh).material as THREE.RawShaderMaterial; },
  };
  passes[id].create({ renderer } as unknown as RenderContext).render(null, params, null);
  return drawn!;
}

// a size binding is the item's own, in its units, which differ from rect's pixels at any scale but 1
test("an unset uniform is zero, as an unbound property is, and no size comes from rect", () => {
  for (const id of ids) {
    for (const [name, { value }] of Object.entries(draw(id, { rect: [0, 0, 1260, 1760] }).uniforms)) {
      if (name === "qt_Rect" || name === "qt_Target") continue;
      const numbers: number[] = value === null ? [] : typeof value === "number" ? [value] : value.toArray();
      assert.ok(numbers.every(n => n === (name === "qt_Opacity" ? 1 : 0)), `${id} ${name} is ${numbers}`);
    }
  }
});

test("params reach their uniforms, and the reserved keys and a mirrored rect draw as in Qt", () => {
  const { uniforms, blending, side } = draw("foil", { rect: [630, 0, -630, 880], shift: [1, -0.5], strength: 0.5, opacity: 0.25, blend: "replace" });
  assert.deepEqual(uniforms.shift.value.toArray(), [1, -0.5]);
  assert.equal(uniforms.strength.value, 0.5);
  assert.equal(uniforms.qt_Opacity.value, 0.25);
  assert.deepEqual(uniforms.qt_Rect.value.toArray(), [630, 0, -630, 880]);
  assert.deepEqual(uniforms.qt_Target.value.toArray(), [1260, 1760]);
  assert.equal(blending, THREE.NoBlending);
  assert.equal(side, THREE.DoubleSide);
  assert.equal(draw("foil", {}).blending, THREE.CustomBlending);
});

test("a param of the wrong shape fails the draw instead of drawing zero", () => {
  const wrong: [string, string, unknown][] = [
    ["foil", "shift", { x: 1, y: 0.5 }], ["foil", "shift", new THREE.Vector2(1, 0.5)], ["foil", "shift", [1]], ["foil", "shift", "abc"],
    ["foil", "strength", "0.5"], ["foil", "strength", NaN], ["foil", "c1", [1, 0, 0]], ["design-atmosphere", "emission", "figure"],
  ];
  for (const [id, name, value] of wrong) assert.throws(() => draw(id, { [name]: value }), { message: new RegExp(`^${id}: ${name} must be`) }, `${id} ${name}`);
});

test("a value with choices draws a cell per choice, and t moves sweep as a looped card", () => {
  const sheet = cells("sweep", new URLSearchParams("t=0.3|0.9&cut=22&tint=%23d9a441"), 100, 50);
  assert.deepEqual(sheet.map(cell => cell.rect), [[0, 0, 50, 50], [50, 0, 50, 50]]);
  assert.deepEqual(sheet.map(({ params }) => [params.cut, params.tint, params.time]), [[22, "#d9a441", 0.3], [22, "#d9a441", 0.9]]);
  assert.deepEqual(sheet.map(({ params }) => Math.round((params.pos as number) * 1e9) / 1e9), [0.05, 0.95]);
});

// in a box, so nothing here can reach the session it runs from
test("the QML check draws only on a box's weston and writes outside every git tree", { timeout: 120_000 }, async t => {
  const box = await sandbox();
  t.after(() => box.close());
  const qml = await box.run("python3", ["-I", fileURLToPath(new URL("parity/qml.py", import.meta.url)), "render", "x.qml", "x.png"], { env: { WAYLAND_DISPLAY: "wayland-1" } });
  assert.equal(qml.code, 1);
  assert.match(qml.stderr, /draws only on a sandbox box's own weston/);
  const notes = mkdtempSync(join(box.env.TMPDIR, "notes-"));
  mkdirSync(join(notes, ".git"));
  // a route with no pass, so a guard that let the folder through fails before writing a picture
  for (const dir of [join(app, "../.."), join(notes, "fx", "parity")]) {
    const parity = await box.run(process.execPath, ["--import", "./src/qmljs/hook.mjs", "src/render/fx/parity/parity.mjs", dir, "#/harness/fx/nope"], { cwd: app });
    assert.equal(parity.code, 2, parity.stderr);
    assert.match(parity.stderr, /outside every git tree/);
  }
});
