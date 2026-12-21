// The app's copy of `ryoku-hub studio schema`, against the ryoku-hub this worktree builds.
import assert from "node:assert/strict";
import { test } from "node:test";
import { access } from "../electron/gates.mts";
import { sandbox } from "../scripts/sandbox.mjs";
import { checkSchema, SCHEMA } from "../src/shared/limits.ts";

test("checkSchema names every value that differs", () => {
  assert.deepEqual(checkSchema(structuredClone(SCHEMA)), []);
  const changed = structuredClone(SCHEMA) as typeof SCHEMA & { limits: { layers: number } };
  changed.limits.layers = 65;
  changed.effects = [...SCHEMA.effects, "new"];
  assert.deepEqual(checkSchema(changed), [
    "limits.layers: expected 64, ryoku-hub says 65",
    `effects: expected ${JSON.stringify(SCHEMA.effects)}, ryoku-hub says ${JSON.stringify(changed.effects)}`,
  ]);
});

test("this worktree's ryoku-hub agrees", { timeout: 300_000 }, async t => {
  const box = await sandbox();
  t.after(() => box.close());
  const { code, stdout, stderr } = await box.run("ryoku-hub", ["studio", "schema"]);
  assert.equal(code, 0, stderr);
  const schema = JSON.parse(stdout);
  // checkSchema skips what the app does not pin, such as capabilities; R23 reads those
  assert.deepEqual(checkSchema(schema), []);
  assert.equal(access(schema).readOnly, null, JSON.stringify(schema.capabilities));
});
