// node components/terminal/TerminalStore.test.mjs
// what an Undo reads again of the greeting, run from TerminalStore.qml itself. The file gives a
// line back in a form of its own and holds no hidden line, so the window's list is the fuller one
import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";

const source = fs.readFileSync(new URL("TerminalStore.qml", import.meta.url), "utf8");
const body = name => {
    const m = source.match(new RegExp(`^( *)function (${name}\\([^)]*\\) \\{[^]*?\\n)\\1\\}`, "m"));
    assert.ok(m, name);
    return `(function ${m[2]}})`;
};

function page(rows) {
    const store = { ffDone: [], ffSaving: null, ffModel: null, ffCommitted: null, ffDisk: "", ffNoting: false, deadline: 1,
                    get unsettled() { return store.ffDone.length > 0 || store.ffSaving !== null; } };
    const disk = { rows }, waiting = [];
    const get = () => JSON.stringify({ rows: disk.rows.filter(r => r.enabled).map(r => ({ key: r.key, enabled: true, raw: "raw " + r.key })) }) + "\n";
    const answer = (argv, done) => {
        if (argv[2] === "save")
            disk.rows = JSON.parse(argv[3]).rows;
        done(true, argv[2] === "get" ? get() : "", "");
    };
    const Changes = { touch() {}, run: (argv, done) => store.slow ? waiting.push(() => answer(argv, done)) : answer(argv, done) };
    const scope = vm.createContext({ store, Changes, saveDelay: { restart() {} }, I18n: { tr: s => s }, JSON,
                                     ffGet: { command: ["ryoku-hub", "fastfetch", "get"] }, starshipGet: {}, shellGet: {} });
    for (const name of ["clone", "cleanError", "saveNow", "saved", "run", "reread", "takeGreeting", "noteDisk"])
        store[name] = vm.runInContext(body(name), scope);
    store.setModel = m => { store.ffModel = m; };
    store.reread("ff.rows", () => {});
    store.change = rows => { store.ffModel = { rows }; store.ffDone = [() => {}]; store.saveNow(); };
    store.outside = rows => { disk.rows = rows; };
    store.next = () => waiting.shift()();
    store.shown = () => { let ok; store.reread("ff.rows", r => { ok = r; }); assert.equal(ok, true); return JSON.parse(JSON.stringify(store.ffModel.rows)); };
    return store;
}
const line = (key, enabled = true) => ({ key, enabled });

test("lines changed here stay as the window has them, hidden ones too", () => {
    const s = page([line("OS"), line("KERNEL"), line("CPU")]);
    const mine = [line("OS"), line("CORE"), line("CPU", false)];
    s.change(mine);
    assert.deepEqual(s.shown(), mine);
    assert.deepEqual(s.shown(), mine);
});

test("a line another program wrote is read", () => {
    const s = page([line("OS")]);
    s.change([line("CORE")]);
    s.outside([line("THEIRS")]);
    assert.deepEqual(s.shown().map(r => r.key), ["THEIRS"]);
});

test("asked while the file is still being looked at after a save, the window's list holds", () => {
    const s = page([line("OS")]);
    s.slow = true;
    s.change([line("CORE", false)]);
    s.next(); // the save; the look at the file is still out
    s.slow = false;
    assert.deepEqual(s.shown(), [line("CORE", false)]);
});
