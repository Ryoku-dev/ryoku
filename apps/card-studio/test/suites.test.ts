// Every test file in the app runs in `npm test` or `npm run test:ui`. Tests kept beside the code
// in src/ once sat outside both globs and never ran (the renderer's, WP2).
import assert from "node:assert/strict";
import { globSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

const app = join(import.meta.dirname, "..");

test("npm test and test:ui run every test file in the app", () => {
  const { scripts } = JSON.parse(readFileSync(join(app, "package.json"), "utf8"));
  const globs = [scripts.test, scripts["test:ui"]].flatMap((line: string) => [...line.matchAll(/'([^']+)'/g)].map(m => m[1]));
  const run = new Set(globSync(globs, { cwd: app }));
  const files = globSync(["src/**/*.test.*", "test/**/*.test.*", "electron/**/*.test.*"], { cwd: app });
  assert.ok(files.includes("test/suites.test.ts"));
  assert.deepEqual(files.filter(file => !run.has(file)), []);
});
