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

// both cuts: one word of its own, and the last word of two
test("a Stand's name of joined emoji is cut between them", { skip }, t => {
    const crew = "👍🏽".repeat(25);
    assert.deepEqual(inQt(t, "../../registry/stand.js", "standName", [crew, "hi " + crew]), ["👍🏽".repeat(20), "👍🏽".repeat(20)]);
});

test("the badge's four code points are cut between whole letters", { skip }, t => {
    // the field's own line, so the joiner it drops before cutting is the one it really drops
    const line = readFileSync(new URL("../panels/CardWords.qml", import.meta.url), "utf8").match(/const head = (.*?);/)[1];
    const temp = mkdtempSync(join(tmpdir(), "ryoku-badge-"));
    t.after(() => rmSync(temp, { recursive: true, force: true }));
    writeFileSync(join(temp, "badge.js"), `.import "${new URL("Lettering.js", import.meta.url).href}" as Lettering
function kanji(text) { return ${line}; }`);
    const rare = "\u{2a08b}", family = "\u{1f469}\u200d\u{1f469}\u200d\u{1f467}";
    const england = "\u{1f3f4}\u{e0067}\u{e0062}\u{e0065}\u{e006e}\u{e0067}\u{e007f}";
    assert.deepEqual(inQt(t, `file://${temp}/badge.js`, "kanji",
        ["力🇪🇸🇫🇷", "🔥".repeat(5), rare.repeat(5), "abc" + "e\u0301", family, "🇪", "力力力🇪🇸", england]),
        ["力🇪🇸", "🔥".repeat(4), rare.repeat(4), "abc", "👩👩👧", "🇪", "力力力", ""]);
});

