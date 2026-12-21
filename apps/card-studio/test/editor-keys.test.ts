// The stage's keys against the hints the tool plates show: a hinted letter the stage ignored (the
// picture chooser's I) looked like a broken key.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { STAGE_KEYS } from "../src/editor/session.ts";

test("every letter a tool plate hints is a key the stage takes, I the picture chooser", () => {
  const tools = readFileSync(join(import.meta.dirname, "../src/editor/tools.tsx"), "utf8");
  const hinted = [...tools.matchAll(/shortcut(?:=|: )"([A-Z])"/g)].map(m => m[1].toLowerCase());
  assert.deepEqual(hinted.sort(), ["b", "h", "i", "l", "o", "p", "r", "t", "v"]);
  for (const letter of hinted) assert.ok(STAGE_KEYS[letter], `${letter.toUpperCase()} is hinted, and the stage ignores it`);
  assert.equal(STAGE_KEYS.i, "picture");
});
