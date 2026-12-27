import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";

// The window runs these scripts in Qt's engine, not in node: there \p{…} never matches and
// Array.from cuts an emoji in two, without an error. So they are asked in Qt.
const qml = "/usr/lib/qt6/bin/qml";
const inQt = (t, script, call, values) => {
    const temp = mkdtempSync(join(tmpdir(), "ryoku-qt-engine-"));
    t.after(() => rmSync(temp, { recursive: true, force: true }));
    writeFileSync(join(temp, "ask.qml"), `import QtQuick
import "${new URL(script, import.meta.url).href}" as Script
Item { Timer { interval: 1; running: true; onTriggered: {
    Qt.callLater(Qt.quit);
    console.log("ANSWER " + escape(JSON.stringify(${JSON.stringify(values)}.map(v => Script.${call}(v)))));
} } }`);
    const env = { PATH: "/usr/bin", HOME: temp, XDG_RUNTIME_DIR: temp, QT_QPA_PLATFORM: "offscreen", QT_FORCE_STDERR_LOGGING: "1", LANG: "C.UTF-8" };
    const ran = spawnSync(qml, [join(temp, "ask.qml")], { env, encoding: "utf8", timeout: 20000 });
    const line = ran.stderr.match(/ANSWER (\S+)/);
    assert.ok(line, ran.stderr);
    return JSON.parse(unescape(line[1]));
};
const skip = !existsSync(qml) && "requires Qt's qml tool";

test("a letter on a path keeps its accent, and an emoji stays whole", { skip }, t => {
    const words = [["A\u0301", "e\u0302\u0323", "x"], ["🔥", "👍🏽", "👩🏿‍💻", "❤️"], ["हि", "न्", "दी"], ["ที่", "นี่"], ["é", "ñ"], ["\u05e9\u05c1", "\u0628\u064e"]];
    assert.deepEqual(inQt(t, "Lettering.js", "clusters", words.map(w => w.join(""))), words);
});

test("a flag on a path stays one flag", { skip }, t => {
    const words = [["🇪🇸", "🇫🇷", "x"], ["🏴󠁧󠁢󠁥󠁮󠁧󠁿", "🇯🇵", "🇪"], ["a", "🇪", "b", "🇸"], ["🏳️‍🌈", "🇩🇪"]];
    assert.deepEqual(inQt(t, "Lettering.js", "clusters", words.map(w => w.join(""))), words);
});

test("a long word in a Stand's name is not cut inside an emoji", { skip }, t => {
    const fires = "🔥".repeat(20);
    assert.deepEqual(inQt(t, "../../registry/stand.js", "standName", ["a" + fires, "hi " + fires + "a"]), [fires, fires]);
});

test("the font menu offers installed fonts, and only names a design may keep", { skip }, t => {
    const good = ["Inter", "Noto Sans CJK JP", "Baloo 2", "IBM Plex Sans", "Font Awesome 6 Free", "源ノ角ゴシック", "나눔고딕", "Señor", "Шрифт", "D'Hanis (Bold)", "A&B_c+d.e-f"];
    const bad = ["", "a/b", "a\"b", "a,b", "a:b", "x".repeat(65), "a\nb", "😀"];
    assert.deepEqual(inQt(t, "Studio.js", "fontName", [...good, ...bad]), [...good.map(() => true), ...bad.map(() => false)]);
});

test("the font menu asks that check", () => {
    const menu = readFileSync(new URL("../panels/WordsControls.qml", import.meta.url), "utf8");
    assert.match(menu, /Qt\.fontFamilies\(\)\.filter\(Studio\.fontName\)/);
});

test("every letter the menu lets through is one the Hub lets a design save", () => {
    const pattern = readFileSync(new URL("Studio.js", import.meta.url), "utf8").match(/return (\/\^\[0-9A-Za-z.*\$\/)\.test/)[1];
    const menu = new RegExp(pattern.slice(1, -1)), hub = /^[\p{L}\p{N} ._+&'()-]{0,64}$/u;
    for (let c = 0; c < 0x10000; c++)
        if (menu.test(String.fromCharCode(c)))
            assert.ok(hub.test(String.fromCharCode(c)), c.toString(16));
});

test("a search typed without accents finds a name that has them", { skip }, t => {
    const names = ["Música", "Météo", "Việt", "Ångström", "メガ", "Files"];
    assert.deepEqual(inQt(t, "../../../../shell/quickshell/stage/modules/common/functions/fuzzysort.js", "remove_accents", names),
        ["Musica", "Meteo", "Viet", "Angstrom", "メガ", "Files"]);
});

// The two lists of apps look for a part of a name. Their own lines are asked, taken from the files.
test("Edit Desktop's lists of apps find a name with accents too", { skip }, t => {
    const stage = path => new URL(`../../../../shell/quickshell/stage/modules/${path}`, import.meta.url);
    const drawer = readFileSync(stage("ii/editMode/EditModeDrawer.qml"), "utf8");
    const fuzzy = readFileSync(stage("common/functions/Fuzzy.qml"), "utf8");
    const own = (source, name) => source.match(new RegExp(`^    function ${name}\\([^]*?^    \\}`, "m"))[0];
    const temp = mkdtempSync(join(tmpdir(), "ryoku-drawer-"));
    t.after(() => rmSync(temp, { recursive: true, force: true }));
    writeFileSync(join(temp, "lists.js"), `.import "${stage("common/functions/fuzzysort.js").href}" as FuzzySort
const root = {};
${own(fuzzy, "plain")}
const Fuzzy = { plain };
${own(drawer, "withNeedle")}
const apps = [{ name: "Música", id: "a.player", genericName: "" }, { name: "Sky", id: "b.sky", genericName: "Météo" }, { name: "Files", id: "c.files" }];
function find(needle) { root.needle = needle; return withNeedle(apps).map(app => app.name).join(); }`);
    const asked = { musica: "Música", "música": "Música", meteo: "Sky", "b.sky": "Sky", nothing: "", "": "Música,Sky,Files" };
    assert.deepEqual(inQt(t, `file://${temp}/lists.js`, "find", Object.keys(asked)), Object.values(asked));
    for (const list of ["homeAppsItems", "desktopAppsItems"])
        assert.match(drawer.match(new RegExp(`property var ${list}: \\{[^]*?^    \\}`, "m"))[0], /return root\.withNeedle\(mapped\);/, list);
});
