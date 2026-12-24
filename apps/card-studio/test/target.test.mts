import assert from "node:assert/strict";
import { test } from "node:test";
import { argvTarget, checkTarget, parseOpen, SECTIONS } from "../electron/target.mts";

test("the 13 sections of control.go studioSection; anything else is design", () => {
  assert.equal(SECTIONS.length, 13);
  assert.deepEqual(parseOpen("import"), { section: "import", project: null });
  assert.deepEqual(parseOpen("binder"), { section: "binder", project: null });
  assert.deepEqual(parseOpen("design/0123456789ab"), { section: "design", project: "0123456789ab" });
  assert.deepEqual(parseOpen("share/0123456789ab"), { section: "share", project: "0123456789ab" });
  assert.deepEqual(parseOpen("submit/0123456789ab"), { section: "design", project: "0123456789ab" });
  assert.deepEqual(parseOpen("nowhere/../../etc"), { section: "design", project: null });
  assert.deepEqual(parseOpen(""), { section: "", project: null });
  assert.deepEqual(parseOpen(42), { section: "", project: null });
});

test("launch flags, as the launcher passes them", () => {
  assert.deepEqual(argvTarget(["electron", "/app", "--section", "create"]), { section: "create", project: null });
  assert.deepEqual(argvTarget(["electron", "/app", "--section", "design", "--project", "0123456789ab"]), { section: "design", project: "0123456789ab" });
  assert.deepEqual(argvTarget(["electron", "/app", "--section=picture/0123456789ab"]), { section: "picture", project: "0123456789ab" });
  assert.deepEqual(argvTarget(["electron", "/app", "--project", "NOTANID"]), { section: "", project: null });
  assert.deepEqual(argvTarget(["electron", "/app", "--section", "--project"]), { section: "", project: null });
  assert.deepEqual(checkTarget({ section: "bogus", project: null }), { section: "design", project: null });
  assert.equal(checkTarget({ section: "design", project: "../x" }), null);
  assert.equal(checkTarget("design"), null);
});

test("files a file manager opens come along, by name and place", () => {
  assert.deepEqual(argvTarget(["electron", "/app", "/home/me/Two words.ryocard", "/home/me/a.RyokuProject"]),
    { section: "", project: null, files: ["/home/me/Two words.ryocard", "/home/me/a.RyokuProject"] });
  assert.deepEqual(argvTarget(["electron", "/app", "relative.ryocard", "/etc/passwd", "/a.png"]), { section: "", project: null });
  assert.deepEqual(checkTarget({ section: "", project: null, files: ["/a.ryokucard", 4, "../b.ryocard"] }), { section: "", project: null, files: ["/a.ryokucard"] });
});
