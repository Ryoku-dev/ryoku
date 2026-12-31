// node Singletons/Changes.test.mjs
// the undo of Settings, run from Changes.qml and Hub.qml themselves over a store in memory
import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";

// Qt's engine has none of these, node does: code that calls one passes here and throws in the window
const lacks = `for (const [owner, names] of [[Array.prototype, "at findLast findLastIndex flat flatMap toReversed toSorted toSpliced with"],
    [String.prototype, "at matchAll replaceAll trimEnd trimStart"], [Object, "fromEntries groupBy hasOwn"]])
    names.split(" ").forEach(name => delete owner[name]);`;
const context = globals => { const made = vm.createContext(globals); vm.runInContext(lacks, made); return made; };

const source = file => fs.readFileSync(new URL(file, import.meta.url), "utf8");
const body = (file, name) => {
    const m = source(file).match(new RegExp(`^( *)function (${name}\\([^)]*\\) \\{[^]*?\\n)\\1\\}`, "m"));
    assert.ok(m, `${name} in ${file}`);
    return `(function ${m[2]}})`;
};

function settings(values) {
    const said = [], cards = [];
    const root = { undoStack: [], recent: [], undoing: [], outside: {}, writing: false, storeWrites: 0, undoWaits: false, sent: 0, get writesOut() { return root.writing || root.storeWrites > 0; }, revision: 0, stores: {}, said, cards };
    root.saveDesktop = () => root.sent++;
    const undoPatience = { restart() { root.late = () => root.undoNext(true); }, stop() {} };
    const scope = context({ root, Date, undoPatience, Settings: { flushWrites() {} }, I18n: { tr: s => s } });
    for (const name of ["keyOf", "clone", "stable", "same", "value", "beforeOf", "changeValue", "absent", "after", "setMany", "set",
                        "sameSetting", "relist", "reverted", "isMap", "undoEntry", "undoNext", "undoGoesOn", "putBack", "undo", "changedSince", "writtenSince", "writtenOutside", "keysChangedSince", "entryGone"])
        root[name] = vm.runInContext(body("Changes.qml", name), scope);
    root.stored = bind => values[bind.key];
    root.write = root.writeChange = (bind, v, label, page, settled) => {
        values[bind.key] = v;
        if (settled)
            settled(true);
    };
    root.error = () => "";
    // another program writes to where the values live; Settings has them only once it reads again
    const lives = {}, reads = [];
    root.outsider = (key, v) => { lives[key] = v; };
    root.readAgain = (binds, done) => {
        const read = () => { (root.readsAll ? Object.keys(lives) : binds.map(b => b.key)).forEach(k => { if (k in lives) { values[k] = lives[k]; delete lives[k]; } }); if (root.gone) delete values[root.gone]; done(!root.gone); };
        root.slow && binds.length ? reads.push(read) : read();
    };
    root.answer = () => { while (reads.length) reads.pop()(); };

    // the notices of Hub.qml
    const placards = { cards: [] };
    const hub = context({ placards, Changes: root, Lithic: { style: { size: { placardStackCount: 3 } } }, I18n: { tr: s => s },
        Desk: { listed: names => names.join(", ") },
        placardComponent: { createObject: (_, card) => Object.assign(card, { open() {}, close() { placards.cards = placards.cards.filter(p => p !== card); } }) } });
    for (const name of ["announce", "onlyNewest"])
        placards[name] = vm.runInContext(body("../Hub.qml", name), hub);
    root.announced = placards.announce;
    root.undone = vm.runInContext(body("../Hub.qml", "onUndone"), hub);
    root.spared = vm.runInContext(body("../Hub.qml", "onSpared"), hub);
    root.shown = () => Array.from(placards.cards).map(p => p.entry.notice || p.entry.label);
    return root;
}

