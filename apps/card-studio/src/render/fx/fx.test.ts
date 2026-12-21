// The ports against the Hub's shaders: the same uniforms by name and type, and the hash in each
// port's header still that of the .frag in the tree, so a Hub shader that changes fails here until
// someone ports it again. Run: node --import ./src/qmljs/hook.mjs --test src/render/fx/fx.test.ts
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";
import { cells } from "./fixtures.ts";

const fx = new URL("./", import.meta.url);
const shaders = new URL("../../../../../ryoku/hub/quickshell/shaders/", import.meta.url);

test("every port keeps its shader's uniforms and names the shader it came from", () => {
  const ids = readdirSync(fx, { withFileTypes: true }).filter(entry => entry.isDirectory() && entry.name !== "parity").map(entry => entry.name);
  assert.equal(ids.length, 11);
  for (const id of ids) {
    const qt = readFileSync(new URL(`${id}.frag`, shaders), "utf8");
    const port = readFileSync(new URL(`${id}/${id}.frag`, fx), "utf8");
    const block = qt.match(/uniform\s+buf\s*\{([^}]*)\}/)?.[1] ?? "";
    const wanted = [...block.matchAll(/(\w+)\s+(\w+)\s*;/g), ...qt.matchAll(/uniform\s+(sampler2D)\s+(\w+)\s*;/g)]
      .map(([, type, name]) => `${type} ${name}`).filter(uniform => uniform !== "mat4 qt_Matrix");
    const have = [...port.matchAll(/^uniform\s+(\w+)\s+(\w+)\s*;/gm)].map(([, type, name]) => `${type} ${name}`);
    assert.deepEqual(have.sort(), wanted.sort(), id);
    const hash = createHash("sha256").update(qt).digest("hex").slice(0, 12);
    assert.ok(port.includes(`shaders/${id}.frag (sha256 ${hash})`), `${id}.frag changed in the Hub: port it again`);
  }
});

test("a value with choices draws a cell per choice, and t moves sweep as a looped card", () => {
  const sheet = cells("sweep", new URLSearchParams("t=0.3|0.9&cut=22&tint=%23d9a441"), 100, 50);
  assert.deepEqual(sheet.map(cell => cell.rect), [[0, 0, 50, 50], [50, 0, 50, 50]]);
  assert.deepEqual(sheet.map(({ params }) => [params.cut, params.tint, params.time]), [[22, "#d9a441", 0.3], [22, "#d9a441", 0.9]]);
  assert.deepEqual(sheet.map(({ params }) => Math.round((params.pos as number) * 1e9) / 1e9), [0.05, 0.95]);
});
