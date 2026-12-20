import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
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
    Scenes.SceneView {
        id: card
        anchors.fill: parent
        interactive: true
        time: .35
        onMeshEdited: points => { result = points; }
        settings: ({ preset: "garden", wind: .4, amount: .75 })
    }
    TestCase {
        name: "RyokuScene"
        when: windowShown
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
            card.replay();
            tryVerify(() => card.opening > 0);
            card.reducedMotion = true;
            compare(card.seconds, 0);
            compare(card.opening, 0);
            card.settings = { preset: "mesh", amount: .85 };
            compare(card.pan, 0);
            compare(card.lift, 0);
            waitForRendering(card);
            mouseDrag(card, 95, 123, 53, 46);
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
                const snap = grabImage(card);
                verify(snap.red(280,310) > 1);
                if (preset === "pond") {
                    mouseClick(card, 219, 640);
                    verify(card.ground.x < 0 && card.ground.y > 0);
                }
            }
            card.settings = { preset:"cloud", cloud:"gICA////" };
            waitForRendering(card);
            const cloud = grabImage(card);
            verify(cloud.green(315,440)>120);
        }
    }
}
`);
    for (const backend of ["", "software"]) {
        if (backend)
            writeFileSync(testFile, readFileSync(testFile, "utf8").replace("software: false", "software: true"));
        const result = spawnSync("/usr/bin/xvfb-run", ["-a", runner, "-input", testFile], {
            encoding: "utf8", timeout: 30000,
            env: { ...process.env, QT_QPA_PLATFORM: "xcb", QT_SCALE_FACTOR: "1", QT_QUICK_BACKEND: backend, LIBGL_ALWAYS_SOFTWARE: "1" }
        });
        assert.equal(result.status, 0, [result.stderr, result.stdout].join("\n"));
    }
});
