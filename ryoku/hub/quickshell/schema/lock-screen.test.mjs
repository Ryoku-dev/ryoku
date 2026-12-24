import fs from "node:fs";
import vm from "node:vm";
import assert from "node:assert/strict";
import test from "node:test";

const context = {};
vm.runInNewContext(fs.readFileSync(new URL("./lock-screen.js", import.meta.url), "utf8")
    .replace(".pragma library", ""), context);

test("a subshell's lock screen takes the lock from the built-in designs", () => {
    assert.equal(context.subshellLock("caelestia-lock"), true);
});

test("an empty choice or Ryoku's own leaves the built-in designs in use", () => {
    for (const none of ["", undefined, null, "ryoku"])
        assert.equal(context.subshellLock(none), false);
});

test("choosing a built-in design writes the part setting the lock reads", () => {
    assert.equal(context.partBind.key, "designs.lockscreen");
    assert.equal(context.partBind.fallback, "ryoku");
});

const face = () => context.rows.find(r => r.id === "face-unlock");

test("a PC that cannot unlock by face still shows the row, switched off and with the reason", () => {
    const shown = context.adapt(context.rows, false).find(r => r.id === "face-unlock");
    assert.equal(shown.when, undefined);
    assert.match(shown.unavailable, /infrared camera/);
});

test("face unlock waits for the lock's answer, and a ready PC keeps the plain row", () => {
    assert.equal(context.adapt(context.rows, undefined), context.rows);
    assert.equal(context.adapt(context.rows, true), context.rows);
    assert.ok(face().when);
});
