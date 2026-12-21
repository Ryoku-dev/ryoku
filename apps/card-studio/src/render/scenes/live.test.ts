// Pond, city and aurora draw the live world: each has its own folder, which the registry finds by
// glob, so a card no longer falls back to the _poster stills.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

for (const preset of ["pond", "city", "aurora"]) {
  test(`${preset} is a live scene module`, () => {
    const source = readFileSync(new URL(`./${preset}/index.ts`, import.meta.url), "utf8");
    assert.ok(source.includes(`worldScene("${preset}"`));
  });
}