const bind = (key, store = "settings") => ({ store, key });
const part = (key, after, store) => ({ bind: bind(key, store), after, label: key });
let clock = Date.now() - 3600000; // in the past, so two changes made here never count as one drag
const helper = (s, parts, title) => { s.setMany(parts, "", title, title, () => {}, true); s.undoStack[0].at = clock += 5000; return s.undoStack[0]; };
const hand = (s, key, v, store) => { s.set(bind(key, store), v, key, ""); s.undoStack[0].at = clock += 5000; return s.undoStack[0]; };

test("the undo of a helper change leaves a value set by hand since, and says so", () => {
    const values = { speed: "Default" }, s = settings(values);
    const old = helper(s, [part("speed", "Flat")], "Speed: Flat");
    hand(s, "speed", "Adaptive");
    s.undoEntry(old);
    assert.equal(values.speed, "Adaptive");
    assert.deepEqual(s.shown(), ["Changed again since, so left as it is: speed.", "speed"]);
    // a word with nothing to undo, and the change by hand can still be undone
    s.undo("");
    assert.equal(values.speed, "Flat");
});

test("with several changed at once, the untouched ones go back and the others are named", () => {
    const values = { speed: 1, gap: 4, bar: true }, s = settings(values);
    const old = helper(s, [part("speed", 2), part("gap", 8), part("bar", false)], "3 settings");
    hand(s, "speed", 3);
    assert.deepEqual(s.shown(), ["speed", "3 settings"]);
    s.undoEntry(old);
    assert.deepEqual(values, { speed: 3, gap: 4, bar: true });
    assert.deepEqual(s.shown(), ["Changed again since, so left as it is: speed.", "speed"]);
});

test("an undo with nothing changed since says nothing and puts all back", () => {
    const values = { speed: 1, gap: 4 }, s = settings(values);
    s.undoEntry(helper(s, [part("speed", 2), part("gap", 8)], "2 settings"));
    assert.deepEqual(values, { speed: 1, gap: 4 });
    assert.deepEqual(s.shown(), []);
    // one already back at what it was is no news either
    const again = helper(s, [part("speed", 2), part("gap", 8)], "2 settings");
    hand(s, "speed", 1);
    s.undoEntry(again);
    assert.deepEqual(values, { speed: 1, gap: 4 });
    assert.ok(!s.shown().some(n => n.startsWith("Changed again")));
});

test("one setting shows only its newest notice, whoever changed it", () => {
    const s = settings({ speed: 1, gap: 4 });
    helper(s, [part("speed", 2)], "Speed: 2");
    hand(s, "speed", 3);
    assert.deepEqual(s.shown(), ["speed"]);
    helper(s, [part("speed", 4)], "Speed: 4");
    assert.deepEqual(s.shown(), ["Speed: 4"]);
    hand(s, "gap", 5);
    assert.deepEqual(s.shown(), ["gap", "Speed: 4"]);
});

test("a change whose parts need one another goes back whole", () => {
    const values = { swipe: 0, old: true }, s = settings(values);
    s.setMany([part("old", false), part("swipe", 3)], "", "Swipe", "Swipe on");
    const set = s.undoStack[0];
    hand(s, "swipe", 4);
    s.undoEntry(set);
    assert.deepEqual(values, { swipe: 0, old: true });
});

test("the undo of an older change by hand leaves what a later change made of it, and says so", () => {
    const values = { speed: 1, gap: 4 }, s = settings(values);
    const mine = hand(s, "speed", 9);
    const theirs = helper(s, [part("gap", 8), part("speed", 4)], "2 settings");
    s.undoEntry(mine);
    assert.deepEqual(values, { speed: 4, gap: 8 });
    assert.deepEqual(s.shown(), ["Changed again since, so left as it is: speed.", "2 settings"]);
    // the later one still goes back to what was set by hand
    s.undoEntry(theirs);
    assert.deepEqual(values, { speed: 9, gap: 4 });
});

