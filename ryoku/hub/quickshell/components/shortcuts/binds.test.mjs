import fs from "node:fs";
import vm from "node:vm";
import assert from "node:assert/strict";
import test from "node:test";

const Combos = {};
vm.createContext(Combos);
vm.runInContext(fs.readFileSync(new URL("../../Combos.js", import.meta.url), "utf8")
    .replace(/^\.pragma library\s*/, ""), Combos);
const Binds = { Combos };
vm.createContext(Binds);
vm.runInContext(fs.readFileSync(new URL("./binds.js", import.meta.url), "utf8")
    .replace(/^\.(?:pragma|import)[^\n]*\n/gm, ""), Binds);

test("one shortcut on the press and one on the release share their keys", () => {
    const bind = { id: "window.close", label: "Close", kind: "wm", combo: "SUPER + Q" };
    const holders = Binds.holders([bind], {}, [], [{ keys: "SUPER + T" }, { keys: "SUPER + T", release: true }]);
    assert.equal(Binds.clash(holders, "Super+T", { kind: "custom", index: 1, release: true }), null);
    assert.equal(Binds.clash(holders, "Super+T", { kind: "custom", index: 2, release: true }).index, 1);
    assert.equal(Binds.clash(holders, "Super+T", { kind: "custom", index: 1, release: undefined }).index, 0);
    assert.equal(Binds.clash(holders, "Super+Q", { kind: "custom", index: 1, release: true }).id, bind.id);
});

test("shortcuts retain rebind, disable and unavailable semantics", () => {
    const bind = { id: "window.close", label: "Close", kind: "wm", combo: "SUPER + Q" };
    const rebinds = { "SUPER + Q": "SUPER + X" };
    let holders = Binds.holders([bind], rebinds, [], []);
    assert.equal(Binds.clash(holders, "Super+Q", { kind: "custom", index: 0 }), null);
    assert.equal(Binds.clash(holders, "Super+X", { kind: "custom", index: 0 }).id, bind.id);
    holders = Binds.holders([bind], rebinds, [bind.combo], []);
    assert.equal(Binds.clash(holders, "Super+X", { kind: "custom", index: 0 }), null);
    holders = Binds.holders([{ ...bind, unhonored: "not available" }], rebinds, [], []);
    assert.equal(Binds.clash(holders, "Super+X", { kind: "custom", index: 0 }), null);
});

test("an installer's own commands name their action, not their program", () => {
    const verbs = ["toggle", "open"];
    assert.equal(Binds.appCommand("/home/nero/.local/bin/oni-helper toggle", "oni-helper", verbs), "toggle");
    assert.equal(Binds.appCommand("'" + "/home/nero/oni helper/oni-helper" + "' open", "oni-helper", verbs), "open");
    assert.equal(Binds.appCommand("oni-helper settings", "oni-helper", verbs), "");
    assert.equal(Binds.appCommand("ryoni --chat", "oni-helper", verbs), "");
    assert.equal(Binds.appCommand("oni-helper toggle extra", "oni-helper", verbs), "");
    assert.equal(Binds.appCommand("", "oni-helper", verbs), "");
});
