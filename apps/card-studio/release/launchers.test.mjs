import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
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
      env: { ...process.env, ELECTRON_RUN_AS_NODE: "1", __QUICKSHELL_CRASH_INFO_FD: "9" },
    });
    assert.deepEqual(out.split("\n"), [electron, root, ...args, ""]);
  }
});
