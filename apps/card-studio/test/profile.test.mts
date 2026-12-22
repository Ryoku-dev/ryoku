// Your card's writes (WP10a): the pairs `profile set` takes, and that a write runs only `profile`,
// against a fake ryoku-hub on PATH. The channels themselves run in the sandbox journey
// (src/sections/current/current-ui.test.mjs), where the real main process checks them.
import assert from "node:assert/strict";
import { chmod, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, before, test } from "node:test";
import { argument, profileRun } from "../electron/profile-edit.mts";

let dir = "", calls = "";

before(async () => {
  dir = await mkdtemp(join(tmpdir(), "card-studio-profile-"));
  process.env.XDG_RUNTIME_DIR = dir;
  calls = join(dir, "calls");
  await writeFile(join(dir, "ryoku-hub"), `#!/bin/sh
echo "$*" >> "${"$"}XDG_RUNTIME_DIR/calls"
printf '{}\\n'
`);
  await chmod(join(dir, "ryoku-hub"), 0o755);
  process.env.PATH = `${dir}:${process.env.PATH}`;
  process.env.RYOKU_STUDIO_SURFACE = "window";
});
after(() => rm(dir, { recursive: true, force: true }));

test("text stays text and everything else is JSON", () => {
  assert.equal(argument("hero.zoom", 1.4), "hero.zoom=1.4");
  assert.equal(argument("text.name", "2026"), "text.name=2026");
  assert.equal(argument("text.name", 2026), "text.name=2026");
  assert.equal(argument("text.epithets", ["Daybreak", "Kite"]), 'text.epithets=["Daybreak","Kite"]');
  assert.equal(argument("blocks", { specs: true }), 'blocks={"specs":true}');
  assert.equal(argument("hero.invert", false), "hero.invert=false");
});

test("a profile write runs the one hub command and sends nothing anywhere", async () => {
  await profileRun(["set", "hero.zoom=1.4"]);
  const lines = (await readFile(calls, "utf8")).trim().split("\n");
  assert.deepEqual(lines, ["profile set hero.zoom=1.4"]);
});