test("a change by hand with none after it goes back, also where a store reads in a form of its own", () => {
    const values = { speed: 1, colour: "#fff" }, s = settings(values);
    const mine = hand(s, "colour", "red", "page");
    values.colour = "#ff0000";
    helper(s, [part("speed", 4, "page")], "Speed: 4");
    s.undoEntry(mine);
    assert.deepEqual(values, { speed: 4, colour: "#fff" });
    // nor does a later change that was taken back hold it
    const first = hand(s, "speed", 5, "page");
    s.undoEntry(helper(s, [part("speed", 6, "page")], "Speed: 6"));
    values.speed = "5.0";
    s.undoEntry(first);
    assert.equal(values.speed, 4);
    assert.ok(!s.shown().some(n => n.startsWith("Changed again")));
});

test("a later change to another part of one stored map keeps its part, and the older goes back", () => {
    const values = { map: { a: 1, b: 1 } }, s = settings(values);
    const mine = hand(s, "map", { a: 2, b: 1 });
    helper(s, [part("map", { a: 2, b: 5 })], "B: 5");
    s.undoEntry(mine);
    assert.equal(JSON.stringify(values), '{"map":{"a":1,"b":5}}');
    assert.ok(!s.shown().some(n => n.startsWith("Changed again")));
});

test("undoing a change by hand leaves the notice of several changed at once", () => {
    const values = { speed: 1, gap: 4 }, s = settings(values);
    helper(s, [part("speed", 2), part("gap", 8)], "2 settings");
    s.undoEntry(hand(s, "speed", 3));
    assert.deepEqual(s.shown(), ["2 settings"]);
    assert.deepEqual(values, { speed: 2, gap: 8 });
});

test("a value another program wrote since stays, however often Undo is pressed", () => {
    const values = { speed: "Default" }, s = settings(values);
    hand(s, "speed", "Adaptive");
    hand(s, "speed", "Slow");
    s.outsider("speed", "Flat");
    s.undo("");
    assert.equal(values.speed, "Flat");
    assert.equal(s.shown()[0], "Changed again since, so left as it is: speed.");
    s.undo("");
    assert.equal(values.speed, "Flat");
});

test("a shell setting changed from outside stays, though Settings heard of it at once", () => {
    const values = { size: 10, block: { on: true, left: 1 } }, s = settings(values);
    hand(s, "size", 20);
    values.size = 30;
    s.undo("");
    assert.equal(values.size, 30);
    assert.deepEqual(s.shown(), ["Changed again since, so left as it is: size."]);
    // back at the value the change made, or at the one before it, it is ours again
    const second = hand(s, "size", 40);
    values.size = 50;
    values.size = 40;
    s.undoEntry(second);
    assert.equal(values.size, 30);
    // a block of settings is tidied by the shell itself, so what differs there says nothing
    hand(s, "block", { on: false, left: 1 });
    values.block = { on: false, left: 1, added: 0 };
    s.undo("");
    assert.deepEqual({ ...values.block }, { on: true, left: 1, added: 0 });
});

test("a helper change leaves alone only what another program wrote", () => {
    const values = { speed: 1, gap: 4 }, s = settings(values);
    const old = helper(s, [part("speed", 2), part("gap", 8)], "2 settings");
    s.outsider("speed", 9);
    s.undoEntry(old);
    assert.deepEqual(values, { speed: 9, gap: 4 });
});

test("a store that cannot be read is not taken for a change made elsewhere", () => {
    const values = { mic: true }, s = settings(values);
    hand(s, "mic", false, "bluetooth");
    s.gone = "mic"; // its tool does not answer, so the store no longer knows the value
    s.undo("");
    assert.equal(values.mic, true); // tried: the store itself says why when it cannot
    assert.deepEqual(s.shown(), []);
    // a value another program took away is a change
    hand(s, "mic", false, "bluetooth");
    s.gone = "";
    s.outsider("mic", undefined);
    s.undo("");
    assert.deepEqual([values.mic, s.shown().length], [undefined, 1]);
});

