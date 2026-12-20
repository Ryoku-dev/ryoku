import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { mkdtemp, rename, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { watchProject } from "../electron/watch.mts";

test("a rename over project.json is one event with the new md5", async t => {
  const dir = await mkdtemp(join(tmpdir(), "card-studio-watch-"));
  t.after(() => rm(dir, { recursive: true, force: true }));
  await writeFile(join(dir, "project.json"), "{}");
  const seen: { id: string; md5: string }[] = [];
  const stop = watchProject(dir, "0123456789ab", event => seen.push(event));
  t.after(stop);
  // Go writes a temporary file and renames it over project.json
  await writeFile(join(dir, ".project.json.tmp"), '{"name":"next"}');
  await rename(join(dir, ".project.json.tmp"), join(dir, "project.json"));
  await writeFile(join(dir, "thumb.png"), "not the project");
  await new Promise(done => setTimeout(done, 400));
  assert.deepEqual(seen, [{ id: "0123456789ab", md5: createHash("md5").update('{"name":"next"}').digest("hex") }]);
});
