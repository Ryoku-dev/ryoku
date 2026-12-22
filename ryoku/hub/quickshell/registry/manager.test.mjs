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

test("search offers RyoManager on the apps page only to turn it off, never Ryostore", () => {
    const schema = vm.createContext({});
    vm.runInContext(fs.readFileSync(new URL("../schema/ryoku-apps.js", import.meta.url), "utf8").replace(/^\.pragma .*$/gm, ""), schema);
    const search = JSON.stringify([R.page("ryoku-apps").keywords, schema.rows]);
    assert.doesNotMatch(search, /ryostore/i);
    assert.equal(schema.rows.filter(r => /ryomanager/i.test(JSON.stringify(r))).map(r => r.id).join(), "turn-off-ryoku-app");
    assert.match(search, /ryotunes/);
});

test("Oni Helper stays in Apps and is searchable by browser and setup action", () => {
    R.useManager(true);
    const page = R.page("oni-helper");
    assert.equal(page.file, "OniHelper");
    assert.equal(page.handoff, undefined);
    assert.ok(R.pagesOf("apps").some(p => p.id === "oni-helper"));
    const schema = vm.createContext({ Registry: R });
    vm.runInContext(fs.readFileSync(new URL("../schema/oni-helper.js", import.meta.url), "utf8").replace(/^\.(pragma|import) .*$/gm, ""), schema);
    const index = JSON.stringify([page.keywords, schema.rows]);
    for (const term of ["ryoni", "browser extension", "Chrome", "Firefox", "copy path", "install"])
        assert.ok(index.includes(term), term);
    R.useManager(false);
});
