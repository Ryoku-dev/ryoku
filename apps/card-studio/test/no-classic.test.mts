// R33: one window. The classic QML window, its IPC call and its rail button stay gone.
import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { test } from "node:test";

const app = (path: string) => new URL(`../${path}`, import.meta.url);
const studio = new URL("../../../ryoku/hub/quickshell/studio/", import.meta.url);

test("the classic QML window is gone and the QML studio opens every section itself", () => {
  assert.equal(existsSync(new URL("classic.qml", studio)), false);
  for (const file of ["shell.qml", "StudioWindow.qml", "StudioBody.qml"]) {
    assert.doesNotMatch(readFileSync(new URL(file, studio), "utf8"), /STUDIO_CLASSIC|studio-classic|\bclassic\b/, file);
  }
});

test("no IPC call or rail button hands a section to a classic window", () => {
  for (const file of ["electron/ipc/core.mts", "src/shared/api/core.ts", "src/shell/shell.tsx"]) {
    assert.doesNotMatch(readFileSync(app(file), "utf8"), /open-classic|openClassic/, file);
  }
  assert.doesNotMatch(readFileSync(app("src/shell/shell.tsx"), "utf8"), /Classic card/);
});
