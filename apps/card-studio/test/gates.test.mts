import assert from "node:assert/strict";
import { test } from "node:test";
import { access, hasWebGL2, NEEDED } from "../electron/gates.mts";

test("WebGL2 needs a real context and a feature list that does not switch WebGL off", () => {
  const yes = { webgl2: true };
  // Electron 43 under SwiftShader and on the GPU, as measured in the sandbox
  assert.equal(hasWebGL2({ webgl: "enabled" }, yes), true);
  assert.equal(hasWebGL2({ webgl: "enabled_readback" }, yes), true);
  assert.equal(hasWebGL2({ webgl: "enabled", webgl2: "enabled" }, yes), true);
  // a "webgl2" entry, where Electron has one, decides over "webgl"
  assert.equal(hasWebGL2({ webgl: "enabled", webgl2: "unavailable_off" }, yes), false);
  assert.equal(hasWebGL2({ webgl: "unavailable_off" }, yes), false);
  assert.equal(hasWebGL2({ webgl: "disabled_off" }, yes), false);
  assert.equal(hasWebGL2({ webgl: "enabled" }, { webgl2: false }), false);
  // no report from the window in time, or one that is not ours
  assert.equal(hasWebGL2({ webgl: "enabled" }, null), false);
  assert.equal(hasWebGL2({ webgl: "enabled" }, { webgl2: "yes" }), false);
});

test("the store edits only when ryoku-hub lists every verb it needs", () => {
  const readOnly = "Update Ryoku to edit designs here.";
  assert.deepEqual(access({ limits: {} }), { capabilities: [], readOnly });
  assert.deepEqual(access(null), { capabilities: [], readOnly });
  assert.deepEqual(access({ capabilities: "save-base" }), { capabilities: [], readOnly });
  assert.deepEqual(access({ capabilities: NEEDED.slice(1) }).readOnly, readOnly);
  assert.deepEqual(access({ capabilities: [...NEEDED, "later", 7] }), { capabilities: [...NEEDED, "later"], readOnly: null });
  assert.deepEqual(NEEDED, ["save-base", "save-copy", "import-file-only", "render-base", "render-copy", "pack-lease"]);
});
