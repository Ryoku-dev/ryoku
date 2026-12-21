// WP3-F3: a card that turns draws into the margin around its box, and the view does not clip it.
// The built app, through scripts/shot.mjs in a sandbox (npm run build first); synthetic card only.
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { test } from "node:test";
import { inflateSync } from "node:zlib";
import { sandbox } from "../../../scripts/sandbox.mjs";

const app = join(import.meta.dirname, "..", "..", "..");

// the pixels of an 8-bit RGB or RGBA PNG; `painted` says a pixel differs from the corner, the page behind the card
function pixels(png) {
  let width = 0, height = 0, channels = 4;
  const data = [];
  for (let at = 8; at < png.length;) {
    const length = png.readUInt32BE(at), type = png.toString("latin1", at + 4, at + 8);
    if (type === "IHDR") {
      [width, height] = [png.readUInt32BE(at + 8), png.readUInt32BE(at + 12)];
      assert.equal(png[at + 16], 8);
      channels = png[at + 17] === 6 ? 4 : 3;
    }
    if (type === "IDAT") data.push(png.subarray(at + 8, at + 8 + length));
    at += length + 12;
  }
  const raw = inflateSync(Buffer.concat(data)), stride = width * channels, rows = [];
  for (let y = 0, from = 0; y < height; y++, from += stride + 1) {
    const filter = raw[from], row = Buffer.from(raw.subarray(from + 1, from + 1 + stride)), up = rows[y - 1];
    for (let i = 0; i < stride; i++) {
      const a = i >= channels ? row[i - channels] : 0, b = up ? up[i] : 0, c = up && i >= channels ? up[i - channels] : 0;
      const p = a + b - c, pa = Math.abs(p - a), pb = Math.abs(p - b), pc = Math.abs(p - c);
      row[i] = (row[i] + (filter === 1 ? a : filter === 2 ? b : filter === 3 ? (a + b) >> 1 : filter === 4 ? (pa <= pb && pa <= pc ? a : pb <= pc ? b : c) : 0)) & 255;
    }
    rows.push(row);
  }
  const same = (x, y) => [0, 1, 2].every(k => rows[y][x * channels + k] === rows[0][k]);
  return { width, height, painted: (x, y) => !same(x, y) };
}

test("a tilted card draws into its margin when it bleeds", { timeout: 180_000 }, async t => {
  const box = await sandbox();
  box.mockEngine();
  t.after(() => box.close());
  const shoot = async name => {
    const out = join(box.root, name + ".png");
    const { code, stderr } = await box.run(process.execPath, [join(app, "scripts/shot.mjs"), `#/harness/card/crest?live=1&tilt=1,0&w=694&h=1280&bleed=${name === "bleed" ? 1 : 0}`, out, "--size", "694x1280"]);
    assert.equal(code, 0, stderr);
    return pixels(await readFile(out));
  };
  // the card's top is row 200 of 1280; a full tilt lifts its near corner about 17 units above that
  const above = shot => { let n = 0; for (let y = 150; y < 199; y++) for (let x = 0; x < shot.width; x += 2) if (shot.painted(x, y)) n++; return n; };
  const bleeding = await shoot("bleed");
  assert.ok(above(bleeding) > 5, "the near edge reaches into the top margin");
  // the far corners of the margin stay empty
  for (const [x, y] of [[2, 2], [691, 2], [2, 1277], [691, 1277]]) assert.equal(bleeding.painted(x, y), false);
});
