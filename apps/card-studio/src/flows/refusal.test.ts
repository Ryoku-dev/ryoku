import assert from "node:assert/strict";
import { test } from "node:test";
import { StudioError } from "../shared/bridge.ts";
import { refusal } from "./refusal.ts";

test("Go's errors become sentences a person can act on", () => {
  assert.match(refusal(new Error("write: no space left on device"), "~/Pictures"), /disk is full/);
  assert.match(refusal(new Error("wl-copy: exit status 1"), "~/Pictures"), /clipboard/);
  assert.match(refusal(new Error("open /x: permission denied"), "~/Pictures"), /not allowed to write in ~\/Pictures/);
  assert.match(refusal(new Error("open /x: no such file or directory"), "~/Imágenes"), /^~\/Imágenes is not there/);
  assert.match(refusal(new Error("the video changed"), "~"), /video changed/);
  assert.match(refusal(new Error("picture exceeds the size limit"), "~"), /too large/);
  assert.match(refusal(new Error("???"), "~"), /could not be made/);
  assert.match(refusal(new StudioError("x", "timeout"), "~"), /took too long/);
  assert.match(refusal(new StudioError("x", "missing"), "~"), /card tool is missing/);
  // the refusals main raises itself already are sentences
  assert.equal(refusal(new StudioError("Share a video as the original PNG.", "input"), "~"), "Share a video as the original PNG.");
});
