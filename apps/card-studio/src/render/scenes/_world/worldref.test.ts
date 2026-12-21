// worldref.sh against the rig: a tap meets the ground where the rig's hitGround says (World.qml's
// own answers (0, 0) until Qt has drawn the camera once), the caller's environment never reaches
// qml, and a run that saves no picture fails and leaves none. It draws through weston and Qt, so
// it skips where either is missing.
// Run: node --import ./src/qmljs/hook.mjs --test src/render/scenes/_world/worldref.test.ts
import assert from "node:assert/strict";
import { execFile, spawnSync } from "node:child_process";
import { existsSync, mkdtempSync, rmSync, statSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { worlds } from "../view.ts";
import { createRig } from "./rig.ts";

const tool = join(import.meta.dirname, "worldref.sh");
const skip = existsSync("/usr/lib/qt6/bin/qml") && spawnSync("sh", ["-c", "command -v weston"]).status === 0
  ? false : "needs weston and /usr/lib/qt6/bin/qml";

// a caller whose Qt settings would leave Qt Quick 3D blank, were they to reach qml
const env = { ...process.env, QT_QUICK_BACKEND: "software" };
const worldref = (state: object, out: string) => new Promise<{ code: number; log: string }>(done =>
  execFile(tool, [JSON.stringify(state), out], { env, timeout: 90_000 }, (error, _stdout, log) =>
    done({ code: error ? Number(error.code ?? 128) : 0, log })));

test("a tap meets the ground where the rig's hitGround does", { skip, timeout: 120_000 }, async t => {
  const dir = mkdtempSync(join(tmpdir(), "worldref-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  // the three worlds SceneView taps (SceneView.qml:83-91), turned as their templates are
  await Promise.all(([["pond", 0, [0.62, 0.72]], ["city", 10, [0.5, 0.7]], ["aurora", -15, [0.4, 0.8]]] as const)
    .map(async ([preset, yaw, tap]) => {
      const out = join(dir, `${preset}.png`);
      const { code, log } = await worldref({ preset, yaw, tap }, out);
      assert.equal(code, 0, log);
      // a drawn world is 0.9 to 1.9 MB of PNG; a blank View3D saves about 9 kB of black
      assert.ok(statSync(out).size > 100_000, `${preset}: the picture is blank`);
      const [x, y] = (log.match(/worldref ground (\S+) (\S+)/) ?? assert.fail(log)).slice(1).map(Number);
      const rig = createRig(worlds.indexOf(preset));
      rig.pose({ yaw, pitch: 0, zoom: 1, opening: 0 });
      const hit = rig.hitGround(tap[0] * 1260, tap[1] * 1760, 1260, 1760);
      assert.ok(Math.hypot(x - hit.x, y - hit.y) < 0.05, `${preset}: Qt met the ground at ${x}, ${y}, the rig at ${hit.x}, ${hit.y}`);
    }));
});

test("a run that saves no picture fails and leaves none", { skip, timeout: 120_000 }, async t => {
  const dir = mkdtempSync(join(tmpdir(), "worldref-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const stale = join(dir, "stale.png");
  writeFileSync(stale, "an older picture");
  assert.equal((await worldref({ preset: "nope" }, stale)).code, 2);
  assert.equal(existsSync(stale), false);
  assert.equal((await worldref({ preset: "mesh" }, join(dir, "missing", "out.png"))).code, 1);
});
