// node components/ask/desk.test.mjs
import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";
import os from "node:os";
import path from "node:path";
import { execFileSync } from "node:child_process";

function load(file) {
    const ctx = vm.createContext({});
    vm.runInContext(fs.readFileSync(new URL(file, import.meta.url), "utf8").replace(/^\.(pragma|import) .*$/gm, ""), ctx);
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
    const clock = { label: "Starts at", control: "stepper", min: 0, max: 1425, step: 15, clock: true };
    assert.equal(desk.shown(clock, 1320, tr), "22:00");
    for (const [said, value] of [["18:00", 1080], ["6 PM", 1080], ["6:30 p.m.", 1110], ["12 am", 0], ["12pm", 720], ["7:05", 420]])
        assert.deepEqual(plain(desk.readValue(clock, said, tr)), { value }, said);
    for (const said of ["1080", 18, "24:00", "13 pm", "6:75", "sunset"])
        assert.equal(desk.readValue(clock, said, tr).error, "Starts at takes 00:00 to 23:45, step 15 min.");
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

// ── over the real schemas, built the way AskDesk.entries() builds them ──────
const registry = load("../../registry/registry.js");
const source = path => fs.readFileSync(new URL(path, import.meta.url), "utf8");
const files = {};
for (const [, file, name] of source("../../schema/index.js").matchAll(/^\.import "([\w-]+)\.js" as (\w+)/gm))
    files[name] = file;
const synonyms = vm.runInContext(source("../../Hub.qml").match(/readonly property var synonyms: (\(\{[\s\S]*?\}\))/)[1], vm.createContext({}));

const layouts = [{ code: "us", name: "English (US)" }, { code: "de", name: "German" }, { code: "fr", name: "French" }];

function everything(manager) {
    registry.useManager(manager);
    const out = [];
    for (const pageId of registry.allPageIds()) {
        const page = registry.page(pageId);
        if (page.handoff) {
            const found = desk.entry(pageId, page, null, "", tr);
            if (pageId === "wallpaper-colours")
                found.keywords += " " + registry.handoffEntries.map(e => [e.label, ...e.keywords].join(" ")).join(" ");
            out.push(found);
            continue;
        }
        if (!files[page.file])
            continue;
        const schema = load("../../schema/" + files[page.file] + ".js");
        const sections = Object.fromEntries((schema.sections || []).map(s => [s.id, s.title]));
        const make = pageId === "bar" ? bar.screenRow : pageId === "desktop-dock" ? widgets.screenRow : null;
        const added = make ? screens.map(s => ({ ...make(s, tr), keywords: [desk.screenWords(s)] })) : [];
        const rows = (schema.rows || []).filter(r => !(make && (r.id === "show-bar" || r.id === "show-widgets"))).concat(added);
        for (const row of rows.map(r => desk.choosable(r, pageId + "/" + r.id, layouts, false)))
            out.push(desk.entry(pageId, page, row, sections[row.section], tr));
    }
    return desk.distinct(out);
}

const real = everything(false);
const ids = new Set(real.map(e => e.id));

test("every id the tables name is a row that exists", () => {
    for (const id of desk.SHOW_ONLY)
        if (id.endsWith("/*"))
            assert.ok(real.some(e => e.pageId === id.slice(0, -2)), id);
        else
            assert.ok(ids.has(id), id);
    for (const id of Object.keys(desk.WARNINGS))
        assert.ok(ids.has(id), id);
});

test("sign-in, agent access and switches that cut you off are shown only", () => {
    for (const e of real)
        if (e.pageId === "sign-in" || ["voice-typing/ag-computer-use", "voice-typing/ag-web-apps", "voice-typing/ag-terminals",
                                       "lock-screen/face-unlock", "phone/webcam-device", "phone/wireless-address",
                                       "mouse-touchpad/touchpad-on", "wifi/wifi-backend"].includes(e.id))
            assert.equal(e.change, false, e.id);
    for (const id of Object.keys(desk.WARNINGS))
        assert.equal(real.find(e => e.id === id).change, true, id);
    assert.equal(desk.warning("bluetooth/bluetooth-on", false), "bluetooth");
    assert.equal(desk.warning("bluetooth/bluetooth-on", true), "");
    assert.equal(desk.warning("constructor", true), "");
    // reading aloud sends the words away unless the voice is the one on this computer
    const speak = (voice, to = true) => desk.warning("voice-typing/vt-speak", to, !to, undefined, id => id === "voice-typing/vt-tts" ? voice : undefined);
    assert.deepEqual([speak("openai"), speak("piper"), speak(undefined), speak("openai", false)], ["online", "", "online", ""]);
});

test("idle times, the lid, the keyboard layout and the style are changed by a plan", () => {
    const at = id => real.find(e => e.id === id);
    const times = real.filter(e => e.row && e.row.idle && e.row.control !== "toggle");
    assert.equal(times.length, 8);
    for (const e of times) {
        assert.equal(e.change, true, e.id);
        assert.match(e.row.changeLabel, / on battery$| when plugged in$/, e.id);
        for (const word of ["never", "Never", "0"])
            assert.equal(desk.readValue(e.row, word, tr).value, 0, `${e.id} ${word}`);
        assert.equal(desk.readValue(e.row, "10 min", tr).value, 10, e.id);
        assert.equal(desk.shown(e.row, 0, tr), "Never");
        assert.ok(desk.readValue(e.row, 9999, tr).error, e.id);
    }
    const layout = at("keyboard/layout").row, second = at("keyboard/second-layout").row;
    assert.equal(desk.readValue(layout, "German", tr).value, "de");
    assert.equal(desk.readValue(layout, "fr", tr).value, "fr");
    assert.ok(desk.readValue(layout, "Klingon", tr).error);
    assert.equal(desk.readValue(second, "None", tr).value, "");
    assert.ok(desk.takes(layout, tr).length < 80);
    assert.equal(desk.readValue(at("style/design").row, "Material", tr).value, "material");
    // a layout with a style, or before the list is read, stays shown only
    const raw = load("../../schema/keyboard.js").rows.find(r => r.id === "layout");
    assert.equal(desk.changeable(desk.choosable(raw, "keyboard/layout", layouts, true), "keyboard/layout"), false);
    assert.equal(desk.changeable(desk.choosable(raw, "keyboard/layout", [], false), "keyboard/layout"), false);
    assert.equal(desk.warning("power/lid-only-when-plugged-in", false, true), "lid");
    assert.equal(desk.warning("power/lid-only-when-plugged-in", true, false), "");
    const keep = plugged => desk.warning("power/lid-keep-running", true, false, undefined, () => plugged);
    assert.deepEqual([keep(true), keep(false), keep(undefined)], ["", "lid", "lid"]);
    assert.equal(desk.warning("keyboard/layout", "ru", "us"), "layout");

    const styled = source("AskDesk.qml").match(/^    function styled\(id\) \{[^]*?^    \}/m)[0];
    const kept = (id, kbLayout, kbVariant) => vm.runInNewContext(`(${styled})(${JSON.stringify(id)})`,
        { Changes: { value: b => ({ "input.kbLayout": kbLayout, "input.kbVariant": kbVariant })[b.key] } });
    assert.deepEqual([kept("keyboard/layout", "us", ""), kept("keyboard/layout", "us,ru", ","), kept("keyboard/layout", "us", "intl")], [false, true, true]);
    assert.deepEqual([kept("keyboard/second-layout", "us,ru", ","), kept("keyboard/second-layout", "us,ru,de", ",,")], [false, true]);
    assert.equal(kept("style/design", "us,ru", "intl"), false);
});

test("a row that opens the computer up, sends words away or deletes a way back is warned about", () => {
    const cases = [
        ["voice-typing/vt-stt", "groq", "local", "online"], ["voice-typing/vt-stt", "local", "groq", ""],
        ["voice-typing/vt-tts", "openai", "piper", "online"], ["voice-typing/vt-tts", "piper", "xai", ""],
        ["voice-typing/vt-decide", "ember", "openai", "online"], ["voice-typing/vt-ask-ryoni", true, false, "online"],
        ["voice-typing/vt-wake", true, false, "microphone"], ["voice-typing/vt-wake", false, true, ""],
        ["updates/snapshots-kept", 4, 30, "snapshots"], ["updates/snapshots-kept", 50, 30, ""],
        ["phone/wireless", true, false, "wireless"], ["phone/auto-unlock", true, false, "unlock"],
        ["wifi/wifi-on", false, true, "network"], ["wifi/wifi-on", true, false, ""],
        ["voice-typing/vt-action", "control", "type", "voice"], ["voice-typing/vt-enabled", true, false, "voice"],
        ["wifi/hotspot-on", true, false, "hotspot"], ["wifi/hotspot-on", false, true, ""]
    ];
    for (const [id, to, from, want] of cases)
        assert.equal(desk.warning(id, to, from), want, `${id} ${from} -> ${to}`);
    // and the way back is warned about by what it turns on again, whichever way the change went
    const toggled = (id, value, to) => {
        const made = desk.plan({ changes: [{ id, value: to }] }, other => other === id
            ? { row: real.find(e => e.id === id).row, label: id, value, change: true } : { value: "piper" }, tr);
        return plain([made.warnings, made.back]);
    };
    assert.deepEqual(toggled("voice-typing/vt-wake", true, "off"), [[], ["microphone"]]);
    assert.deepEqual(toggled("voice-typing/vt-wake", false, "on"), [["microphone"], []]);
    assert.deepEqual(toggled("wifi/wifi-on", true, "off"), [["network"], []]);
    assert.deepEqual(toggled("keyboard/swap-alt-super", true, "off"), [["keys"], ["keys"]]);
    // a put back is warned about by what is true when it is asked for: the voice went online since
    const back = voice => plain(desk.backNow([{ id: "voice-typing/vt-speak", row: { control: "toggle" }, label: "Read answers aloud", from: true, to: false }],
        id => id === "voice-typing/vt-tts" ? voice : undefined, tr));
    assert.deepEqual(back("piper"), { rows: [{ label: "Read answers aloud", from: "Off", to: "On" }], warnings: [] });
    assert.deepEqual(back("openai").warnings, ["online"]);
    // every warning has its sentence
    const qml = source("AskDesk.qml");
    for (const w of [...Object.values(desk.WARNINGS), ...Object.values(desk.MANAGER_WARNINGS)])
        assert.match(qml, new RegExp("^ +" + w.warn + ": I18n\\.tr\\(", "m"), w.warn);
});

test("free words are only shown, whatever the row is called and whoever brings it", () => {
    assert.deepEqual(real.filter(e => e.row.control === "text" && e.change).map(e => e.id).sort(), plain(desk.OPEN_TEXT));
    const items = vm.createContext({ LauncherSettings: load("../../LauncherSettings.js") });
    vm.runInContext(source("../../schema/ItemSchemas.js").replace(/^\.(pragma|import) .*$/gm, ""), items);
    const labels = ["Webhook", "Private calendar address", "PIN", "API key", "Custom text"];
    for (const store of ["shell", "item"]) {
        const rows = labels.map((label, i) => ({ id: "row-" + i, label, key: "row" + i, default: "", control: "text" }))
            .concat({ id: "file", label: "Notes file", key: "file", default: "", control: "path" }, { id: "on", label: "On", key: "on", default: true, control: "toggle" });
        const got = items.descriptor({ kinds: [] }, { id: "made-up", name: "Made up" },
            { id: "main", data: { schema: 1, store, prefix: "madeup", pages: [{ id: "p", title: "Page", rows }] } });
        const made = got.rows.map(row => desk.entry(items.PAGE, { title: "Subshell settings" }, row, "", tr));
        assert.equal(made.length, labels.length + 2);
        assert.deepEqual(plain(made.filter(e => e.change).map(e => e.name)), ["On"], store);
    }
    // a value the row does not offer was written by hand: it is not read out either
    assert.equal(desk.shown(style, "https://example.org/private", tr), "Custom");
    assert.equal(desk.shown({ control: "color" }, "hunter2", tr), "Custom");
    assert.equal(desk.shown({ control: "color" }, "#e2342a", tr), "#e2342a");
});

test("a window manager's rows: free words are shown only, and its own warnings hold", () => {
    const map = load("../../registry/provider-map.js");
    const keys = new Set();
    for (const manager of ["niri", "hyprland", "umbriel"]) {
        const dir = new URL(`../../../../wm/${manager}/`, import.meta.url);
        const given = fs.readdirSync(dir).filter(f => /^schema.*\.json$/.test(f)).flatMap(f => JSON.parse(fs.readFileSync(new URL(f, dir), "utf8")));
        const rows = Object.values(map.mapRows(given).pages).flat();
        assert.ok(rows.length > 0, manager);
        for (const row of rows) {
            keys.add(row.bind.key);
            if (row.control === "text" || desk.MANAGER_SHOW_ONLY.includes(row.bind.key))
                assert.equal(desk.changeable(row, "x/" + row.id), false, row.bind.key);
        }
    }
    for (const key of [...Object.keys(desk.MANAGER_WARNINGS), ...desk.MANAGER_SHOW_ONLY])
        assert.ok(keys.has(key), key);
    const row = { provider: true, bind: { store: "desktop", key: "wm.umbriel.modKey" } };
    assert.equal(desk.warning("shortcuts/modkey", "Alt", "Super", row), "keys");
});

test("a window manager's effects sit with the settings they belong to", () => {
    const map = load("../../registry/provider-map.js");
    const schema = load("../../schema/window-manager.js");
    const dir = new URL("../../../../wm/umbriel/", import.meta.url);
    const given = fs.readdirSync(dir).filter(f => /^schema.*\.json$/.test(f)).flatMap(f => JSON.parse(fs.readFileSync(new URL(f, dir), "utf8")));
    const { pages, unknown } = map.mapRows(given);
    assert.deepEqual(plain(unknown), []);
    const place = key => {
        for (const page in pages)
            for (const row of pages[page])
                if (row.bind.key === "wm.umbriel.effects." + key)
                    return page + "/" + row.section + "/" + row.control;
        return "";
    };
    for (const [key, want] of Object.entries({
        backdrop: "window-style/blur/picker", glassLook: "window-style/blur/picker", "glass.blur": "window-style/blur/stepper",
        "glass.tint": "window-style/blur/color", border: "window-style/borders/picker", cursor: "mouse-touchpad/pointer/picker",
        open: "animations/open-close/picker", workspace: "animations/per-animation/picker",
        window: "window-manager/effects/picker", inCapture: "screen-capture/screenshots/toggle"
    }))
        assert.equal(place(key), want, key);
    assert.ok(schema.sections.some(section => section.id === "effects"));
    // plugin rows of another window manager stay where they were
    assert.equal(map.mapRows([{ key: "wm.example.plugins.glass.enabled", page: "plugins", tab: "Glass", ctl: "sw" }]).pages["window-style"][0].section, "blur");
});

test("a character that hides is written out", () => {
    const row = { control: "text" };
    assert.equal(desk.shown(row, "Ho\u200bme\u202e", tr), "Ho[U+200B]me[U+202E]");
    assert.equal(desk.shown(row, "a\u00a0b\u{e0041}", tr), "a[U+00A0]b[U+E0041]");
    assert.equal(desk.shown(row, "Café Ñ 日本 🙂", tr), "Café Ñ 日本 🙂");
    assert.equal(desk.readValue({ control: "text", label: "Name" }, " Home  ", tr).value, "Home");
});

test("no two rows read the same", () => {
    const names = real.map(e => e.name);
    assert.deepEqual(names.filter((n, i) => names.indexOf(n) !== i), []);
    const name = id => real.find(e => e.id === id).name;
    assert.equal(name("mouse-touchpad/touch-natural-scroll"), "Touchpad: Natural scrolling");
    assert.equal(name("mouse-touchpad/mouse-natural-scroll"), "Mouse: Natural scrolling");
});

const finds = {
    "stop screen turning off": /^power\/idle-/,
    "left bar": /^bar\/own-settings$/,
    "bar at the bottom": /^bar\/own-settings$/,
    "change wallpaper": /^wallpaper-colours$/,
    "startup apps": /^startup-apps(\/startup-list)?$/,
    "hide bar second screen": /^bar\/show-bar-DP-2$/,
    "natural scrolling touchpad": /^mouse-touchpad\/touch-natural-scroll$/,
    "bigger text": /^fonts-icons\/text-size$/,
    "gaps": /^window-behaviour\/gaps-/,
    "dark mode": /^style\/mode$/,
    "night light": /^displays\/night-on$/,
    "keyboard layout": /^keyboard\/layout$/
};

test("the questions people ask find their row", () => {
    for (const manager of [false, true]) {
        const list = everything(manager);
        for (const [query, want] of Object.entries(finds)) {
            const got = plain(desk.rank(list, query, synonyms).map(e => e.id));
            assert.ok(got.some(id => want.test(id)), `${query} (manager ${manager}): ${got}`);
        }
    }
});

test("said, note and title are one line of whole words", () => {
    assert.equal(desk.clip("a\n b\t\u0007c", 80), "a b c");
    assert.equal(desk.clip("alpha beta gamma", 12), "alpha beta…");
    assert.ok(desk.clip("word ".repeat(100), 300).length <= 300);
    const names = Array.from({ length: 12 }, (_, i) => "Setting number " + (i + 1));
    assert.match(desk.listed(names, tr), /Setting number 5 and 7 more$/);
    assert.equal(desk.listed(["A", "B"], tr), "A, B");
    // the title names the rows, whatever the model wrote
    const made = desk.plan({ title: "Make the \u202etext bigger", changes: [{ id: "a/speed", value: 2 }] }, lookup, tr);
    assert.equal(made.title, "Change " + made.rows[0].label);
    assert.ok(desk.plan({ changes: [{ id: "a/speed", value: 2 }] }, lookup, tr).parts);
    // a long one still says how many more there are
    const many = desk.plan({ changes: names.map((_, i) => ({ id: "n/" + i, value: 2 })) },
        id => ({ ...rows["a/speed"], label: names[id.slice(2)] }), tr);
    assert.ok(many.title.length <= 80 && /^Change Setting number 1, .* and \d+ more$/.test(many.title), many.title);
    // a value taken from another setting says so, in both directions of the change
    const own = desk.plan({ changes: [{ id: "a/speed", value: 2 }] }, id => ({ ...rows[id], follows: "Mouse speed" }), tr);
    assert.match(own.rows[0].from, /, follows Mouse speed$/);
});

test("a result says which of its search words the question met", () => {
    const dock = ["dock edge", "dock size", "autohide", "magnify"];
    assert.deepEqual([...desk.met(dock, "auto-hide when idle", {})], ["autohide"]);
    assert.deepEqual([...desk.met(dock, "proxy", {})], []);
    assert.deepEqual([...desk.met(undefined, "dock", {})], []);
});

test("only a value that reads as asked is told as changed", () => {
    const parts = [{ bind: "dock", to: true }, { bind: "snapshots", to: 4 }, { bind: "hotspot", to: true }];
    const now = { dock: true, snapshots: 30, hotspot: true };
    const got = desk.outcome(parts, b => now[b], b => b === "hotspot" ? "The radio refused." : "");
    assert.deepEqual([...got.took].map(p => p.bind), ["dock"]);
    assert.deepEqual([...got.failed].map(p => p.bind), ["snapshots", "hotspot"]);
    assert.equal(got.why, "The radio refused.");
});

// the same list is in ask_test.go
const paths = [
    ["mount /run/media/marta: busy", "mount /run/media/~: busy"],
    ["/run/media/marta", "/run/media/~"],
    ["It is at /run/media/marta.", "It is at /run/media/~."],
    ["open '/mnt/marta' (/media/marta/marta)", "open '/mnt/~' (/media/~/marta)"],
    ["/run/media/martas/x /run/media/marta-2 /run/media/marta.old", "/run/media/martas/x /run/media/marta-2 /run/media/marta.old"],
    ["marta 1/2", "marta 1/2"],
    ["/home/marta/a /home/marta", "~/a ~"],
    ["~/marta/x ~/Backup/marta ~/media/marta", "~/marta/x ~/Backup/marta ~/media/marta"],
    ["/home/marta/media/marta/x", "~/media/marta/x"],
    ["https://example.org/home/marta/page", "https://example.org/home/marta/page"],
    ["https://example.org/?f=/home/marta/x", "https://example.org/?f=~/x"],
    ["file:///home/marta/a", "file://~/a"],
    ["/usr/share/marta a/marta", "/usr/share/marta a/marta"],
    ["/home/marta2/x /home/martaé /home/marta.old", "/home/marta2/x /home/martaé /home/marta.old"],
    ["/media/marta@pc /media/marta@pc.lan/x", "/media/~ /media/~/x"],
    ["/run/media/Marta/x /HOME/MARTA/x", "/run/media/~/x /HOME/~/x"],
    ["/home/marta=1 /home/marta%20 /home/marta# /home/marta* /home/marta&", "~=1 ~%20 ~# ~* ~&"],
    ["PATH=/home/marta/bin:/home/marta/b…", "PATH=~/bin:~/b…"],
    ["/home/marta…", "~…"],
    ["/.snapshots/3/snapshot/home/marta/x", "/.snapshots/3/snapshot/home/~/x"],
    ["/run/media/marta/STICK/home/marta/x", "/run/media/~/STICK/home/~/x"],
    ["/var/home/marta", "/var/home/~"],
];

test("what is said holds no home folder", () => {
    assert.equal(desk.homeless("open /home/marta/.config/x: denied, /home/marta", "/home/marta"), "open ~/.config/x: denied, ~");
    assert.equal(desk.homeless("a/b", ""), "a/b");
    assert.equal(desk.homeless("/run/media/marta/disk/a: denied", "/home/marta"), "/run/media/~/disk/a: denied");
    for (const [said, clean] of paths)
        assert.equal(desk.homeless(said, "/home/marta"), clean);
});

test("the button hands its context over on stdin", () => {
    const script = JSON.parse(source("AskButton.qml").match(/readonly property string script: (".*")$/m)[1]);
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), "ask-"));
    fs.writeFileSync(path.join(dir, "oni-helper"), "#!/bin/sh\necho \"$*\"; cat\n", { mode: 0o755 });
    const out = execFileSync("sh", ["-c", script], { env: { PATH: dir + ":/usr/bin:/bin", RYOKU_ASK: '{"where":"Bar"}' } });
    fs.rmSync(dir, { recursive: true });
    assert.equal(String(out), 'ask settings\n{"where":"Bar"}');
});