test("what one undo's read brings in of other settings, the next undo leaves alone too", () => {
    const values = { gap: 4, rounding: 1 }, s = settings(values);
    s.readsAll = true; // the window manager's settings are read as a whole
    hand(s, "gap", 8);
    hand(s, "rounding", 2);
    s.outsider("gap", 13);
    s.undo("");
    s.undo("");
    assert.deepEqual(values, { gap: 13, rounding: 1 });
    assert.equal(s.shown()[0], "Changed again since, so left as it is: gap.");
});

test("an undo while a page's own write is still out does not take the old value on disk for a change", () => {
    const values = { keep: 10 }, s = settings(values), out = [];
    s.stores = { page: { write: (key, v, done) => { values[key] = v; out.push(done); } } };
    s.setError = () => {};
    s.actionKeys = {};
    s.write = s.writeChange = vm.runInContext(body("Changes.qml", "write"), context({ root: s }));
    const keep = v => { s.set({ store: "page", key: "keep" }, v, "Snapshots kept", ""); s.undoStack[0].at = clock += 5000; };
    keep(11);
    keep(12);
    s.outsider("keep", 10); // the password prompt is open: nothing is on disk yet
    s.undo("");
    s.late(); // the prompt stays open longer than an undo waits
    assert.equal(values.keep, 11);
    assert.ok(!s.shown().some(n => n.startsWith("Changed again")));
    // every write counted once, however often a store answers
    out.forEach(done => { done(true); done(true); });
    assert.equal(s.storeWrites, 0);
    s.undo("");
    assert.equal(values.keep, 10);
});

test("undos pressed faster than the values are read go one after the other", () => {
    const values = { speed: 1 }, s = settings(values);
    s.slow = true;
    hand(s, "speed", 2);
    const newest = hand(s, "speed", 3);
    s.undoEntry(newest);
    s.undoEntry(newest);
    s.undo("");
    assert.equal(s.undoing.length, 2);
    s.answer();
    assert.equal(values.speed, 1);
    assert.equal(s.undoing.length, 0);
    assert.deepEqual(s.shown(), []);
});

test("an undo reads only once the writes before it have ended, and not at all behind one that hangs", () => {
    const values = { speed: 1, gap: 4 }, s = settings(values);
    hand(s, "gap", 8, "page");
    hand(s, "speed", 2, "page");
    s.undo("");
    assert.equal(values.speed, 1);
    // the write of that undo is still out when the next is pressed
    s.writing = true;
    s.outsider("gap", 6);
    s.undo("");
    assert.deepEqual([values.gap, s.sent], [8, 1]);
    s.undoGoesOn();
    assert.equal(values.gap, 8);
    s.writing = false;
    s.undoGoesOn();
    assert.equal(values.gap, 6);
    assert.equal(s.undoing.length, 0);

    hand(s, "speed", 3, "page");
    s.writing = s.slow = true;
    s.undo("");
    assert.equal(values.speed, 3);
    s.late();
    assert.equal(values.speed, 1);
});

// Qt.callLater runs a function once however often it was asked for, with the last arguments
function later() {
    const queue = new Map();
    return { callLater: (f, ...args) => { queue.delete(f); queue.set(f, args); }, run: () => queue.forEach((args, f) => f(...args)) };
}

test("every value a page asks for at once is read", () => {
    const Qt = later(), read = [];
    const root = { revision: 0, requested: {}, commandValues: {}, tokens: {}, frames: {}, watchers: {}, files: {},
                   readCommand: b => read.push(b.get[0]), listen: n => read.push(n), watch: k => read.push(k) };
    const scope = context({ root, Qt });
    for (const [file, name] of [["Changes.qml", "keyOf"], ["Changes.qml", "stored"], ["Live.qml", "topic"], ["Live.qml", "file"]])
        root[name] = vm.runInContext(body(file, name), scope);
    for (const get of ["one", "two", "three"])
        root.stored({ store: "command", get: [get] });
    for (const name of ["phone", "sound"])
        root.topic(name);
    for (const name of ["launcher", "dock"])
        root.file(name, name + ".json", true);
    Qt.run();
    assert.deepEqual(read, ["one", "two", "three", "phone", "sound", "launcher", "dock"]);
});

