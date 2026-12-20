import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";
import vm from "node:vm";

const source = fs.readFileSync(new URL("Binder.qml", import.meta.url), "utf8");
const choose = source.match(/^    function choosePrint\([^]*?^    \}/m)[0];

function fixture() {
    const entries = [
        { id: "0011223344556677", printRev: "aaaaaaaaaaaa", editions: ["aaaaaaaaaaaa", "bbbbbbbbbbbb", "cccccccccccc"] },
        { id: "1111111111111111" }
    ];
    const actions = [];
    const root = {
        entries, selected: entries[0], job: "", ordered: list => list,
        hub: { confirm(options, done) { actions.push({ options, done }); } },
        run(job, args, done) { actions.push({ job, args: [...args], done }); }
    };
    const context = vm.createContext({ root, I18n: { tr: s => s } });
    vm.runInContext(choose, context);
    return { root, actions, choosePrint: context.choosePrint };
}

test("the print control wraps around and changes only this friend", () => {
    const f = fixture();
    const other = f.root.entries[1];
    f.choosePrint(-1, false);
    assert.deepEqual(f.actions[0].args, ["ryoku-hub", "cards", "edition", "0011223344556677", "cccccccccccc"]);
    f.actions[0].done(JSON.stringify({ ...f.root.selected, printRev: "cccccccccccc" }));
    assert.equal(f.root.selected, f.root.entries[0]);
    assert.equal(f.root.entries[1], other);
    f.choosePrint(1, false);
    assert.equal(f.actions[1].args.at(-1), "aaaaaaaaaaaa");
});

test("removing one print needs confirmation for the same active revision", () => {
    const f = fixture();
    f.choosePrint(1, true);
    assert.equal(f.actions[0].options.destructive, true);
    f.actions[0].done();
    assert.deepEqual(f.actions[1].args.slice(-3), ["bbbbbbbbbbbb", "--discard-current", "aaaaaaaaaaaa"]);
    f.choosePrint(1, true);
    f.root.selected = f.root.entries[1];
    f.actions[2].done();
    assert.equal(f.actions.length, 3);
});

test("the Hub module exports every card component for packaged Settings", () => {
    const directory = new URL("./", import.meta.url);
    const registry = new Set(fs.readFileSync(new URL("qmldir", directory), "utf8").trim().split("\n"));
    for (const file of fs.readdirSync(directory).filter(name => name.endsWith(".qml")))
        assert.ok(registry.has(file.slice(0, -4) + " 1.0 " + file), file + " missing from the Hub registry");
});