test("the key's bubble gets the button's place too, as a press does", () => {
    const body = (file, scope) => vm.runInNewContext(`(${source(file).match(/^    function context\(\) \{[^]*?^    \}/m)[0]})`, scope);
    const button = { hub: { pageId: "bar" }, width: 36.4, height: 36, mapToItem: () => ({ x: 1191.6, y: 11 }) };
    const press = body("AskButton.qml", { button, Desk: desk, Registry: { page: () => ({ title: "Bar" }) }, Quickshell: { screens: [] }, I18n: { tr }, Math });
    assert.deepEqual(plain(press().button), { x: 1192, y: 11, w: 36, h: 36 });
    assert.equal(press().where, "Bar");
    assert.deepEqual(JSON.parse(body("AskDesk.qml", { desk: { hub: { askContext: press } }, JSON })()), plain(press()));
    assert.match(source("../../Hub.qml"), /function askContext\(\) \{ return askButton\.context\(\); \}/);
});

test("a helper from before Ask existed says what to do, not its own usage", () => {
    const old = 'oni-helper: Usage: oni-helper serve | toggle | open | summon | dismiss | settings | status\n';
    assert.equal(desk.unopened(old, tr), "Open Ryoni once to update Oni Helper.");
    assert.equal(desk.unopened(" Oni Helper is not running\n", tr), "Oni Helper is not running");
    assert.match(source("AskButton.qml"), /text: Desk\.unopened\(err, I18n\.tr\)/);
});