// An undo trusts what these stores give back when they are read again: a value in another form, or a
// list with something left out, looks like a change made elsewhere and is lost. Before a store joins
// them, try its settings with tests/settings-undo.py
test("the stores an undo reads again are the ones tried", () => {
    const dir = new URL("../components/", import.meta.url);
    const stores = fs.readdirSync(dir, { recursive: true }).filter(f => f.endsWith(".qml") && /function reread\(key, done\)/.test(fs.readFileSync(new URL(f, dir), "utf8")));
    assert.deepEqual(stores.sort(), ["animations/PresetStore.qml", "bluetooth/BluetoothStore.qml", "lock-screen/LockPromptStore.qml", "screen-capture/RecordingStore.qml",
        "terminal/TerminalStore.qml", "updates/UpdatesStore.qml", "voice-typing/DictationStore.qml", "wifi/WifiStore.qml", "window-behaviour/OutputTilingStore.qml"]);
});

test("a stored map a later change set again stays whole, and says so", () => {
    // a picture and what is known of it belong together: half of one and half of the other is neither
    const none = { path: "", kind: "default", bytes: 0 }, one = { path: "/1", kind: "image", bytes: 1 }, two = { path: "/2", kind: "image", bytes: 2 };
    const values = { cover: none }, s = settings(values);
    const old = hand(s, "cover", one);
    hand(s, "cover", two);
    s.undoEntry(old);
    assert.deepEqual({ ...values.cover }, two);
    assert.equal(s.shown()[0], "Changed again since, so left as it is: cover.");
    s.undo("");
    assert.deepEqual({ ...values.cover }, one);
});

test("the undo of a whole card's reset leaves the picture chosen after it and names that, and the other way round", () => {
    const card = { text: "mine", hero: { kind: "custom", source: "/1" } };
    const store = () => {
        const s = settings({});
        let kept = structuredClone(card);
        s.stored = b => b.key === "*" ? kept : kept[b.key];
        s.write = s.writeChange = (b, v) => { kept = structuredClone(b.key === "*" ? v : { ...kept, [b.key]: v }); };
        s.put = (key, v, label) => { s.set({ store: "card", key, fallback: { kind: "default", source: "" } }, v, label, ""); s.undoStack[0].at = clock += 5000; return s.undoStack[0]; };
        s.kept = () => JSON.parse(JSON.stringify(kept));
        s.stores.card = { partLabel: vm.runInNewContext("(" + body("../components/about/CardStore.qml", "partLabel") + ")") };
        s.outsideCard = v => { kept = v; };
        return s;
    };
    let s = store();
    const reset = s.put("*", {}, "System card");
    s.put("hero", { kind: "custom", source: "/2" }, "Card picture");
    s.undoEntry(reset);
    assert.deepEqual(s.kept(), { text: "mine", hero: { kind: "custom", source: "/2" } });
    assert.equal(s.shown()[0], "Changed again since, so left as it is: Card picture.");

    s = store();
    const picture = s.put("hero", { kind: "custom", source: "/2" }, "Card picture");
    s.put("*", {}, "System card");
    s.undoEntry(picture);
    assert.deepEqual(s.kept(), {});
    assert.equal(s.shown()[0], "Changed again since, so left as it is: Card picture.");

    // another program writes the card, and the card shows it before Undo is pressed
    s = store();
    const stock = s.put("*", {}, "System card");
    s.outsideCard({ text: "theirs" });
    s.undoEntry(stock);
    assert.deepEqual(s.kept(), { text: "theirs", hero: { kind: "custom", source: "/1" } });
    assert.equal(s.shown()[0], "Changed again since, so left as it is: Words.");
    const words = s.put("text", "mine again", "Card words");
    s.outsideCard({ text: "theirs" });
    s.undoEntry(words);
    assert.deepEqual(s.kept(), { text: "theirs" });
});

