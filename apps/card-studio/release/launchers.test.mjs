import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { once } from "node:events";
import test from "node:test";

test("the launcher resolves symlinks and prefers the bundled Electron", (t) => {
  const root = mkdtempSync(join(tmpdir(), "card studio "));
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
    const out = execFileSync(link, args, {
      encoding: "utf8",
      env: { ...process.env, RYOKU_STUDIO_QML: "", ELECTRON_RUN_AS_NODE: "1", __QUICKSHELL_CRASH_INFO_FD: "9" },
    });
    assert.deepEqual(out.split("\n"), [electron, root, ...args, ""]);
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
[ -z "$ELECTRON_RUN_AS_NODE$RYOKU_STUDIO_CLASSIC" ] || exit 2
printf '%s\\n' "$@" "$RYOKU_STUDIO_START" "$QT_SCREEN_SCALE_FACTORS"
`, { mode: 0o755 });
  const env = {
    HOME: root, XDG_RUNTIME_DIR: root, XDG_CONFIG_HOME: join(root, "config"),
    XDG_DATA_HOME: join(root, "data"), XDG_CACHE_HOME: join(root, "cache"), XDG_STATE_HOME: join(root, "state"),
    PATH: join(root, "bin") + ":/usr/bin:/bin",
    RYOKU_STUDIO_QML: join(root, "QML Studio"), RYOKU_STUDIO_START: "design/0123456789ab",
    QT_SCREEN_SCALE_FACTORS: "DP-1=0.8", RYOKU_STUDIO_CLASSIC: "1", ELECTRON_RUN_AS_NODE: "1",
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

test("a later crash returns the Electron status", (t) => {
  const { launcher, env } = fixture(t, "sleep 10.1\nexit 17\n");
  assert.throws(() => execFileSync(launcher, { env }), { status: 17 });
});
