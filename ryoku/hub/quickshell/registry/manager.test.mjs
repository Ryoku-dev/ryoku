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
    const schema = vm.createContext({});
    vm.runInContext(fs.readFileSync(new URL("../schema/oni-helper.js", import.meta.url), "utf8").replace(/^\.pragma .*$/gm, ""), schema);
    const index = JSON.stringify([page.keywords, schema.rows]);
    for (const term of ["ryoni", "browser extension", "model", "ember", "pi", "omp", "selection"])
        assert.ok(index.includes(term), term);
    R.useManager(false);
});

test("the Oni Helper page says what is missing and the one step that brings it", () => {
    const schema = vm.createContext({});
    vm.runInContext(fs.readFileSync(new URL("../schema/oni-helper.js", import.meta.url), "utf8").replace(/^\.pragma .*$/gm, ""), schema);
    const row = (ryoni, helper) => Object.assign({}, schema.rows[0], schema.state(ryoni, helper));
    const said = r => [r.detail, r.actionText, r.control];
    assert.deepEqual(said(row(true, true)), ["Switches, model and browser extension are in Ryoni.", "Open in Ryoni", "action"]);
    assert.deepEqual(said(row(true, false)), ["Oni Helper is not installed. Install it from Ryoni.", "Open in Ryoni", "action"]);
    assert.deepEqual(Array.from(row(true, false).command), ["ryoku-ryoni", "--oni-helper-settings"]);
    assert.deepEqual(said(row(false, false)), ["Oni Helper is not installed. Install Ryoni first, then Oni Helper from it.", "Install Ryoni", "link"]);
    assert.deepEqual(said(row(false, true)), ["Install Ryoni to open Oni Helper settings.", "Install Ryoni", "link"]);
    const page = fs.readFileSync(new URL("../pages/OniHelper.qml", import.meta.url), "utf8");
    assert.match(page, /onWindowActiveChanged: if \(root\.windowActive\) root\.look\(\)/);

    // the page's own look, over answers of the shell
    const root = { ryoni: false, helper: false, known: false, loaded: false }, again = { runs: 0, restart() { this.runs++; } };
    let answer;
    const look = vm.runInNewContext("(" + page.match(/ {4}(function look\(\) \{[^]*?\n {4}\})/)[1] + ")", { root, again, Changes: { run: (argv, done) => {
        assert.equal(argv[2], "command -v ryoku-ryoni; command -v oni-helper; true");
        done(...answer);
    } } });
    const seen = () => [root.loaded, root.known, root.ryoni, root.helper, again.runs];
    answer = [false, ""]; look();
    assert.deepEqual(seen(), [true, false, false, false, 1]);
    answer = [true, "/usr/bin/ryoku-ryoni\n/usr/bin/oni-helper\n"]; look();
    assert.deepEqual(seen(), [true, true, true, true, 1]);
    answer = [false, ""]; look();
    assert.deepEqual(seen(), [true, true, true, true, 2], "a failed look forgot what an earlier one found");
    assert.match(page, /root\.known \? Schema\.state\(root\.ryoni, root\.helper\) : Schema\.unknown/);
    assert.deepEqual(said(Object.assign({}, schema.rows[0], schema.unknown)), ["Could not check for Oni Helper. Looking again.", "Open in Ryoni", "action"]);
});
