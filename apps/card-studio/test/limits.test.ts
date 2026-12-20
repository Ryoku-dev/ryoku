// The app's copy of `ryoku-hub studio schema`. Without ryoku-hub on PATH only the checker is tested.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { test } from "node:test";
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

let schema: unknown;
try { schema = JSON.parse(execFileSync("ryoku-hub", ["studio", "schema"], { encoding: "utf8" })); } catch { /* not installed */ }
test("the installed ryoku-hub agrees", { skip: !schema && "ryoku-hub is not on PATH" }, () => {
  assert.deepEqual(checkSchema(schema), []);
});
