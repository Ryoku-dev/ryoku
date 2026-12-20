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

test("pasted scenes play immediately and only a verified scene takes precedence over a classic record on reopen", () => {
    const root = { entries: [], opened: false, ordered: entries => entries };
    const context = vm.createContext({ root, I18n: { tr: s => s } });
    for (const name of ["pinnedScene", "show", "addPicture"]) {
        const fn = source.match(new RegExp("^    function " + name + "\\([^]*?^    }", "m"))[0];
        vm.runInContext(fn, context);
        root[name] = context[name];
    }
    const record = { id:"0011223344556677", signed:true, printRev:"123456abcdef", scene:{preset:"pond"} };
    root.run = (_, args, done) => {
        assert.equal(args.at(-1), "--clipboard");
        done(JSON.stringify(record));
    };
    root.addPicture("");
    assert.ok(root.inspecting && root.printChosen);
    root.show(record, false);
    assert.equal(root.printChosen, false, "an ordinary print cannot cover a signed card");
    root.show({ ...record, sceneSticker:true }, false);
    assert.equal(root.printChosen, true, "an offline sticker restores the playable version");
    root.show({ ...record, sceneSticker:true, publication:"reviewed" }, false);
    assert.equal(root.printChosen, false, "a sticker cannot displace a reviewed publication");
    const pinned = { ...record, scenePin:{login:"artist"} };
    root.show({ ...record, sceneSigned:true }, false);
    assert.equal(root.printChosen, true, "a device-signed edition stays playable without a team pin");
    root.show({ ...record, sceneSigned:true, publication:"reviewed" }, false);
    assert.equal(root.printChosen, false, "device signatures cannot displace a reviewed publication");
    root.show(pinned, false);
    assert.equal(root.printChosen, true, "reopening keeps the verified interactive print visible");
    for (const other of [{ scenePin:null, verified:true }, { scene:null }, { printRev:"" }, { publication:"reviewed" }]) {
        root.show({ ...pinned, ...other }, false);
        assert.equal(root.printChosen, false, JSON.stringify(other));
    }
    root.show({ ...record, scene:null }, true);
    assert.equal(root.printChosen, false, "legacy still imports preserve the signed view");
    assert.match(root.message, /still.*\.ryokucard/i);
    root.show({ ...record, scene:null, linkUnavailable:true }, true);
    assert.match(root.message, /online.*30 days/);
    root.show(record, true);
    assert.doesNotMatch(root.message, /still/i);
    root.show({ id:record.id }, true);
    assert.doesNotMatch(root.message, /still/i, "ordinary Classic cards are not damaged prints");
});

test("a shared print can open only its own certificate without switching to classic", () => {
    const root = { showingPrint:true, badgeVerified: () => true,
        selected:{ badge:{login:"classic"}, scenePin:{login:"print"} } };
    const binding = source.match(/id: certificate\s+parent: root.parent\s+badge: ([^]*?)\n        spec:/)[1];
    const shown = () => vm.runInNewContext(binding, {root});
    assert.equal(shown().login, "print");
    root.selected.scenePin = null;
    assert.equal(shown(), null);
    root.showingPrint = false;
    assert.equal(shown().login, "classic");
    assert.doesNotMatch(source, /Show signed card/);
    assert.match(source, /Show classic card/);
});

test("a screenshot or preview directs the receiver to the original attachment", () => {
    const fn = source.match(/^    function refusal\([^]*?^    \}/m)[0];
    const refusal = vm.runInNewContext("(" + fn + ")", { I18n: { tr: s => s } });
    const message = refusal("ryoku-hub: This copy is missing the original Ryoku file signature.", 1, "add");
    assert.match(message, /original PNG or GIF/i);
    assert.match(message, /screenshot/i);
    assert.match(message, /Open a card/);
    assert.match(refusal("not a Ryoku card", 1, "add"), /original/i);
});
