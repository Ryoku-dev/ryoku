// Dropped files (DS-8): takeFiles asks fitsPicture before it reads a file, so one over main's
// 32 MiB is refused without a byte of it in memory.
import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { fitsPicture } from "../src/editor/edits.ts";

test("a picture over 32 MiB does not fit", () => {
  assert.equal(fitsPicture({ size: 32 << 20 }), true);
  assert.equal(fitsPicture({ size: (32 << 20) + 1 }), false);
});

test("takeFiles checks the size before arrayBuffer", () => {
  const source = readFileSync(new URL("../src/editor/actions.ts", import.meta.url), "utf8");
  assert.ok(source.indexOf("fitsPicture(file)") > 0 && source.indexOf("fitsPicture(file)") < source.indexOf("file.arrayBuffer()"));
});
