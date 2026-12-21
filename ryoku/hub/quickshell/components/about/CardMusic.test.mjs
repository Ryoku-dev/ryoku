import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const runner = "/usr/lib/qt6/bin/qmltestrunner";
const local = path => fileURLToPath(new URL(path, import.meta.url));

test("sound is opt-in, tied to the displayed edition and never starts from a late reply", {
    skip: !existsSync(runner) && "needs Qt 6 Quick Test"
}, t => {
    const dir = mkdtempSync(join(tmpdir(), "ryoku-music-"));
    t.after(() => rmSync(dir, { recursive: true, force: true, maxRetries: 3 }));
    const cards = join(dir, "components/about");
    mkdirSync(cards, { recursive: true });
    copyFileSync(local("CardMusic.qml"), join(cards, "CardMusic.qml"));
    function singletons(module, definitions) {
        const path = join(dir, module);
        mkdirSync(path, { recursive: true });
        const names = Object.keys(definitions);
        writeFileSync(join(path, "qmldir"), names.map(n => "singleton " + n + " " + n + ".qml\n").join(""));
        for (const name of names)
            writeFileSync(join(path, name + ".qml"), "pragma Singleton\nimport QtQuick\nQtObject { " + definitions[name] + " }\n");
    }
    singletons("Ryoku/Ui/Singletons", { I18n: "function tr(s) { return s; }" });
    singletons("Singletons", {
        Badge: "property var live: null",
        Changes: `
            property var args: []
            property var reply
            property var track
            property int starts: 0
            function run(command, done, options) { args = command; reply = done; }
            function resolve(file) { reply(true, JSON.stringify({ source: file })); }
        `
    });
    // Keep the real controls and async request path, without opening an audio device.
    writeFileSync(join(cards, "CardMusicPlayer.qml"), `
import QtQuick
import "../../Singletons"
QtObject {
    property url source
    property bool failed: false
    property bool ended: false
    property bool playing: false
    property int position: 0
    function play() { Changes.track = this; Changes.starts++; playing = true; ended = false; }
    function pause() { playing = false; }
    function stop() { playing = false; }
}
`);
    const file = join(dir, "tst_music.qml");
    writeFileSync(file, `
import QtQuick
import QtTest
import "Singletons"
import "components/about"
Item {
    width: 240
    height: 120
    CardMusic {
        id: button
        cacheRoot: "/tmp/card #1"
        activeView: true
    }
    Window { id: other; transientParent: null; width: 48; height: 48 }
    TestCase {
        name: "CardMusic"
        when: windowShown
        readonly property var edition: ({ id: "0011223344556677", sceneOriginal: true, musicRev: "abcdef000012", printRev: "ffeeddccbbaa" })
        readonly property string wave: button.cacheRoot + "/ryoku/team/card-audio-" + button.entry?.id + "-" + button.entry?.musicRev + ".wav"
        function test_binder() {
            tryCompare(button, "focused", true);
            for (const change of [{ sceneOriginal: false }, { id: "../file" }, { musicRev: "BAD" }]) {
                button.entry = Object.assign({}, edition, change);
                verify(!button.visible);
                button.toggleAudio();
                compare(Changes.args.length, 0);
            }
            button.entry = edition;
            verify(button.visible);
            button.replay();
            compare(Changes.args.length, 0);
            button.click();
            compare(Changes.args.join(" "), "ryoku-hub cards music 0011223344556677 abcdef000012");
            verify(button.busy);
            button.scenePaused = true;
            button.scenePaused = false;
            Changes.resolve(wave);
            compare(Changes.starts, 0);
            button.click();
            const late = Changes.reply;
            button.entry = Object.assign({}, edition, { musicRev: "00aabbccddee" });
            button.click();
            late(true, JSON.stringify({ source: wave }));
            compare(Changes.starts, 0);
            Changes.resolve("https://example.invalid/wrong.wav");
            verify(button.failed);
            button.click();
            Changes.resolve("/tmp/some-other-clip.wav");
            verify(button.failed);
            button.click();
            Changes.resolve(wave);
            compare(Changes.starts, 1);
            compare(decodeURIComponent(Changes.track.source.toString()), "file://" + wave);
            button.scenePaused = true;
            verify(!Changes.track.playing);
            button.scenePaused = false;
            verify(Changes.track.playing);
            button.click();
            verify(!Changes.track.playing);
            Changes.track.position = 1200;
            button.replay();
            compare(Changes.track.position, 0);
            verify(!Changes.track.playing);
            button.click();
            verify(Changes.track.playing);
            Changes.track.ended = true;
            verify(!button.listening);
            button.click();
            verify(button.listening);
            other.show();
            other.requestActivate();
            tryCompare(button, "focused", false);
            verify(!button.listening && button.visible);
            other.hide();
            button.Window.window.requestActivate();
            tryCompare(button, "focused", true);
            verify(!button.listening);
            button.activeView = false;
            verify(!button.listening && !button.visible);
            button.activeView = true;
            button.click();
            button.activeView = false;
            Changes.resolve(wave);
            verify(!button.listening);
        }
        function test_owner() {
            button.owner = true;
            button.entry = null;
            Badge.live = { id: "012345abcdef", dir: "/tmp/a #b" };
            button.activeView = true;
            compare(Changes.args.join(" "), "ryoku-hub studio music get 012345abcdef");
            Changes.resolve("/tmp/another/music.opus");
            verify(!button.visible);
            button.activeView = false;
            button.activeView = true;
            Changes.resolve("/tmp/a #b/music.opus");
            verify(button.visible && !button.listening);
            button.click();
            compare(decodeURIComponent(Changes.track.source.toString()), "file:///tmp/a #b/music.opus");
            verify(button.listening);
            Badge.live = null;
            verify(!button.visible && !button.listening);
        }
    }
}
`);
    const result = spawnSync(runner, ["-input", file, "-import", dir,
        "-import", local("../../../../../docs/lithic/library/qml")], {
        encoding: "utf8", timeout: 20000,
        env: { ...process.env, QT_QPA_PLATFORM: "offscreen", QT_QUICK_BACKEND: "software" }
    });
    assert.equal(result.status, 0, result.stdout + result.stderr);
});
