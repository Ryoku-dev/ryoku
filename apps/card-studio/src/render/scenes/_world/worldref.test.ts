// worldref.sh against the rig: a tap meets the ground where the rig's hitGround says (World.qml's
// own answers (0, 0) until Qt has drawn the camera once), the caller's environment never reaches
// qml, and a run that saves no picture fails and leaves none. It draws through weston and Qt, so
// it skips where either is missing, and runs in a sandbox box as every test does (design.md R1).
// Run: node --import ./src/qmljs/hook.mjs --test src/render/scenes/_world/worldref.test.ts
import assert from "node:assert/strict";
import { existsSync, mkdtempSync, statSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { sandbox } from "../../../../scripts/sandbox.mjs";
import { worlds } from "../view.ts";
import { createRig } from "./rig.ts";

const tool = join(import.meta.dirname, "worldref.sh");
const weston = (process.env.PATH ?? "").split(":").some(dir => existsSync(join(dir, "weston")));
const skip = existsSync("/usr/lib/qt6/bin/qml") && weston ? false : "needs weston and /usr/lib/qt6/bin/qml";

// a box whose caller has Qt settings that would leave Qt Quick 3D blank, were they to reach qml
async function inBox(t: test.TestContext) {
  const box = await sandbox();
  t.after(() => box.close());
  const dir = mkdtempSync(join(box.env.TMPDIR, "worldref-"));
  const worldref = async (state: object, out: string) => {
    const { code, stderr } = await box.run(tool, [JSON.stringify(state), out], { env: { QT_QUICK_BACKEND: "software" } });
    return { code, log: stderr };
  };
  return { dir, worldref };
}

test("a tap meets the ground where the rig's hitGround does", { skip, timeout: 120_000 }, async t => {
  const { dir, worldref } = await inBox(t);
  // the three worlds SceneView taps (SceneView.qml:83-91), turned as their templates are
  // one at a time: each run starts a weston of its own
  for (const [preset, yaw, tap] of [["pond", 0, [0.62, 0.72]], ["city", 10, [0.5, 0.7]], ["aurora", -15, [0.4, 0.8]]] as const) {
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
  }
});

test("a run that saves no picture fails and leaves none", { skip, timeout: 120_000 }, async t => {
  const { dir, worldref } = await inBox(t);
  const stale = join(dir, "stale.png");
  writeFileSync(stale, "an older picture");
  assert.equal((await worldref({ preset: "nope" }, stale)).code, 2);
  assert.equal(existsSync(stale), false);
  assert.equal((await worldref({ preset: "mesh" }, join(dir, "missing", "out.png"))).code, 1);
});
