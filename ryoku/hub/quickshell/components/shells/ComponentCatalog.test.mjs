import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";
import vm from "node:vm";

const source = fs.readFileSync(new URL("ComponentCatalog.qml", import.meta.url), "utf8");
function statusOf(state) {
    const start = source.indexOf("    function statusOf(");
    assert.notEqual(start, -1);
    const end = source.indexOf("\n    }", start) + 6;
    const context = vm.createContext({
        root: { packages: { busyText: () => "Updating" } }, I18n: { tr: s => s },
        isBusy: () => !!state.busy, isCurrent: () => !!state.current, updatable: () => !!state.updatable
    });
    vm.runInContext("String.prototype.arg = function (v) { return this.replace(/%\\d/, v); };", context);
    vm.runInContext(source.slice(start, end), context);
    return context.statusOf;
}

test("a part of an unstable-only item says so on its tile", () => {
    assert.equal(statusOf({ updatable: true })({ unstable: true }), "Update available, unstable version");
    assert.equal(statusOf({ current: true })({ unstable: true }), "In use, unstable version");
});

test("a stable part and a running update read as before", () => {
    assert.equal(statusOf({ updatable: true })({ unstable: false }), "Update available");
    assert.equal(statusOf({})({}), "Installed");
    assert.equal(statusOf({ busy: true })({ unstable: true }), "Updating");
});
