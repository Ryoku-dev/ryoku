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
