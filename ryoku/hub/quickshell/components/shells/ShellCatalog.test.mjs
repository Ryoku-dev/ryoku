import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";
import vm from "node:vm";

const source = fs.readFileSync(new URL("ShellCatalog.qml", import.meta.url), "utf8");
function method(name, context) {
    const start = source.indexOf(`    function ${name}(`);
    assert.notEqual(start, -1);
    const end = source.indexOf("\n    }", start) + 6;
    vm.runInContext(source.slice(start, end), context);
    return context[name];
}
function fixture(card, confirm) {
    const stored = [];
    const asked = [];
    const root = {
        sourceErrors: {}, card: () => card, store: (id, verb) => stored.push(`${verb} ${id}`),
        tierOf: () => ""
    };
    const Changes = { confirm: confirm === undefined ? (options, yes) => asked.push({ options, yes }) : confirm };
    const context = vm.createContext({ root, Changes, I18n: { tr: s => s } });
    vm.runInContext("String.prototype.arg = function (v) { return this.replace(/%\\d/, v); };", context);
    return { context, stored, asked };
}

test("the catalogue's unstable flag reaches the card", () => {
    const { context } = fixture(null);
    const cards = method("catalogueCards", context)(JSON.stringify({ items: [
        { id: "beta", category: "subshells", unstable: true },
        { id: "alpha", category: "subshells" }
    ] }), "subshells");
    assert.deepEqual(Array.from(cards, c => [c.id, c.unstable]), [["beta", true], ["alpha", false]]);
});

test("a stable item updates at once", () => {
    const { context, stored, asked } = fixture({ id: "alpha", name: "Alpha", unstable: false });
    method("update", context)("alpha");
    assert.deepEqual(stored, ["update alpha"]);
    assert.equal(asked.length, 0);
});

test("an unstable item updates only after the warning is confirmed", () => {
    const { context, stored, asked } = fixture({ id: "beta", name: "Beta", unstable: true });
    method("update", context)("beta");
    assert.deepEqual(stored, []);
    assert.equal(asked.length, 1);
    assert.match(asked[0].options.title, /Beta/);
    asked[0].yes();
    assert.deepEqual(stored, ["update beta"]);
});

test("with no way to ask, an unstable item is never updated", () => {
    const { context, stored } = fixture({ id: "beta", name: "Beta", unstable: true }, null);
    method("update", context)("beta");
    assert.deepEqual(stored, []);
});