test("a half emoji typed into a word field is dropped", { skip }, t => {
    // the field's own line, cut out of CardWords.qml like the badge one
    const line = readFileSync(new URL("../panels/CardWords.qml", import.meta.url), "utf8").match(/field\.text\.replace\((\/.+\/g), ""\)/)[1];
    const temp = mkdtempSync(join(tmpdir(), "ryoku-surrogate-"));
    t.after(() => rmSync(temp, { recursive: true, force: true }));
    writeFileSync(join(temp, "clean.js"), `function clean(text) { return text.replace(${line}, ""); }`);
    assert.deepEqual(inQt(t, `file://${temp}/clean.js`, "clean",
        ["ab\ud83d", "\ud83dab", "a🔥"]),
        ["ab", "ab", "a🔥"]);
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

// The drawer needs Quickshell, so its own lines are taken from the files and run in Qt around a stand-in.
test("the desktop's apps page has a search of its own", { skip }, t => {
    const shell = path => readFileSync(new URL(`../../../../shell/quickshell/${path}`, import.meta.url), "utf8");
    const drawer = shell("stage/modules/ii/editMode/EditModeDrawer.qml");
    const shown = drawer.match(/id: searchRow[^]*?visible: (.*)/)[1];
    const leaving = drawer.match(/^    property bool wasOnDesktopApps[^]*?^    onPageChanged: \{[^]*?^    \}/m)[0];
    const keys = shell("shell/modules/stage/StageSelection.qml").match(/if \(control && event\.key === Qt\.Key_F\) (\{[^]*?^        \})/m)[1];
    const temp = mkdtempSync(join(tmpdir(), "ryoku-drawer-"));
    t.after(() => rmSync(temp, { recursive: true, force: true }));
    writeFileSync(join(temp, "ask.qml"), `import QtQuick
Item {
    id: root
    QtObject { id: states; property string editDrawerSection: "widgets"; property string editDrawerPage: ""; property bool editDrawerOpen: false; signal editSearchFocusRequested() }
    readonly property string page: states.editDrawerPage
    property string query: ""
    readonly property bool searchable: true
    readonly property bool searching: query !== ""
    readonly property bool atRoot: page === "" || searching
    readonly property bool shown: ${shown}
    function clearSearch() { query = ""; }
${leaving}
    function ctrlF(event) ${keys.replaceAll("GlobalStates", "states")}
    function from(section, page) { states.editDrawerSection = section; states.editDrawerPage = page; ctrlF({}); return states.editDrawerSection + ":" + states.editDrawerPage; }
    function visit(page) { states.editDrawerPage = page; return shown; }
    Timer { interval: 1; running: true; onTriggered: {
        Qt.callLater(Qt.quit);
        const said = [visit(""), visit("desktopApps"), visit("desktopIcons")];
        visit("desktopApps"); query = "musica"; said.push(shown); visit(""); said.push(query);
        query = "meteo"; visit("category:x"); said.push(query);
        said.push(from("widgets", "desktopApps"), from("widgets", ""), from("widgets", "desktopIcons"), from("dock", "appearance"));
        console.log("ANSWER " + JSON.stringify(said).replace(/ /g, "_"));
    } }
}`);
    const env = { PATH: "/usr/bin", HOME: temp, XDG_RUNTIME_DIR: temp, QT_QPA_PLATFORM: "offscreen", QT_FORCE_STDERR_LOGGING: "1", LANG: "C.UTF-8" };
    const ran = spawnSync(qml, [join(temp, "ask.qml")], { env, encoding: "utf8", timeout: 20000 });
    assert.deepEqual(JSON.parse(ran.stderr.match(/ANSWER (\S+)/)?.[1] ?? "null"),
        [true, true, false, true, "", "meteo", "widgets:desktopApps", "widgets:", "widgets:", "widgets:"], ran.stderr);
});

// The fold line is asked in Qt the same way: cut from the file, run around a
// stand-in shaped like the drawer, where the card is only the list's headerItem.
test("a search on a short apps page folds the destination card away", { skip }, t => {
    const drawer = readFileSync(new URL("../../../../shell/quickshell/stage/modules/ii/editMode/EditModeDrawer.qml", import.meta.url), "utf8");
    const folded = drawer.match(/^ {12}readonly property bool cardFolded:[\s\S]*?< 180/m)[0];
    // a missing header line here means the match is null and the test fails
    const header = drawer.match(/implicitHeight: destinationCard\.height \+ Tokens\.s3\s*\n\s*height: appsPage\.cardFolded \? 0 : implicitHeight\s*\n\s*visible: !appsPage\.cardFolded/)[0]
        .replace("Tokens.", "tokens."); // an id cannot begin with a capital
    const temp = mkdtempSync(join(tmpdir(), "ryoku-drawer-"));
    t.after(() => rmSync(temp, { recursive: true, force: true }));
    writeFileSync(join(temp, "ask.qml"), `import QtQuick
Item {
    Item {
        id: appsPage
        QtObject { id: root; property bool searching: false }
        QtObject { id: tokens; property int s3: 13 }
        property int pageHeight: 75
        height: pageHeight
        width: 320
        ListView {
            id: desktopAppList
            anchors.fill: parent
            model: 40
            delegate: Item { width: 200; height: 40 }
            header: Item {
                width: desktopAppList.width
${header}
                Item { id: destinationCard; height: 180 }
            }
        }
${folded}
        Timer { interval: 1; running: true; onTriggered: {
            Qt.callLater(Qt.quit);
            const card = desktopAppList.headerItem;
            const said = [appsPage.cardFolded, card.height, card.visible];
            root.searching = true; said.push(appsPage.cardFolded, card.height, card.visible);
            appsPage.pageHeight = 400; said.push(appsPage.cardFolded, card.height, card.visible);
            console.log("ANSWER " + JSON.stringify(said));
        } }
    }
}`);
    const env = { PATH: "/usr/bin", HOME: temp, XDG_RUNTIME_DIR: temp, QT_QPA_PLATFORM: "offscreen", QT_FORCE_STDERR_LOGGING: "1", LANG: "C.UTF-8" };
    const ran = spawnSync(qml, [join(temp, "ask.qml")], { env, encoding: "utf8", timeout: 20000 });
    assert.deepEqual(JSON.parse(ran.stderr.match(/ANSWER (\S+)/)?.[1] ?? "null"),
        [false, 193, true, true, 0, false, false, 193, true], ran.stderr);
});
