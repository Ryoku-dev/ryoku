// node components/ask/desk.test.mjs
import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";

function load(path) {
    const ctx = vm.createContext({});
    vm.runInContext(fs.readFileSync(new URL(path, import.meta.url), "utf8").replace(/^\.(pragma|import) .*$/gm, ""), ctx);
    return ctx;
}
const desk = load("desk.js");
const bar = load("../../schema/bar.js");
const widgets = load("../../schema/desktop-dock.js");
const tr = s => s;
// values made inside the vm are of another realm
const plain = v => JSON.parse(JSON.stringify(v));

const screens = desk.screens([
    { name: "DP-2", model: "DELL U2720Q", width: 1920, height: 1080, x: 1920, y: 0 },
    { name: "eDP-1", model: "", width: 1920, height: 1200, x: 0, y: 0 },
]);

test("screens are numbered left to right and the built-in one is marked", () => {
    assert.deepEqual(plain(screens.map(s => [s.n, s.name, s.builtin])), [[1, "eDP-1", true], [2, "DP-2", false]]);
});

test("one row for each screen, bar and widgets", () => {
    const row = bar.screenRow(screens[1], tr);
    assert.equal(row.id, "show-bar-DP-2");
    assert.equal(row.changeLabel, "Bar on DELL U2720Q");
    assert.equal(row.detail, "DP-2, 1920 × 1080");
    assert.equal(row.bind.key, "displays.bar.DP-2");
    assert.equal(widgets.screenRow(screens[0], tr).changeLabel, "Widgets on eDP-1");
    assert.equal(widgets.screenRow(screens[0], tr).bind.key, "displays.widgets.eDP-1");
});

function entry(id, label, more) {
    return { id, label, keywords: "", section: "", page: "", detail: "", change: true, ...more };
}

test("every word first, any word when too few hold them all", () => {
    const list = [
        entry("bar/show-bar-eDP-1", "Bar on eDP-1", { keywords: desk.screenWords(screens[0]) }),
        entry("bar/show-bar-DP-2", "Bar on DELL", { keywords: desk.screenWords(screens[1]) }),
        entry("window-style/gaps", "Gaps between windows"),
    ];
    assert.equal(desk.rank(list, "hide the bar on my second screen", {})[0].id, "bar/show-bar-DP-2");
    assert.equal(desk.rank(list, "gap", {})[0].id, "window-style/gaps");
    assert.equal(desk.rank(list, "spacing", { spacing: "gaps" })[0].id, "window-style/gaps");
    assert.equal(desk.rank(list, "constructor zebra", {}).length, 0);
    assert.equal(desk.rank(Array.from({ length: 30 }, (_, i) => entry("p/" + i, "Bar " + i)), "bar", {}).length, 10);
});

const toggle = { control: "toggle", label: "Bar" };
const style = { control: "picker", label: "Style", options: [{ label: "Dusky", value: "dusky" }, { label: "Fade out", value: "fade" }] };
const opacity = { control: "slider", label: "Opacity", min: 0.4, max: 1, step: 0.01, pct: true };
const speed = { control: "slider", label: "Speed", min: 0.25, max: 3, step: 0.05, pct: true };
const gaps = { control: "stepper", label: "Gaps", min: 0, max: 40, unit: "px" };

test("values are read as a person or a small model writes them", () => {
    const ok = (row, raw, value) => assert.deepEqual(plain(desk.readValue(row, raw, tr)), { value }, row.label + " " + raw);
    for (const on of [true, "true", "On", "ON", 1])
        ok(toggle, on, true);
    ok(toggle, "off", false);
    ok(style, "fade OUT", "fade");
    ok(style, "Dusky", "dusky");
    ok(opacity, "80%", 0.8);
    ok(opacity, 80, 0.8);
    ok(opacity, "0.8", 0.8);
    ok(speed, "150%", 1.5);
    ok(speed, 2, 2);
    ok(gaps, "12", 12);
    ok(gaps, "12px", 12);
    ok({ control: "color", label: "C" }, "#FF0000", "#ff0000");
    ok({ control: "text", label: "T" }, "fr", "fr");
});

