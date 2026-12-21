import assert from "node:assert/strict";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { readMotionScale } from "../electron/motion.mts";

test("the look's motion scale is shell.json's theme.motion.scale, else 1, as Lithic.qml reads it", async () => {
  const dir = await mkdtemp(join(tmpdir(), "card-studio-theme-"));
  try {
    const file = join(dir, "shell.json");
    const scaled = async (text: string) => { await writeFile(file, text); return readMotionScale(file); };
    assert.equal(await scaled('{"theme":{"motion":{"scale":1.5}}}'), 1.5);
    assert.equal(await scaled('{"theme":{"motion":{"scale":0}}}'), 1);
    assert.equal(await scaled('{"theme":{"motion":{"scale":"fast"}}}'), 1);
    assert.equal(await scaled('{"theme":{}}'), 1);
    assert.equal(await scaled("not json"), 1);
    assert.equal(await readMotionScale(join(dir, "missing.json")), 1);
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
});
