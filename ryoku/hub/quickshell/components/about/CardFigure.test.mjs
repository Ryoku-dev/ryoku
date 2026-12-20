import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const runner = "/usr/lib/qt6/bin/qmltestrunner";
const local = path => fileURLToPath(new URL(path, import.meta.url));

test("a ready card picture actually paints on the Qt software renderer", {
    skip: !existsSync(runner) && "needs Qt 6 Quick Test"
}, t => {
    const dir = mkdtempSync(join(tmpdir(), "ryoku-figure-"));
    t.after(() => rmSync(dir, { recursive: true, force: true }));
    const copy = path => {
        const name = join(dir, path);
        mkdirSync(dirname(name), { recursive: true });
        copyFileSync(local("../../" + path), name);
    };
    copy("components/about/CardFigure.qml");
    copy("art/caracalla.png");
    copy("shaders/plate.frag.qsb");
    copyFileSync(local("../../../../assets/ryodecors/david.png"), join(dir, "david.png"));
    copyFileSync(join(dir, "david.png"), join(dir, "0123456789abcdef.png"));
    // Keep the real figure and image loader. Supply local media and settings
    // without starting the desktop, reading a profile or invoking its inspector.
    function singletons(module, definitions) {
        const folder = join(dir, module);
        mkdirSync(folder, { recursive: true });
        const names = Object.keys(definitions);
        writeFileSync(join(folder, "qmldir"), names.map(n => "singleton " + n + " " + n + ".qml\n").join(""));
        for (const name of names)
            writeFileSync(join(folder, name + ".qml"), "pragma Singleton\nimport QtQuick\nQtObject { " + definitions[name] + " }\n");
    }
    singletons("Quickshell", { Quickshell: 'function env(name) { return ""; }' });
    singletons("Ryoku/Ui/Singletons", {
        ProfileStore: 'property var hero: ({}); function get(key, fallback) { return hero; }',
        Ryodecors: 'property string dir: "file://' + dir + '/"'
    });
    singletons("Singletons", {
        Ambient: "property bool on: false",
        Badge: "property var ownBadge: null",
        CardMedia: 'property string file: ""; property string poster: "' + dir + '/david.png"; property string digest: "1"; property string error: ""'
    });
    const file = join(dir, "tst_figure.qml");
    writeFileSync(file, `
import QtQuick
import QtTest
import Ryoku.Ui.Singletons
import "components/about"
Rectangle {
    id: stage
    width: 180; height: 240
    color: "black"
    CardFigure {
        id: figure
        anchors.fill: parent
        ink: "white"
        cardsStoreRoot: "${dir}"
        tradedId: "0123456789abcdef"
    }
    TestCase {
        when: windowShown
        name: "CardFigure"
        function test_visible_data() {
            return ["photo", "mono", "dither", "gallery", "default", "binder"].map(tag => ({ tag }));
        }
        function test_visible(data) {
            ProfileStore.hero = data.tag === "gallery" || data.tag === "default"
                ? { kind: data.tag, source: "david.png" } : { kind: "custom", style: data.tag };
            if (data.tag === "binder") {
                figure.override = { kind: "custom", file: figure.cardsStoreRoot + "/david.png" };
                compare(figure.customSource, "", "a card cannot point at arbitrary local files");
                figure.override = { kind: "custom", file: figure.cardsStoreRoot + "/" + figure.tradedId + ".png" };
            }
            tryCompare(figure, "ready", true);
            waitForRendering(stage, 200);
            const frame = grabImage(stage);
            let painted = 0;
            for (let x = 0; x < frame.width; x += 4)
                for (let y = 0; y < frame.height; y += 4)
                    if (frame.red(x, y) > 20) painted++;
            verify(painted > 60, data.tag + " painted only " + painted + " samples");
        }
    }
}
`);
    const result = spawnSync(runner, ["-input", file, "-import", dir,
        "-import", local("../../../../../docs/lithic/library/qml")], {
        encoding: "utf8", timeout: 20000,
        env: { ...process.env, QT_QPA_PLATFORM: "offscreen", QT_QUICK_BACKEND: "software", QT_SCALE_FACTOR: "1.5" }
    });
    assert.equal(result.status, 0, result.stdout + result.stderr);
});