test("a setting or page is found by the name a model read, whatever its case", () => {
    assert.ok(desk.called(" dim the Keyboard light", ["Dim the keyboard light"]));
    assert.ok(!desk.called("", [""]));
    assert.ok(!desk.called("Dim", ["Dim the keyboard light"]));
});

test("the search offers to ask with the typed words, and a sentence goes there by itself", () => {
    const pick = source("../SearchResults.qml").match(/^    function pickCursor\(\) \{[^]*?^    \}/m)[0];
    const search = (query, results, askThere) => {
        const root = { query, results, hits: results.concat([{ kind: "ask", display: "Ask Settings" }]), cursor: 0, hub: { askThere } };
        vm.runInNewContext(`(${pick})()`, { root });
        return root;
    };
    const chosen = (query, results) => {
        const root = search(query, results, true);
        return root.hits[root.cursor].display;
    };
    const gaps = { display: "Between windows", kw: "gaps in, inner gaps", desc: "", crumb: "Windows › Gaps" };
    const apps = { display: "Installed apps", isPage: true, groupKey: "apps", kw: "", desc: "" };
    assert.equal(chosen("gaps", [apps, gaps]), "Installed apps");
    assert.equal(chosen("inner gaps windows", [gaps]), "Between windows");
    assert.equal(chosen("why is everything so tiny", [apps, gaps]), "Ask Settings");
    assert.equal(chosen("settings", [apps]), "Installed apps");
    // a setting's name is not a wish: found by a synonym, typed without its accents, with a comma
    const size = { display: "Pointer size", kw: "cursor", desc: "" }, sleep = { display: "Écran éteint après, sur batterie", kw: "", desc: "" };
    assert.equal(chosen("mouse cursor size", [size]), "Pointer size");
    assert.equal(chosen("show battery percentage", [size]), "Pointer size");
    assert.equal(chosen("ecran eteint apres sur batterie", [sleep]), sleep.display);
    assert.equal(chosen("écran, éteint après sur batterie", [sleep]), sleep.display);
    assert.equal(chosen("pourquoi tout est-il si petit ?", [sleep]), "Ask Settings");
    assert.equal(chosen("xyzzy", []), "Ask Settings");

    // who has no Oni Helper gets the best hit on Enter, or nothing, and the arrows stop above Ask
    const body = name => source("../SearchResults.qml").match(new RegExp(`^    function ${name}\\([^]*?^    \\}`, "m"))[0];
    const keys = (askThere, query, results, steps = 0) => {
        const root = search(query, results, askThere);
        let opened = "nothing";
        root.lines = [];
        root.chosen = entry => opened = entry.display;
        for (let i = 0; i < steps; i++)
            vm.runInNewContext(`(${body("move")})(1)`, { root, Math });
        vm.runInNewContext(`(${body("activate")})()`, { root });
        return opened;
    };
    assert.equal(keys(false, "why is everything so tiny", [apps, gaps]), "Installed apps");
    assert.equal(keys(false, "why is everything so tiny", [apps, gaps], 5), "Between windows");
    assert.equal(keys(false, "xyzzy", []), "nothing");
    assert.equal(keys(false, "xyzzy", [], 2), "nothing");
    assert.equal(keys(true, "xyzzy", []), "Ask Settings");
    assert.equal(keys(true, "gaps", [apps, gaps], 5), "Ask Settings");

    const button = { context: () => ({ where: "Home", question: "" }), script: "", hub: {} };
    let sent;
    const open = source("AskButton.qml").match(/^    function open\(question\) \{[^]*?^    \}/m)[0];
    vm.runInNewContext(`(${open})("make it bigger")`, { button, JSON, Object, Changes: { run: (argv, done, more) => sent = JSON.parse(more.env.RYOKU_ASK) } });
    assert.deepEqual(plain(sent), { where: "Home", question: "make it bigger" });
});
