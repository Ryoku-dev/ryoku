import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import vm from "node:vm";

const runner = "/usr/lib/qt6/bin/qmltestrunner";
const local = path => fileURLToPath(new URL(path, import.meta.url));

test("Home offers and accepts only a PNG for a video card", () => {
    const home = readFileSync(local("../Home.qml"), "utf8");
    const menu = home.slice(home.indexOf("id: shareFormMenu"), home.indexOf("onTriggered: index =>", home.indexOf("id: shareFormMenu")));
    const ask = home.match(/^    function shareCard\([^]*?^    \}/m)[0];
    const calls = [];
    const context = {root: {videoCard: true}, I18n: {tr: s => s}, homeShare: {take: (...args) => calls.push(args)}};
    const items = vm.runInNewContext(menu.split("items: ")[1], context);
    assert.equal(items.length, 1);
    assert.equal(items[0].format, "png");
    const share = vm.runInNewContext("(" + ask + ")", context);
    context.root.videoLoading = true;
    share("png");
    context.root.videoLoading = false;
    share("gif");
    share("png");
    assert.deepEqual(calls, [["copy", true]]);
});

test("only the selected, verified edition plays on request and the modal owns playback", {
    skip: (!existsSync(runner) || !existsSync("/usr/lib/qt6/qml/QtMultimedia") || !existsSync("/usr/bin/ffmpeg"))
        && "needs Qt 6 Quick Test, Qt Multimedia and ffmpeg"
}, t => {
    const dir = mkdtempSync(join(tmpdir(), "ryoku-video-"));
    t.after(() => rmSync(dir, { recursive: true, force: true, maxRetries: 3 }));
    const cards = join(dir, "components/about");
    mkdirSync(cards, { recursive: true });
    for (const file of ["CardVideo.qml", "CardVideoPlayer.qml"])
        copyFileSync(local(file), join(cards, file));

    const cache = join(dir, "card #1");
    const project = join(dir, "owner #2");
    mkdirSync(join(cache, "ryoku/team"), {recursive: true});
    mkdirSync(join(project, "video"), {recursive: true});
    const sample = join(cache, "ryoku/team/card-video-0011223344556677-abcdef000012.mp4");
    function fixture(output, size, sound) {
        const audio = sound ? ["-f", "lavfi", "-i", "anullsrc"] : [];
        const result = spawnSync("ffmpeg", ["-v", "error", "-f", "lavfi", "-i", "testsrc2=size=" + size + ":rate=24",
            ...audio, "-t", "4", "-c:v", "mpeg4", "-c:a", "aac", output], {encoding: "utf8"});
        assert.equal(result.status, 0, result.stderr);
    }
    fixture(sample, "160x90", true);
    fixture(join(project, "video/video.mp4"), "90x160", false);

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
        Badge: "property var live: null; property var video: null",
        Changes: `
            property var args: []
            property int timeout: 0
            property var reply
            function run(command, done, options) { args = command; timeout = options.timeout; reply = done; }
            function resolve(file, revision) { reply(true, JSON.stringify({source: file, revision: revision})); }
        `
    });
    const file = join(dir, "tst_video.qml");
    writeFileSync(file, `
import QtQuick
import QtTest
import "Singletons"
import "components/about"
Item {
    width: 480
    height: 340
    CardVideo {
        id: button
        cacheRoot: ${JSON.stringify(cache)}
        activeView: true
    }
    Window { id: other; transientParent: null; width: 48; height: 48 }
    TestCase {
        name: "CardVideo"
        when: windowShown
        readonly property var edition: ({ id: "0011223344556677", sceneOriginal: true, videoRev: "abcdef000012" })
        readonly property string file: ${JSON.stringify(sample)}
        function modal() { return findChild(button, "cardVideoDialog"); }
        function control(name) { return findChild(modal().contentItem, "cardVideo" + name); }
        function closed() { tryVerify(() => !modal()); }
        function test_software() {
            tryCompare(button, "focused", true);
            button.entry = edition;
            button.click();
            verify(modal().failed && !control("Player").active);
            compare(Changes.args.length, 0);
            control("Close").click();
            closed();
        }
        function test_binder() {
            tryCompare(button, "focused", true);
            for (const change of [{sceneOriginal: false}, {id: "../file"}, {videoRev: "BAD"}]) {
                button.entry = Object.assign({}, edition, change);
                verify(!button.visible);
            }
            button.entry = edition;
            verify(button.visible);
            compare(Changes.args.length, 0);
            button.click();
            compare(Changes.args.join(" "), "ryoku-hub cards video 0011223344556677 abcdef000012");
            compare(Changes.timeout, 180000);
            verify(!!modal() && modal().waiting);
            const late = Changes.reply;
            button.entry = Object.assign({}, edition, {videoRev: "00aabbccddee"});
            closed();
            button.entry = edition;
            button.click();
            late(true, JSON.stringify({source: file}));
            verify(!control("Player").active);
            for (const bad of ["https://example.invalid/wrong.mp4", "/tmp/wrong.mp4", file + "?data"]) {
                Changes.resolve(bad);
                verify(modal().failed && !control("Player").active);
                control("Play").click();
            }
            Changes.resolve(file);
            tryCompare(modal(), "waiting", false);
            verify(!modal().failed);
            const movie = control("Player").item;
            tryVerify(() => movie.playing && movie.position > 0);
            tryVerify(() => movie.contentRect.width > 0);
            verify(Math.abs(movie.contentRect.width / movie.contentRect.height - 16 / 9) < 0.02);
            verify(movie.contentRect.height <= movie.height && movie.contentRect.width <= movie.width);
            const close = control("Close");
            tryCompare(modal(), "opened", true);
            // Check for an actual decoded frame. Qt's software scene graph can
            // advance position and play audio without drawing any video.
            tryVerify(() => {
                const image = grabImage(button.Window.contentItem);
                const point = movie.mapToItem(null, movie.width * 0.8, movie.height * 0.6);
                return image.red(point.x, point.y) > 160 || image.blue(point.x, point.y) > 160;
            });
            verify(close.mapToItem(null, close.width, close.height).y <= button.Window.window.height);
            verify(close.mapToItem(null, close.width, close.height).x <= button.Window.window.width);
            control("Play").click();
            tryCompare(movie, "playing", false);
            verify(control("Sound").visible);
            control("Sound").click();
            verify(movie.muted);
            const slider = control("Seek");
            verify(slider.width > 0 && slider.enabled);
            slider.forceActiveFocus();
            keyClick(Qt.Key_Right);
            tryVerify(() => movie.position > 150);
            mouseDrag(slider, slider.width * 0.3, slider.height / 2, slider.width * 0.45, 0);
            tryVerify(() => movie.position > 2500 && movie.position < 3400);
            movie.position = movie.duration - 200;
            control("Play").click();
            tryCompare(movie, "ended", true);
            control("Play").click();
            tryCompare(movie, "playing", true);
            verify(movie.position < 1000);
            close.click();
            verify(!movie.playing);
            closed();
            button.click();
            keyClick(Qt.Key_Escape);
            closed();
            Changes.resolve(file);
            verify(!modal());
            button.click();
            button.activeView = false;
            closed();
            Changes.resolve(file);
            verify(!button.visible && !modal());
        }
        function test_owner() {
            button.owner = true;
            button.entry = null;
            Badge.live = { id: "012345abcdef", dir: ${JSON.stringify(project)} };
            Badge.video = { revision: "012345abcdef012345abcdef" };
            button.activeView = true;
            verify(button.visible);
            button.click();
            compare(Changes.args.join(" "), "ryoku-hub studio video get 012345abcdef");
            const path = Badge.live.dir + "/video/video.mp4";
            Changes.resolve(path, "000000000000000000000000");
            verify(modal().failed && !control("Player").active);
            control("Play").click();
            Changes.resolve(path, Badge.video.revision);
            tryCompare(modal(), "waiting", false);
            verify(!modal().failed);
            tryVerify(() => control("Player").item.playing);
            tryCompare(modal(), "opened", true);
            verify(!control("Sound").visible);
            const movie = control("Player").item;
            tryVerify(() => movie.contentRect.width > 0);
            verify(Math.abs(movie.contentRect.width / movie.contentRect.height - 9 / 16) < 0.02);
            verify(movie.contentRect.height <= movie.height && movie.contentRect.width <= movie.width);
            other.show();
            other.requestActivate();
            tryCompare(button, "focused", false);
            closed();
            other.hide();
            button.Window.window.requestActivate();
            tryCompare(button, "focused", true);
            verify(!modal() && button.visible);
            button.click();
            Badge.video = null;
            closed();
            Changes.resolve(path, "012345abcdef012345abcdef");
            verify(!button.visible && !modal());
        }
    }
}
`);
    const args = ["-input", file, "-import", dir, "-import", local("../../../../../docs/lithic/library/qml")];
    function check(command, flags, backend) {
        const result = spawnSync(command, flags, {
            encoding: "utf8", timeout: 30000,
            env: { ...process.env, ...backend, XDG_RUNTIME_DIR: dir,
                PIPEWIRE_REMOTE: "no-device", PULSE_SERVER: "unix:" + join(dir, "no-device") }
        });
        assert.equal(result.status, 0, result.stdout + result.stderr);
        assert.doesNotMatch(result.stdout + result.stderr, /(?:[Tt]ypeError|ReferenceError|Binding loop|Cannot assign)/);
    }
    check(runner, [...args, "CardVideo::test_software"], {QT_QPA_PLATFORM: "offscreen", QT_QUICK_BACKEND: "software"});
    if (!existsSync("/usr/bin/xvfb-run"))
        return t.diagnostic("Playback tests require Xvfb. Only the software fallback ran.");
    check("xvfb-run", ["-a", runner, ...args, "CardVideo::test_binder", "CardVideo::test_owner"],
        {QT_QPA_PLATFORM: "xcb", QT_QUICK_BACKEND: "", QSG_RHI_BACKEND: "opengl", LIBGL_ALWAYS_SOFTWARE: "1"});
});
