// The ports against the Hub's shaders and the harness's cells.
// A Hub shader that changes fails here until someone ports it again. Run:
//   node --import ./src/qmljs/hook.mjs --test src/render/fx/fx.test.ts
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";
import { cells } from "./fixtures.ts";

const fx = new URL("./", import.meta.url);
const shaders = new URL("../../../../../ryoku/hub/quickshell/shaders/", import.meta.url);
const ids = readdirSync(fx, { withFileTypes: true }).filter(entry => entry.isDirectory() && entry.name !== "parity").map(entry => entry.name);
const port = (id: string) => readFileSync(new URL(`${id}/${id}.frag`, fx), "utf8");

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

test("a value with choices draws a cell per choice, and t moves sweep as a looped card", () => {
  const sheet = cells("sweep", new URLSearchParams("t=0.3|0.9&cut=22&tint=%23d9a441"), 100, 50);
  assert.deepEqual(sheet.map(cell => cell.rect), [[0, 0, 50, 50], [50, 0, 50, 50]]);
  assert.deepEqual(sheet.map(({ params }) => [params.cut, params.tint, params.time]), [[22, "#d9a441", 0.3], [22, "#d9a441", 0.9]]);
  assert.deepEqual(sheet.map(({ params }) => Math.round((params.pos as number) * 1e9) / 1e9), [0.05, 0.95]);
});