test("a map read back in a form of its own still goes back", () => {
    const values = { looks: { gap: 1 } }, s = settings(values);
    const old = hand(s, "looks", { gap: 2 });
    values.looks = { gap: "2px" };
    s.undoEntry(old);
    assert.deepEqual({ ...values.looks }, { gap: 1 });
    assert.deepEqual(s.shown(), []);
});

test("an entry of a stored list changed twice: undoing the first does not bring the old one back beside it, and says so", () => {
    for (const [was, first, second] of [
        [["A", "X"], ["B", "X"], ["C", "X"]], // edited, edited again
        [["X"], ["X", "N"], ["X", "O"]],      // added, then edited
        [["A", "X"], ["B", "X"], ["X"]],      // edited, then removed
    ]) {
        const values = { gestures: was }, s = settings(values);
        const old = hand(s, "gestures", first);
        hand(s, "gestures", second);
        s.undoEntry(old);
        assert.deepEqual([...values.gestures], second);
        assert.equal(s.shown()[0], "Changed again since, so left as it is: gestures.");
    }
});

test("a later change to another entry of a stored list keeps it, and the older goes back", () => {
    for (const [was, first, second, back] of [
        [["A", "X"], ["B", "X"], ["B", "Y"], ["A", "Y"]],
        [["A", "X"], ["X"], ["X", "Y"], ["A", "X", "Y"]],
        [["X"], ["X", "N"], ["X"], ["X"]],    // added, then removed: nothing left to undo
    ]) {
        const values = { gestures: was }, s = settings(values);
        const old = hand(s, "gestures", first);
        hand(s, "gestures", second);
        s.undoEntry(old);
        assert.deepEqual([...values.gestures], back);
        assert.ok(!s.shown().some(n => /left as it is/.test(n)));
    }
});

test("a whole apply writes every part, and its undo resets the unset, spares hand changes and runs what comes with it", () => {
    const values = { same: true, gaps: 5 };
    const s = settings(values);
    const written = [];
    const write = s.write;
    s.write = s.writeChange = (bind, v, label, page, settled) => {
        written.push([bind.key, v]);
        write(bind, v, label, page, settled);
    };
    const part = (key, after) => ({ bind: bind(key), after, label: key });
    s.setMany([part("same", true), part("unset", 3), part("gaps", 9)], "", "Oxta", "Now using Oxta", undefined, true, true);
    assert.deepEqual(written.map(w => w[0]), ["same", "unset", "gaps"]);
    let then = 0;
    s.undoStack[0].then = () => then++;
    values.gaps = 11;
    written.length = 0;
    s.putBack(s.undoStack[0]);
    assert.deepEqual(written, [["same", true], ["unset", undefined]]);
    assert.equal(values.gaps, 11);
    assert.equal(then, 1);
});

test("Undo drops the look the apply first kept, only when everything went back", () => {
    const ran = (noLook, kept, restored, lookUndo, committed = true) => {
        const calls = [];
        const Changes = { reloadDesktop() {}, touch() {}, run: (argv, done) => { calls.push(argv[2]); done(argv[2] === "look-undo" ? lookUndo : true); } };
        const scope = context({ Changes, Bus: { run: (line, done) => done(committed) }, Settings: { flushWrites() {}, afterWrites: f => f() } });
        vm.runInContext(body("../components/shells/PresetGroup.qml", "undoer"), scope)(noLook, null, kept)(restored);
        return calls.join(" ");
    };
    assert.equal(ran(false, false, true, true), "look-undo look-forget");
    assert.equal(ran(true, false, true, true), "look-forget");
    assert.equal(ran(false, true, true, true), "look-undo", "an earlier apply's kept look stays");
    assert.equal(ran(false, false, true, false), "look-undo", "a failed Undo keeps it");
    assert.equal(ran(true, false, false, true), "", "so does a setting that did not go back");
    assert.equal(ran(true, false, true, true, false), "", "and a commit that failed, which brings the old look back");
});
