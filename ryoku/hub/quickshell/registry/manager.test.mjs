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
    // Fedora and Void Linux have no Ryoni yet: said, and no button that leads nowhere
    for (const [out, system] of [["/usr/bin/pacman", ""], ["/usr/bin/pacman\n/usr/bin/rpm\n/usr/bin/dnf", ""], ["/usr/bin/rpm\n/usr/bin/dnf\n", "Fedora"],
        ["/usr/bin/rpm\n/usr/sbin/dnf5", "Fedora"], ["/usr/bin/xbps-install\n", "Void Linux"], ["/usr/bin/rpm\n", ""], ["", ""]]) {
        assert.equal(schema.without(out), system, out);
        for (const helper of [true, false]) {
            const row = Object.assign({}, schema.rows[0], schema.state(false, helper, system));
            if (system)
                assert.deepEqual(said(row), ["Oni Helper needs Ryoni, and Ryoni is not available for " + system + " yet.", "Open in Ryoni", ""]);
            else
                assert.equal(row.actionText, "Install Ryoni");
            // a Ryoni from its own installer still opens
            assert.equal(Object.assign({}, schema.rows[0], schema.state(true, helper, system)).control, "action");
        }
    }
    const page = fs.readFileSync(new URL("../pages/OniHelper.qml", import.meta.url), "utf8");
    assert.match(page, /onWindowActiveChanged: if \(root\.windowActive\) root\.look\(\)/);

    // the page's own look, over answers of the shell
    const root = { ryoni: false, helper: false, system: "", known: false, loaded: false }, again = { runs: 0, restart() { this.runs++; } };
    let answer;
    const look = vm.runInNewContext("(" + page.match(/ {4}(function look\(\) \{[^]*?\n {4}\})/)[1] + ")", { root, again, Schema: schema, Changes: { run: (argv, done) => {
        assert.match(argv[2], /^for name in ryoku-ryoni oni-helper pacman xbps-install rpm dnf dnf5; do command -v \$name; done; true$/);
        done(...answer);
    } } });
    const seen = () => [root.loaded, root.known, root.ryoni, root.helper, again.runs];
    answer = [false, ""]; look();
    assert.deepEqual(seen(), [true, false, false, false, 1]);
    answer = [true, "/usr/bin/ryoku-ryoni\n/usr/bin/oni-helper\n"]; look();
    assert.deepEqual(seen(), [true, true, true, true, 1]);
    answer = [true, "/usr/bin/xbps-install\n"]; look();
    assert.deepEqual([...seen(), root.system], [true, true, false, false, 1, "Void Linux"]);
    answer = [true, "/usr/bin/ryoku-ryoni\n/usr/bin/oni-helper\n"]; look();
    answer = [false, ""]; look();
    assert.deepEqual(seen(), [true, true, true, true, 2], "a failed look forgot what an earlier one found");
    assert.match(page, /root\.known \? Schema\.state\(root\.ryoni, root\.helper, root\.system\) : Schema\.unknown/);
    assert.deepEqual(said(Object.assign({}, schema.rows[0], schema.unknown)), ["Could not check for Oni Helper. Looking again.", "Open in Ryoni", "action"]);
});