test("a value out of range or unknown says what the row takes", () => {
    assert.equal(desk.readValue(opacity, "10%", tr).error, "Opacity takes 40% to 100%, step 1%.");
    assert.equal(desk.readValue(gaps, "lots", tr).error, "Gaps takes 0 px to 40 px, step 1 px.");
    assert.equal(desk.readValue(style, "neon", tr).error, "Style takes Dusky, Fade out.");
    for (const bad of [null, {}, "maybe"])
        assert.ok(desk.readValue(toggle, bad, tr).error);
});

const rows = {
    "bar/show-bar-DP-2": { row: { control: "toggle", bind: { store: "settings", key: "displays.bar.DP-2" } }, label: "Bar on DELL U2720Q", value: true, change: true },
    "a/speed": { row: speed, label: "Speed", value: 1, change: true, note: "Speed has no effect until Animations changes." },
    "a/gallery": { row: {}, label: "Bar style", change: false },
};
const lookup = id => rows[id] || null;
const make = changes => desk.plan({ title: "Hide the bar", changes }, lookup, tr);

test("a plan names each change in the person's words", () => {
    const got = plain(make([{ id: "bar/show-bar-DP-2", value: "off" }, { id: "a/speed", value: "100%" }]));
    assert.deepEqual(got.rows, [{ label: "Bar on DELL U2720Q", from: "On", to: "Off" }]);
    assert.equal(got.parts[0].from, true);
    assert.equal(got.parts[0].to, false);
    assert.deepEqual(plain(make([{ id: "a/speed", value: "2" }]).notes), [rows["a/speed"].note]);
});

test("a plan that cannot be made says what to do", () => {
    assert.match(make([{ id: "bar.hidden", value: 1 }]).error, /no setting `bar.hidden`.*settings_find/);
    assert.match(make([{ id: "a/gallery", value: "x" }]).error, /settings_show/);
    assert.match(make([{ id: "a/speed", value: "900%" }]).error, /takes/);
    assert.match(make([]).error, /at least one/);
    assert.match(make(Array(21).fill({ id: "a/speed", value: 2 })).error, /at most 20/);
    assert.equal(make([{ id: "bar/show-bar-DP-2", value: true }]).say, "Bar on DELL U2720Q is already On.");
});

test("put back leaves what the person changed since", () => {
    const parts = [{ bind: "a", from: 1, to: 2 }, { bind: "b", from: 1, to: 2 }, { bind: "c", from: 1, to: 2 }];
    const got = desk.putBack(parts, b => ({ a: 2, b: 7, c: 1 })[b]);
    assert.deepEqual(plain([got.back.map(p => p.bind), got.kept.map(p => p.bind)]), [["a"], ["b"]]);
});

test("a secret is never changed from here", () => {
    const row = { id: "hotspot-password", label: "Hotspot password", control: "text", bind: { store: "wifi", key: "hotspot.password" } };
    assert.equal(desk.changeable(row), false);
});

test("only a text value can be a secret", () => {
    const row = { id: "retry-prompt", label: "Retry a waiting password prompt", control: "toggle", bind: { store: "lockprompt", key: "retry" } };
    assert.equal(desk.changeable(row), true);
});

test("one stray word does not fill the list", () => {
    const list = [entry("a", "Bar on DP-2 second screen"), entry("b", "Bar on eDP-1 screen"), entry("c", "Snap to screen edges")];
    assert.deepEqual(plain(desk.rank(list, "bar second screen", {}).map(e => e.id)), ["a", "b"]);
});

test("every row a plan can change names a store the desk can reach", () => {
    for (const [name, file] of Object.entries(desk.STORES)) {
        const source = fs.readFileSync(new URL("../" + file, import.meta.url), "utf8");
        assert.ok(source.includes(`Changes.registerStore("${name}"`), file + " registers " + name);
    }
    const dir = new URL("../../schema/", import.meta.url);
    let seen = 0;
    for (const file of fs.readdirSync(dir).filter(f => f.endsWith(".js") && f !== "index.js" && f !== "ItemSchemas.js")) {
        for (const row of load("../../schema/" + file).rows || []) {
            if (row.template || !row.bind || !["toggle", "segmented", "stepper", "slider", "picker", "color", "text"].includes(row.control))
                continue;
            seen++;
            assert.ok(desk.BUILT_IN.includes(row.bind.store) || desk.STORES[row.bind.store], `${file} ${row.id}: ${row.bind.store}`);
        }
    }
    assert.ok(seen > 250, "rows read: " + seen);
});
