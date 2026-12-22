import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";
import vm from "node:vm";

const source = fs.readFileSync(new URL("CardSheet.js", import.meta.url), "utf8");
const context = vm.createContext({});
vm.runInContext(source.replace(".pragma library", ""), context);
const S = context;

const focusedAt0 = (older, fail) => {
    const s = S.make(older, fail);
    S.setFocus(s, true, 0);
    return s;
};

test("Add is off for five seconds and counts down", () => {
    const s = focusedAt0();
    assert.equal(S.WAIT, 5000);
    assert.equal(S.waitLeft(s, 0), 5000);
    assert.equal(S.waitLeft(s, 1200), 3800);
    assert.equal(S.phase(s, 4999), "wait");
    assert.equal(S.press(s, 4999, "pointer", false), false);
    assert.equal(S.waitLeft(s, 5000), 0);
    assert.equal(S.phase(s, 5000), "hold");
});

test("a sheet that was never focused does not start counting", () => {
    const s = S.make();
    assert.equal(S.waitLeft(s, 99999), 5000);
    assert.equal(S.press(s, 99999, "pointer", false), false);
});

test("losing focus restarts the wait and drops a hold", () => {
    const s = focusedAt0();
    assert.equal(S.press(s, 5000, "pointer", false), true);
    S.setFocus(s, false, 5500);
    assert.equal(S.progress(s, 5600), 0);
    assert.equal(S.waitLeft(s, 9000), 5000);
    S.setFocus(s, true, 9000);
    assert.equal(S.waitLeft(s, 11000), 3000);
    assert.equal(S.press(s, 13999, "pointer", false), false);
    assert.equal(S.press(s, 14000, "pointer", false), true);
});

test("the hold needs 1.5 seconds and completes once", () => {
    const s = focusedAt0();
    assert.equal(S.press(s, 6000, "pointer", false), true);
    assert.equal(S.progress(s, 6750), 0.5);
    assert.equal(S.complete(s, 7499), false);
    assert.equal(S.complete(s, 7500), true);
    assert.equal(S.complete(s, 7600), false, "a second completion must not add twice");
    assert.equal(S.ready(s, 7600), false);
});

test("letting go early starts nothing and keeps the wait done", () => {
    const s = focusedAt0();
    S.press(s, 5000, "pointer", false);
    S.release(s, "pointer", false);
    assert.equal(S.progress(s, 6000), 0);
    assert.equal(S.complete(s, 9000), false);
    assert.equal(S.press(s, 9000, "pointer", false), true);
});

test("a key held down repeats, and a repeat is never a new press or a release", () => {
    const s = focusedAt0();
    assert.equal(S.press(s, 5000, "key:32", false), true);
    // key repeat sends press and release pairs with isAutoRepeat set
    assert.equal(S.press(s, 5400, "key:32", true), false);
    S.release(s, "key:32", true);
    assert.equal(S.progress(s, 5750), 0.5, "the repeat release must not cancel the hold");
    assert.equal(S.complete(s, 6500), true);
});

test("a repeat cannot start a hold either", () => {
    const s = focusedAt0();
    assert.equal(S.press(s, 6000, "key:32", true), false);
    assert.equal(S.progress(s, 8000), 0);
});

test("a second key or the pointer cannot take over a hold, and only its own release ends it", () => {
    const s = focusedAt0();
    S.press(s, 5000, "key:32", false);
    assert.equal(S.press(s, 5100, "key:16777221", false), false);
    assert.equal(S.press(s, 5100, "pointer", false), false);
    S.release(s, "key:16777221", false);
    S.release(s, "pointer", false);
    assert.equal(S.progress(s, 5750), 0.5);
    S.release(s, "key:32", false);
    assert.equal(S.progress(s, 5750), 0);
});

test("a failed check removes Add whatever the clock says", () => {
    const s = focusedAt0(false, true);
    assert.equal(S.phase(s, 60000), "failed");
    assert.equal(S.ready(s, 60000), false);
    assert.equal(S.press(s, 60000, "pointer", false), false);
});

test("an older version needs its own tick before Add works", () => {
    const s = focusedAt0(true, false);
    assert.equal(S.phase(s, 5000), "older");
    assert.equal(S.press(s, 5000, "pointer", false), false);
    S.tickOlder(s, true);
    assert.equal(S.phase(s, 5000), "hold");
    assert.equal(S.press(s, 5000, "pointer", false), true);
    S.tickOlder(s, false);
    assert.equal(S.progress(s, 5500), 0, "taking the tick back stops the hold");
    assert.equal(S.press(s, 5600, "pointer", false), false);
});

test("a sheet that is not about an older card ignores the tick", () => {
    const s = focusedAt0(false, false);
    assert.equal(S.ready(s, 5000), true);
});

test("failures come first, then warnings, then passes, in their own order", () => {
    const checks = [
        { id: "a", state: "pass" }, { id: "b", state: "warn" }, { id: "c", state: "fail" },
        { id: "d", state: "pass" }, { id: "e", state: "fail" }, { id: "f", state: "warn" }
    ];
    assert.deepEqual(Array.from(S.rows(checks), c => c.id), ["c", "e", "b", "f", "a", "d"]);
});

test("the badge line shows only when it verified", () => {
    const row = state => ({ id: "badge", state });
    assert.equal(S.rows([row("pass")]).length, 1);
    assert.equal(S.rows([row("warn")]).length, 0);
    assert.equal(S.rows([row("fail")]).length, 0);
    assert.equal(S.rows([{ id: "qr", state: "pass" }]).length, 1);
});

test("failed and has read the report", () => {
    assert.equal(S.failed([{ id: "x", state: "pass" }, { id: "y", state: "fail" }]), true);
    assert.equal(S.failed([{ id: "x", state: "warn" }]), false);
    assert.equal(S.has([{ id: "seq-older", state: "warn" }], "seq-older").state, "warn");
    assert.equal(S.has([], "seq-older"), null);
});
