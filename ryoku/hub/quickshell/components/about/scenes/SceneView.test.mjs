import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { copyFileSync, existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { homedir, tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import vm from "node:vm";

const scenes = new URL(".", import.meta.url);
const kit = {};
for (const world of ["Pond", "Garden", "City", "Cosmos", "Diorama"]) {
    const code = readFileSync(new URL(world + ".js", scenes), "utf8").replace(/^\.import .+$/gm, "");
    const context = world === "Diorama" ? kit : {};
    vm.runInNewContext(code, context);
    kit[world] = context;
}

test("the same scene builds the same bounded instance lists on both desktops", () => {
    for (const preset of ["pond", "garden", "city", "cosmos"]) {
        for (const night of [true, false]) {
            const batches = kit.draw(preset, night);
            assert.deepEqual(batches, kit.draw(preset, night));
            const pieces = Object.values(batches).flat();
            assert.ok(pieces.length > 100 && pieces.length < 2500);
            for (const piece of pieces) {
                assert.ok(piece.every((v, i) => i === 6 ? /^#[a-f0-9]{6}$/i.test(v) : Number.isFinite(v)));
                assert.ok(piece.slice(3,6).every(size => size > 0));
            }
        }
    }
});

test("cloud decoding preserves all bytes and rejects malformed and excessive points", () => {
    const cloud = data => kit.draw("cloud", false, data).lights;
    const encoded = Buffer.from([0,128,255,0,31,234]).toString("base64");
    const [point] = cloud(encoded);
    assert.equal(point[0], -127.5*1.76);
    assert.equal(point[1], .88);
    assert.equal(point[2], 127.5*1.76);
    assert.equal(point[6], "#001fea");
    assert.equal(cloud(encoded.repeat(4096)).length, 4096);
    for (const malformed of [encoded.repeat(4097), encoded + "=", "AAAAAAAA*", "AAAAAA??", 42])
        assert.equal(cloud(malformed).length, 0);
});

test("Moonfang looks in both directions, blinks, breathes and loops independently", () => {
    const dragon = {};
    vm.runInNewContext(readFileSync(new URL("Dragon.js", scenes), "utf8"), dragon);
    const rest = dragon.pose(0), end = dragon.pose(2 * Math.PI);
    for (const key of ["yaw", "nod", "roll", "gape", "lid", "rise", "gaze"])
        assert.ok(Math.abs(rest[key] - end[key]) < 1e-6, key + " must loop");
    assert.ok(dragon.pose(3.71).lid < .06 && rest.lid > .99);
    const left = dragon.pose(1.65), right = dragon.pose(4.8);
    assert.ok(left.yaw > 12 && right.yaw < -12 && left.gaze > .9 && right.gaze < -.9);
    assert.ok(right.gape > left.gape + 5);
    assert.ok(Math.abs(left.rise - rest.rise) > 1);
});

test("Moonfang builds complete bounded joint meshes for both renderers", () => {
    const parts = {};
    for (const name of ["DragonMesh", "Dragon", "DragonBody", "DragonIsland"]) {
        const module = {};
        vm.runInNewContext(readFileSync(new URL(name + ".js", scenes), "utf8").replace(/^\.pragma library/m, ""), module);
        Object.assign(parts, module);
    }
    let count = 0;
    for (const name of ["island", "body", "skull", "jaw", "iris", "pupil", "flame"]) {
        const { triangles } = parts.part(name, parts[name]);
        assert.ok(triangles.length > 0);
        count += triangles.length;
        for (const [a,b,c,color] of triangles) {
            assert.match(color, /^#[0-9a-f]{6}$/i);
            for (const vertex of [a,b,c])
                assert.ok(vertex.length === 3 && vertex.every(n => Math.abs(n) <= 200));
        }
    }
    assert.ok(count < 16000);
});

const runner = "/usr/lib/qt6/bin/qmltestrunner";
const available = existsSync(runner) && existsSync("/usr/bin/xvfb-run")
    && existsSync("/usr/lib/qt6/qml/QtQuick3D/qmldir");
test("the garden catches branch drags and every 3D preset renders after a live switch", {
    skip: available ? false : "requires Qt 6 Quick Test and Xvfb"
}, t => {
    const temp = mkdtempSync(join(tmpdir(), "ryoku-grove-"));
    t.after(() => rmSync(temp, { recursive: true, force: true }));
    const testFile = join(temp, "tst_scene.qml");
    writeFileSync(testFile, `
import QtQuick
import QtTest
import "${scenes.href.slice(0,-1)}" as Scenes

Item {
    property bool software: false
    property var result: null
    width: 630; height: 880
    // Like Hub Home, start with room to scroll in both directions.
    Flickable {
        id: page
        anchors.fill: parent
        contentHeight: height + 400
        contentY: 200
        boundsBehavior: Flickable.StopAtBounds
        Scenes.SceneView {
            id: card
            y: 200
            width: page.width; height: page.height
            interactive: true
            time: .35
            onMeshEdited: points => { result = points; }
            settings: ({ preset: "garden", wind: .4, amount: .75 })
        }
    }
    TestCase {
        name: "RyokuScene"
        when: windowShown
        function test_illustrations() {
            card.interactive = true;
            card.playing = true;
            for (const preset of ["dragon", "tidepool", "dragon"]) {
                card.time = 0;
                card.settings = { preset, night:true, amount:.8 };
                tryCompare(card, "ready", true);
                compare(card.fallback, false);
                waitForRendering(card);
                const start = grabImage(card);
                card.time = 1.25;
                tryVerify(() => !start.equals(grabImage(card)), 2000, preset + " needs idle motion");
                mouseClick(card, 300, 420);
                if (preset === "dragon") {
                    compare(card.ripple, 0);
                    mouseWheel(card, 315, 430, 0, 120);
                    compare(card.pinch, 1);
                    // Wheel scrolling belongs to the page. Restore its crop
                    // before comparing two renders of the same camera pose.
                    tryCompare(page, "moving", false);
                    page.contentY = 200;
                    waitForRendering(card);
                    const pose = JSON.stringify(card.scene.pose);
                    const front = grabImage(card);
                    card.turn(180, 0);
                    compare(card.pan, 180);
                    tryVerify(() => !front.equals(grabImage(card)), 2000, "back of dragon");
                    card.turn(180, 0);
                    compare(card.pan, 0);
                    tryVerify(() => front.equals(grabImage(card)), 2000, "full revolution");
                    compare(JSON.stringify(card.scene.pose), pose);
                } else {
                    tryVerify(() => card.ripple > .1);
                }
                mouseDrag(card, 300, 420, 80, 40);
                verify(card.pan < 0 && card.lift > 0);
                card.reducedMotion = true;
                compare(card.ripple, 0);
                compare(card.seconds, 0);
                card.reducedMotion = false;
            }
        }
        function test_camera() {
            tryCompare(card, "ready", true);
            compare(card.fallback, software);
            if (software) {
                for (const preset of card.worlds) {
                    card.settings = { preset, night:true, cloud:"gICA////" };
                    tryCompare(card, "ready", true);
                }
                card.settings = { preset:"../../other" };
                compare(card.preset, "pond");
                return;
            }
            card.settings = { preset: "pond" };
            waitForRendering(card);
            mouseDrag(card, 315, 320, 0, 160);
            verify(card.lift > 14, "a long downward drag tilts the camera");
            compare(page.contentY, 200, "the card keeps the drag");
            verify(!page.moving);
            card.settings = { preset: "garden", wind: .4, amount: .75 };
            waitForPolish(card);
            mousePress(card, 187, 347);
            verify(card.grabbed >= 0);
            mouseMove(card, 234, 335);
            verify(card.bend < 0);
            mouseRelease(card, 234, 335);
            tryVerify(() => card.ripple > 0);
            verify(card.releaseBend < 0);
            compare(card.bend, 0);
            mouseDrag(card, 340, 100, 86, 28);
            verify(card.pan < 0 && card.lift > 0);
            card.time = -1;
            card.playing = true;
            card.replay();
            card.tap(.5,.65);
            tryVerify(() => card.opening > 0 && card.opening < .99);
            card.playing = false;
            const held = [card.opening, card.ripple, card.seconds];
            wait(130);
            compare([card.opening, card.ripple, card.seconds], held);
            card.playing = true;
            tryVerify(() => card.opening < held[0] && card.ripple < held[1]);
            card.time = .35;
            card.reducedMotion = true;
            compare(card.seconds, 0);
            compare(card.opening, 0);
            card.settings = { preset: "mesh", amount: .85 };
            compare(card.pan, 0);
            compare(card.lift, 0);
            waitForRendering(card);
            mouseDrag(card, 95, 123, 53, 46);
            compare(page.contentY, 200, "the mesh keeps the drag");
            verify(result !== null);
            verify(result[0].x > .2 && result[0].toX > .44);
            compare(result[2].color, "#16ded2");
            compare(card.pan, 0);
            card.settings = { preset:"mesh", mesh:result };
            card.reducedMotion = false;
            card.time = 3;
            fuzzyCompare(card.mesh.projected[0].x, result[0].toX, .001);
            card.time = 6;
            fuzzyCompare(card.mesh.projected[0].x, result[0].x, .001);
            for (const preset of ["pond", "aurora", "city", "cosmos", "garden"]) {
                card.settings = { preset, amount: .8, night: true };
                tryCompare(card, "ready", true);
                waitForRendering(card);
                const snap = grabImage(page);
                verify(snap.red(280,310) > 1);
                if (preset === "pond") {
                    mouseClick(card, 219, 640);
                    verify(card.ground.x < 0 && card.ground.y > 0);
                }
            }
            card.settings = { preset:"cloud", cloud:"gICA////" };
            waitForRendering(card);
            const cloud = grabImage(page);
            verify(cloud.green(315,440)>120);
            card.time = 1.5;
            for (const preset of card.worlds) {
                card.settings = { preset, wind:-1, amount:.8, cloud:"gICA////" };
                waitForRendering(card);
                const west = grabImage(page);
                card.settings = Object.assign({},card.settings,{wind:1});
                waitForRendering(card);
                verify(!west.equals(grabImage(page)), "wind must affect " + preset);
            }
            card.interactive = false;
            mouseDrag(card, 315, 320, 0, 160);
            verify(page.contentY < 200, "a passive card still lets Home scroll");
        }
    }
}
`);
    for (const backend of ["", "software"]) {
        if (backend)
            writeFileSync(testFile, readFileSync(testFile, "utf8").replace("software: false", "software: true"));
        const result = spawnSync("/usr/bin/xvfb-run", ["-a", runner, "-input", testFile], {
            encoding: "utf8", timeout: 60000,
            env: { ...process.env, QT_QPA_PLATFORM: "xcb", QT_SCALE_FACTOR: "1", QT_QUICK_BACKEND: backend, LIBGL_ALWAYS_SOFTWARE: "1" }
        });
        assert.equal(result.status, 0, [result.stderr, result.stdout].join("\n"));
    }
});

// Quickshell provides the real Hub singletons. Keep the test window on a
// private X server, with a disposable profile and no connection to a session.
const imports = join(homedir(), ".local/lib/qt6/qml");
const shell = available && existsSync("/usr/bin/qs") && existsSync(join(imports, "Lithic/qmldir"))
    && existsSync(join(imports, "Ryoku/Ui/Singletons/qmldir"));
test("binder opens prints and worlds, pausing the lens, camera and ripple together", {
    skip: shell ? false : "requires Quickshell and local Ryoku QML modules"
}, t => {
    const temp = mkdtempSync(join(tmpdir(), "ryoku-card-clock-"));
    t.after(() => rmSync(temp, { recursive: true, force: true }));
    copyFileSync(new URL("../../../studio/templates/pond.png", scenes), join(temp, "0011223344556677.png"));
    const source = join(temp, "shell.qml");
    writeFileSync(source, `
//@ pragma ShellId ryoku-card-clock-test
import QtQuick
import Quickshell
import "${new URL("..", scenes).href.slice(0,-1)}" as About

ShellRoot {
    FloatingWindow {
        visible: true
        implicitWidth: 630
        implicitHeight: 880
        About.TradingCard {
            id: card
            sceneFocused: true
            scenePaused: true
            live: !scenePaused
            wearsLive: false
            cardsStoreRoot: Quickshell.env("HOME")
            traded: ({
                id:"0011223344556677", printRev:"abcde0123456", name:"Test", epithet:"", hero:{},
                hw:{ threads:4, ramGb:8, refresh:60, width:1920 },
                scene:{ preset:"print", mood:"signal", amount:.6, reveal:"turn", sticker:{ enabled:true, back:true } }
            })
        }
        Timer {
            interval: 200
            running: true
            repeat: true
            property int step: 0
            function find(item, key) {
                if (item[key] !== undefined) return item;
                for (const child of item.children) {
                    const match = find(child,key);
                    if (match) return match;
                }
                return null;
            }
            onTriggered: {
                const lens = find(card, "moodIndex");
                const view = find(card, "opening");
                const frame = [lens.seconds, lens.scale, view?.opening, view?.ripple];
                console.log("CLOCK", JSON.stringify(frame));
                switch (step++) {
                case 0: card.scenePaused = false; break;
                case 1: card.scenePaused = true; break;
                case 2: card.scenePaused = false; break;
                case 3:
                    card.traded = Object.assign({}, card.traded, {printRev:"abcde0123457",
                        scene:Object.assign({},card.traded.scene,{preset:"pond"})});
                    break;
                case 4: view.tap(.5,.68); break;
                case 5: card.scenePaused = true; break;
                case 6: card.scenePaused = false; break;
                case 7: card.replayScene(); break;
                case 8: Qt.quit(); break;
                }
            }
        }
    }
}
`);
    const result = spawnSync("/usr/bin/xvfb-run", ["-a", "/usr/bin/qs", "-p", source], {
        encoding: "utf8", timeout: 20000,
        env: { ...process.env, HOME: temp, XDG_DATA_HOME: join(temp, "data"), XDG_CONFIG_HOME: join(temp, "config"),
            QML_IMPORT_PATH: imports, QML2_IMPORT_PATH: imports, QT_QPA_PLATFORM: "xcb", QT_QUICK_BACKEND: "",
            WAYLAND_DISPLAY: "", LIBGL_ALWAYS_SOFTWARE: "1" }
    });
    const log = result.stderr + result.stdout;
    const frames = [...log.matchAll(/CLOCK (\[[^\n]+?\])/g)].map(m => JSON.parse(m[1]));
    assert.equal(frames.length, 9, log);
    assert.ok(frames[0][1] < 1 && frames[1][1] > frames[0][1], "the print opens through its live lens");
    assert.deepEqual(frames[2], frames[1]);
    assert.ok(frames[3][0] > frames[2][0]);
    assert.ok(frames[5][2] > 0 && frames[5][3] > 0);
    assert.deepEqual(frames[6], frames[5]);
    assert.ok(frames[7][0] > frames[6][0] && frames[7][2] < frames[6][2] && frames[7][3] < frames[6][3]);
    assert.ok(frames[8][2] > frames[7][2], "replay restarts the entrance");
});

test("the cinematic rain loop closes and a static ASCII print still follows the pointer", {
    skip: available ? false : "requires Qt 6 Quick Test and Xvfb"
}, t => {
    const temp = mkdtempSync(join(tmpdir(), "ryoku-scene-lens-"));
    t.after(() => rmSync(temp, { recursive: true, force: true }));
    const file = join(temp, "tst_lens.qml");
    writeFileSync(file, `
import QtQuick
import QtTest
import "${new URL("..", scenes).href.slice(0,-1)}" as About
Item {
    id: stage
    width: 630; height: 880
    Rectangle { id: background; anchors.fill: parent; color: "#505469" }
    About.SceneLens {
        id: lens
        anchors.fill: parent
        input: background
        settings: ({mood:"noir", amount:1})
        tilt: Qt.vector2d(0, 0)
        seconds: 0
    }
    TestCase {
        name: "StudioLens"
        when: windowShown
        function test_cinema() {
            for (const mood of ["noir", "ember"]) {
                lens.settings = {mood, amount:1};
                lens.seconds = 0;
                waitForRendering(stage);
                const start = grabImage(stage);
                lens.seconds = 1;
                waitForRendering(stage);
                verify(!start.equals(grabImage(stage)), mood + " moves");
                lens.seconds = 6;
                waitForRendering(stage);
                const end = grabImage(stage);
                let worst = 0;
                for (let x = 0; x < 630; x += 3)
                    for (let y = 0; y < 880; y += 7)
                        worst = Math.max(worst, Math.abs(start.red(x, y) - end.red(x, y)));
                verify(worst <= 1, mood + " jumps by " + worst + " at the loop boundary");
            }
        }
        function test_print() {
            lens.settings = {filter:"ascii"};
            lens.printed = true;
            lens.tilt = Qt.vector2d(-.5, 0);
            waitForRendering(stage);
            const left = grabImage(stage);
            lens.tilt = Qt.vector2d(.5, 0);
            waitForRendering(stage);
            const right = grabImage(stage);
            verify(left.green(158,440) > right.green(158,440));
            verify(left.green(472,440) < right.green(472,440));
        }
    }
}
`);
    const result = spawnSync("/usr/bin/xvfb-run", ["-a", runner, "-input", file], {
        encoding: "utf8", timeout: 30000,
        env: { ...process.env, QT_QPA_PLATFORM: "xcb", QT_SCALE_FACTOR: "1", QT_QUICK_BACKEND: "", LIBGL_ALWAYS_SOFTWARE: "1" }
    });
    assert.equal(result.status, 0, result.stderr + result.stdout);
});
