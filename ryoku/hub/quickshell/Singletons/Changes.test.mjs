// node Singletons/Changes.test.mjs
// the undo of Settings, run from Changes.qml and Hub.qml themselves over a store in memory
import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";

const source = file => fs.readFileSync(new URL(file, import.meta.url), "utf8");
const body = (file, name) => {
    const m = source(file).match(new RegExp(`^( *)function (${name}\\([^)]*\\) \\{[^]*?\\n)\\1\\}`, "m"));
    assert.ok(m, `${name} in ${file}`);
    return `(function ${m[2]}})`;
};

function settings(values) {
    const said = [], cards = [];
    const root = { undoStack: [], recent: [], undoing: [], outside: {}, writing: false, revision: 0, stores: {}, said, cards };
    const scope = vm.createContext({ root, Date, I18n: { tr: s => s } });
    for (const name of ["keyOf", "clone", "stable", "same", "value", "beforeOf", "changeValue", "after", "setMany", "set",
                        "sameSetting", "relist", "reverted", "isMap", "undoEntry", "undoNext", "putBack", "undo", "changedSince", "writtenSince", "writtenOutside", "keysChangedSince", "entryGone"])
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
        const read = () => { binds.forEach(b => { if (b.key in lives) { values[b.key] = lives[b.key]; delete lives[b.key]; } }); done(true); };
        root.slow && binds.length ? reads.push(read) : read();
    };
    root.answer = () => { while (reads.length) reads.pop()(); };

    // the notices of Hub.qml
    const placards = { cards: [] };
    const hub = vm.createContext({ placards, Changes: root, Lithic: { style: { size: { placardStackCount: 3 } } }, I18n: { tr: s => s },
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

const bind = key => ({ store: "settings", key });
const part = (key, after) => ({ bind: bind(key), after, label: key });
let clock = Date.now() - 3600000; // in the past, so two changes made here never count as one drag
const helper = (s, parts, title) => { s.setMany(parts, "", title, title, () => {}, true); s.undoStack[0].at = clock += 5000; return s.undoStack[0]; };
const hand = (s, key, v) => { s.set(bind(key), v, key, ""); s.undoStack[0].at = clock += 5000; return s.undoStack[0]; };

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
    const mine = hand(s, "colour", "red");
    values.colour = "#ff0000";
    helper(s, [part("speed", 4)], "Speed: 4");
    s.undoEntry(mine);
    assert.deepEqual(values, { speed: 4, colour: "#fff" });
    // nor does a later change that was taken back hold it
    const first = hand(s, "speed", 5);
    s.undoEntry(helper(s, [part("speed", 6)], "Speed: 6"));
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

test("a helper change leaves alone only what another program wrote", () => {
    const values = { speed: 1, gap: 4 }, s = settings(values);
    const old = helper(s, [part("speed", 2), part("gap", 8)], "2 settings");
    s.outsider("speed", 9);
    s.undoEntry(old);
    assert.deepEqual(values, { speed: 9, gap: 4 });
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

test("an undo right after a change does not wait for a read", () => {
    const values = { speed: 1 }, s = settings(values);
    s.slow = s.writing = true;
    hand(s, "speed", 2);
    s.undo("");
    assert.equal(values.speed, 1);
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
    const card = { words: "mine", hero: { kind: "custom", source: "/1" } };
    const store = () => {
        const s = settings({});
        let kept = structuredClone(card);
        s.stored = b => b.key === "*" ? kept : kept[b.key];
        s.write = s.writeChange = (b, v) => { kept = structuredClone(b.key === "*" ? v : { ...kept, [b.key]: v }); };
        s.put = (key, v, label) => { s.set({ store: "card", key, fallback: { kind: "default", source: "" } }, v, label, ""); s.undoStack[0].at = clock += 5000; return s.undoStack[0]; };
        s.kept = () => JSON.parse(JSON.stringify(kept));
        return s;
    };
    let s = store();
    const reset = s.put("*", {}, "System card");
    s.put("hero", { kind: "custom", source: "/2" }, "Card picture");
    s.undoEntry(reset);
    assert.deepEqual(s.kept(), { words: "mine", hero: { kind: "custom", source: "/2" } });
    assert.equal(s.shown()[0], "Changed again since, so left as it is: Card picture.");

    s = store();
    const picture = s.put("hero", { kind: "custom", source: "/2" }, "Card picture");
    s.put("*", {}, "System card");
    s.undoEntry(picture);
    assert.deepEqual(s.kept(), {});
    assert.equal(s.shown()[0], "Changed again since, so left as it is: Card picture.");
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
