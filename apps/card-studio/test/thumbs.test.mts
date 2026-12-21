// The thumbnail cache (DS-10): a cut-short file is a miss, and a write leaves no half file.
import assert from "node:assert/strict";
import { mkdtemp, readdir, rm, truncate } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { readThumb, writeThumb } from "../electron/thumbs.mts";

const png = Buffer.concat([Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]), Buffer.alloc(40, 1), Buffer.from("IEND\xaeB`\x82", "latin1")]);

test("a whole PNG reads back and a truncated one is a miss", async t => {
  const dir = await mkdtemp(join(tmpdir(), "thumbs-"));
  t.after(() => rm(dir, { recursive: true, force: true }));
  await writeThumb(dir, "a.png", png);
  assert.deepEqual(await readdir(dir), ["a.png"], "no .part is left behind");
  assert.equal(Buffer.compare(Buffer.from((await readThumb(dir, "a.png"))!), png), 0);
  await truncate(join(dir, "a.png"), 30);
  assert.equal(await readThumb(dir, "a.png"), null);
  assert.equal(await readThumb(dir, "missing.png"), null);
});
