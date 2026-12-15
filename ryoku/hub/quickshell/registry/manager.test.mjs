import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";

const R = vm.createContext({});
vm.runInContext(fs.readFileSync(new URL("registry.js", import.meta.url), "utf8").replace(/^\.pragma .*$/gm, ""), R);

test("RyoManager takes its two pages only while it is installed", () => {
    assert.equal(R.page("installed-apps").handoff, undefined);
    assert.equal(R.page("startup-apps").file, "StartupApps");
    R.useManager(true);
    assert.equal(R.page(R.resolve("uninstall")).handoff.join(" "), "ryomanager --page storage/apps");
    assert.equal(R.page(R.resolve("autostart")).handoff.join(" "), "ryomanager --page startup");
    R.useManager(false);
    assert.equal(R.page("installed-apps").handoff, undefined);
});

test("Settings always draws Ryoku's own apps", () => {
    R.useManager(true);
    for (const id of ["ryoku-apps", "ryoni", "agents"])
        assert.equal(R.page(R.resolve(id)).file, "RyokuApps");
    assert.equal(R.page("ryoku-apps").handoff, undefined);
    assert.equal(R.pagesOf("apps").find(p => !p.handoff).id, "ryoku-apps");
});

test("search does not offer built-in apps on the optional apps page", () => {
    const schema = vm.createContext({});
    vm.runInContext(fs.readFileSync(new URL("../schema/ryoku-apps.js", import.meta.url), "utf8").replace(/^\.pragma .*$/gm, ""), schema);
    const search = JSON.stringify([R.page("ryoku-apps").keywords, schema.rows]);
    assert.doesNotMatch(search, /ryomanager|ryostore/i);
    assert.match(search, /ryotunes/);
});
