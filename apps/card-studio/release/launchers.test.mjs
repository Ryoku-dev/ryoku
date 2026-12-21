import assert from "node:assert/strict";
import { execFileSync, spawn, spawnSync } from "node:child_process";
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { once } from "node:events";
import test from "node:test";

test("the launcher resolves symlinks and prefers the bundled Electron", (t) => {
  // GNU env reads any word holding '=' as an assignment, so the bundle path holds one
  const root = mkdtempSync(join(tmpdir(), "card studio a=b "));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const launcher = join(root, "bin/ryoku-card-studio");
  const link = join(root, "launch");
  mkdirSync(join(root, "bin"));
  copyFileSync(new URL("../bin/ryoku-card-studio", import.meta.url), launcher);
  symlinkSync(launcher, link);
  const args = ["--section", "design", "--project", "0123456789ab", "a b", ""];
  for (const dir of ["node_modules/electron/dist", "electron"]) {
    mkdirSync(join(root, dir), { recursive: true });
    const electron = join(root, dir, "electron");
    writeFileSync(electron, '#!/bin/sh\n[ -z "$ELECTRON_RUN_AS_NODE$__QUICKSHELL_CRASH_INFO_FD" ] || exit 1\nprintf "%s\\n" "$0" "$@"\n', { mode: 0o755 });
    for (const argv of [args, []]) {
      const out = execFileSync(link, argv, {
        encoding: "utf8",
        env: { ...process.env, RYOKU_STUDIO_QML: "", ELECTRON_RUN_AS_NODE: "1", __QUICKSHELL_CRASH_INFO_FD: "9" },
      });
      assert.deepEqual(out.split("\n"), [electron, root, ...argv, ""]);
    }
  }
});

function fixture(t, script) {
  const root = mkdtempSync(join(tmpdir(), "studio fallback "));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  mkdirSync(join(root, "bin"));
  mkdirSync(join(root, "electron"));
  const launcher = join(root, "bin/ryoku-card-studio");
  copyFileSync(new URL("../bin/ryoku-card-studio", import.meta.url), launcher);
  writeFileSync(join(root, "electron/electron"), "#!/bin/sh\n" + script, { mode: 0o755 });
  writeFileSync(join(root, "bin/qs"), `#!/bin/sh
[ -z "$ELECTRON_RUN_AS_NODE$RYOKU_STUDIO_QML$RYOKU_STUDIO_LOCK" ] || exit 2
printf '%s\\n' "$@" "$RYOKU_STUDIO_START" "$QT_SCREEN_SCALE_FACTORS"
`, { mode: 0o755 });
  const env = {
    HOME: root, XDG_RUNTIME_DIR: root, XDG_CONFIG_HOME: join(root, "config"),
    XDG_DATA_HOME: join(root, "data"), XDG_CACHE_HOME: join(root, "cache"), XDG_STATE_HOME: join(root, "state"),
    PATH: join(root, "bin") + ":/usr/bin:/bin",
    RYOKU_STUDIO_QML: join(root, "QML Studio"), RYOKU_STUDIO_START: "design/0123456789ab",
    QT_SCREEN_SCALE_FACTORS: "DP-1=0.8", ELECTRON_RUN_AS_NODE: "1",
  };
  return { launcher, env };
}

test("no WebGL2 or an early failure starts QML on the requested section", (t) => {
  for (const status of [78, 1, 0]) {
    const { launcher, env } = fixture(t, 'exit "$STATUS"\n');
    const output = execFileSync(launcher, { encoding: "utf8", env: { ...env, STATUS: String(status) } });
    assert.equal(output, status ? ["-p", env.RYOKU_STUDIO_QML, env.RYOKU_STUDIO_START, env.QT_SCREEN_SCALE_FACTORS, ""].join("\n") : "");
  }
});

for (const signal of ["TERM", "INT", "HUP"]) {
  test("forwarding " + signal + " keeps the child status without starting QML", { timeout: 5000 }, async (t) => {
    const { launcher, env } = fixture(t, `trap 'exit 19' ${signal}
echo ready
while :; do sleep 0.02; done
`);
    const child = spawn(launcher, { env, detached: true, stdio: ["ignore", "pipe", "inherit"] });
    t.after(() => { if (child.exitCode === null) { try { process.kill(-child.pid, "SIGKILL"); } catch {} } });
    const exited = once(child, "close");
    const [ready] = await once(child.stdout, "data");
    assert.equal(String(ready), "ready\n");
    child.kill("SIG" + signal);
    assert.deepEqual(await exited, [19, null]);
  });
}

test("an outside signal ends the launcher with its status and opens nothing", (t) => {
  for (const status of [129, 130, 137, 143]) {
    const { launcher, env } = fixture(t, 'exit "$STATUS"\n');
    const run = spawnSync(launcher, { encoding: "utf8", env: { ...env, STATUS: String(status) } });
    assert.deepEqual([run.status, run.stdout], [status, ""]);
    assert.match(run.stderr, /stopped by a signal/);
  }
});

test("the fallback says why on stderr", (t) => {
  for (const [status, reason] of [[78, /no WebGL2/], [1, /status 1/]]) {
    const { launcher, env } = fixture(t, 'exit "$STATUS"\n');
    const run = spawnSync(launcher, { encoding: "utf8", env: { ...env, STATUS: String(status) } });
    assert.match(run.stderr, reason);
    assert.match(run.stderr, /opening the QML Studio/);
  }
});

test("with RYOKU_STUDIO_QML unset the QML Studio is the Hub's studio folder", (t) => {
  const { launcher, env } = fixture(t, "exit 1\n");
  const { RYOKU_STUDIO_QML: _unused, ...bare } = env;
  const studio = join(env.XDG_CONFIG_HOME, "quickshell/hub/studio");
  mkdirSync(studio, { recursive: true });
  const out = execFileSync(launcher, { encoding: "utf8", env: bare, stdio: ["ignore", "pipe", "ignore"] });
  assert.equal(out.split("\n")[1], studio);
  rmSync(studio, { recursive: true });
  assert.equal(spawnSync(launcher, { env: bare }).status, 1);
});

test("fallbacks under the launcher's lock start one QML Studio", { timeout: 10000 }, async (t) => {
  const { launcher, env } = fixture(t, "exit 1\n");
  writeFileSync(join(env.HOME, "bin/qs"), '#!/bin/sh\necho "$$" >> "$HOME/qs.log"\nsleep 2\n', { mode: 0o755 });
  const lock = { ...env, RYOKU_STUDIO_LOCK: join(env.HOME, "ryoku-card-studio.lock") };
  const runs = [0, 1].map(() => spawn(launcher, { env: lock, stdio: "ignore" }));
  const codes = await Promise.all(runs.map(async (run) => (await once(run, "exit"))[0]));
  assert.deepEqual(codes.sort(), [0, 75]);
  assert.equal(readFileSync(join(env.HOME, "qs.log"), "utf8").trim().split("\n").length, 1);
});

test("a later crash returns the Electron status", (t) => {
  const { launcher, env } = fixture(t, "sleep 10.1\nexit 17\n");
  assert.throws(() => execFileSync(launcher, { env }), { status: 17 });
});
