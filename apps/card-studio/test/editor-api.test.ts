// The editor's calls to main as the workspace sees them: Go's one-word refusals of Exact preview
// once reached the person as "changed".
import assert from "node:assert/strict";
import { test } from "node:test";
import * as api from "../src/editor/api.ts";

test("Exact preview says a stale or busy design in Project.qml's words, and passes the rest on", async () => {
  let answer = "changed";
  Object.assign(globalThis, { window: { studio: { invoke: async () => ({ ok: false, error: { kind: "error", message: answer } }) } } });
  await assert.rejects(api.render("0123456789ab", "0".repeat(32)), { message: "The design changed while it was being drawn. Try again with the latest version." });
  answer = "busy";
  await assert.rejects(api.render("0123456789ab", "0".repeat(32)), { message: "This design is already being packed. Wait for it to finish and try again." });
  answer = "no display";
  await assert.rejects(api.render("0123456789ab", "0".repeat(32)), { message: "no display", kind: "error" });
});
