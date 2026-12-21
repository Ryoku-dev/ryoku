import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";
import vm from "node:vm";

const source = fs.readFileSync(new URL("CardShare.qml", import.meta.url), "utf8");

test("Home only offers PNG and GIF, with no path to a silent upload", () => {
    const home = fs.readFileSync(new URL("../Home.qml", import.meta.url), "utf8");
    const ask = home.match(/^    function shareCard\([^]*?^    \}/m)[0];
    const menu = home.slice(home.indexOf("id: shareFormMenu"), home.indexOf("id: homeShare"));
    assert.deepEqual([...menu.matchAll(/label: I18n.tr\("([^"]+)"\)/g)].map(m => m[1]), ["Share PNG", "Share GIF"]);
    const calls = [];
    const share = vm.runInNewContext("(" + ask + ")", {root: {}, homeShare: {take: (...args) => calls.push(args)}});
    share("png", true);
    share("gif");
    share("file");
    assert.deepEqual(calls, [["copy", true], ["copy", false]]);
});

test("Studio only uploads when each advanced hosting request is confirmed", () => {
    const panel = fs.readFileSync(new URL("ShareImages.qml", import.meta.url), "utf8");
    const send = panel.match(/^    function send\([^]*?^    \}/m)[0];
    const calls = [];
    let accept;
    const root = { exporter: { take(...args) { calls.push(args); }, hub: { confirm(options, done) {
        assert.match(options.text, /30 days/);
        assert.match(options.text, /team badge or an Ember/);
        accept = done;
    } } } };
    const run = vm.runInNewContext("(" + send + ")", {root, I18n: {tr:s=>s}});
    run("copy", true, false, true);
    assert.equal(calls.length, 0);
    accept();
    run("save", false, false, true);
    assert.equal(calls.length, 1);
    accept();
    run("copy", true, false, false);
    run("save", false, false, false);
    assert.deepEqual(calls, [["copy", true, false, true], ["save", false, false, true], ["copy", true, false], ["save", false, false]]);
});

const studio = vm.createContext({});
vm.runInContext(fs.readFileSync(new URL("../../studio/editor/Studio.js", import.meta.url), "utf8").replace(/^\.pragma library/m, ""), studio);

function fixture() {
    const calls = [];
    const results = [];
    const saved = [];
    const captured = [];
    const failures = [];
    const timer = { stop() {}, restart() {} };
    const loader = {
        active: false,
        item: {
            designWidth: 630, designHeight: 880, animates: false,
            grabToImage(done) {
                done({ saveToFile(path) { saved.push(path); return true; } });
                return true;
            }
        }
    };
    let job = "";
    const root = {
        error: "", message: "", detail: "", output: "", renderPath: "", framesDir: "", movingDelay: 100,
        scratch: "/private",
        captured: path => captured.push(path),
        captureFailed: reason => failures.push(reason),
        get job() { return job; },
        set job(value) {
            job = value;
            // Home consumes the result from onJobChanged, before the next line runs.
            if (!value)
                results.push({ error: root.error, message: root.message, active: loader.active });
        }
    };
    const context = vm.createContext({
        root, stillLoader: loader, ready: timer, settle: timer, depthReady: timer, Studio: studio,
        I18n: { tr: text => text }, Quickshell: { env: () => "/private" },
        Paths: { picturesDir: "/pictures" }, Qt: { size() {}, vector2d: (x,y) => ({x,y}), rect: (x, y, w, h) => ({x, y, w, h}), formatDateTime: () => "stamp" },
        SysInfo: { loaded: true, sysUser: "user" }, CardCode: { code: {} },
        Changes: {
            run(argv, done, options) { calls.push({ argv: [...argv], done, options }); },
            missingText: name => "missing " + name
        }
    });
    for (const match of source.matchAll(/^    function (\w+)\([^]*?^    \}/gm)) {
        vm.runInContext(match[0], context);
        root[match[1]] = context[match[1]];
    }
    function start(kind) {
        root.take(kind, true);
        root.draw(kind);
        assert.deepEqual(calls.at(-1).argv, ["mktemp", "--suffix=.png", "/private/ryoku-card-XXXXXXXX"]);
    }
    const tick = source.match(/id: settle[^]*?onTriggered: \{([^]*?)\n        \}\n    \}/)[1];
    const captureFrame = vm.runInContext("(function () {" + tick + "})", context);
    return { calls, root, loader, results, saved, captured, failures, start, captureFrame };
}

test("failed copy reports its error before Home reads the result and removes the private render", () => {
    const f = fixture();
    f.start("copy");
    f.calls[0].done(true, "/private/first.png\n");
    assert.deepEqual(f.calls[1].argv, ["ryoku-hub", "profile", "card", "/private/first.png", "--copy"]);
    f.calls[1].done(false, "", "wl-copy: unavailable", 1);
    assert.match(f.results[0].error, /clipboard/);
    assert.equal(f.results[0].active, false);
    assert.deepEqual(f.calls[2].argv, ["rm", "-f", "--", "/private/first.png"]);
    f.root.retry();
    assert.equal(f.root.job, "copy");
    assert.equal(f.root.still, true);
    assert.equal(f.root.error, "");
});

test("concurrent save and sync own distinct stills and only the uploader retains its file", () => {
    const save = fixture();
    const sync = fixture();
    save.start("save");
    sync.start("sync");
    save.calls[0].done(true, "/private/save.png");
    sync.calls[0].done(true, "/private/sync.png");
    assert.deepEqual(save.saved, ["/private/save.png"]);
    assert.deepEqual(sync.captured, ["/private/sync.png"]);
    assert.equal(sync.calls.length, 1);
    assert.deepEqual(save.calls[1].argv, ["ryoku-hub", "profile", "card", "/private/save.png", "/pictures/ryoku-card-user-stamp.png"]);
    save.calls[1].done(true, "", "", 0);
    assert.match(save.results[0].message, /Saved to/);
    assert.deepEqual(save.calls[2].argv, ["rm", "-f", "--", "/private/save.png"]);
});

test("a failed still never reaches the clipboard or online service", () => {
    const f = fixture();
    f.loader.item.grabToImage = () => false;
    f.start("sync");
    f.calls[0].done(true, "/private/partial.png");
    assert.deepEqual(f.calls[1].argv, ["rm", "-f", "--", "/private/partial.png"]);
    assert.equal(f.failures.length, 1);
    assert.equal(f.captured.length, 0);
    assert.equal(f.results[0].error, f.failures[0]);
});

test("moving copies report a timeout and remove their frame directory", () => {
    const f = fixture();
    f.root.take("copy", false);
    f.root.framesDir = "/private/frames";
    f.root.finishMoving();
    assert.equal(f.calls[0].options.timeout, 120000);
    f.calls[0].done(false, "", "timeout", -1);
    assert.match(f.results[0].error, /too long/);
    assert.deepEqual(f.calls[1].argv, ["rm", "-rf", "--", "/private/frames"]);
});

test("only an explicit sticker export captures the sticker, never a sync", () => {
    const f = fixture();
    let grabs = 0;
    f.loader.item.stickerItem = {
        width: 123, height: 166,
        grabToImage(done) {
            grabs++;
            done({ saveToFile() { return true; } });
            return true;
        }
    };
    f.root.take("copy", true, true);
    f.root.draw("copy");
    f.calls[0].done(true, "/private/sticker.png");
    assert.equal(grabs, 1);
    assert.deepEqual(f.calls[1].argv, ["ryoku-hub", "profile", "card", "/private/sticker.png", "--copy"]);
    f.calls[1].done(true, "", "", 0);
    f.root.take("sync", true, true);
    f.root.draw("sync");
    f.calls.at(-1).done(true, "/private/sync.png");
    assert.equal(grabs, 1);
    assert.deepEqual(f.captured, ["/private/sync.png"]);
});

function sceneFixture(layers) {
    const f = fixture();
    const card = f.loader.item;
    Object.assign(card, {
        captureReady: true, worldShown: true, sceneSettings: { preset: "pond" },
        sticker: { enabled: true, back: true }, code: { levels: [[0, 2]] },
        publicArtwork: { grabToImage: card.grabToImage }
    });
    f.root.live = f.root.host = { loop: 1.92, doc: { layers, assets: { "bird.webp": { frames: 48 } } } };
    return f;
}

const edition = { levels: Array.from({length: 3}, () => Array(138).fill(1)), edition: "0123456789abcdef01234567" };

function beginLinked(f, job, still) {
    const card = f.loader.item;
    const original = card.code;
    Object.defineProperty(card, "code", { get: () => card.exportCode || original });
    Object.assign(card, {stampX: .965, stampY: .975, animates: true});
    f.root.take(job, still, false, true);
    f.root.draw(job);
    assert.deepEqual(f.calls[0].argv, ["ryoku-hub", "profile", "code", "--edition", "[[0,2]]"]);
    f.calls[0].done(true, JSON.stringify(edition), "", 0);
    assert.deepEqual(original.levels, [[0,2]]);
    assert.equal(JSON.stringify(card.code.levels), JSON.stringify(edition.levels));
    f.root.draw(job);
    f.calls[1].done(true, "/private/linked.png");
    assert.deepEqual(card.sticker, {enabled:true, back:true});
}

test("linked PNG embeds the exact sticker and public art before sending the private print", () => {
    const f = sceneFixture([]);
    beginLinked(f, "copy", true);
    f.calls[2].done(true, "/private/art");
    const embed = f.calls[3];
    assert.equal(embed.argv[3], "--scene");
    assert.deepEqual(JSON.parse(embed.argv[4]).sticker, { enabled:true, back:true });
    assert.deepEqual(embed.argv.slice(5), [JSON.stringify(edition.levels), "/private/art/still.png", "/private/linked.png", "/private/linked.png"]);
    embed.done(true, "", "", 0);
    const send = f.calls.at(-1);
    assert.deepEqual(send.argv, ["ryoku-hub", "profile", "card", "--linked", "/private/linked.png", "--copy"]);
    send.done(true, "", "", 0);
    assert.equal(f.root.job, "");
    assert.match(f.root.message, /PNG/);
    assert.deepEqual(f.calls.at(-1).argv, ["rm", "-f", "--", "/private/linked.png"]);
    assert.deepEqual(f.loader.item.code.levels, [[0,2]]);
});

test("linked GIF captures a playable loop, then a separate full card animation for chat", () => {
    const f = sceneFixture([{ plane: "art0", kind: "image", src: "bird.webp" }]);
    Object.assign(f.root, {sampleCount:48, movingFrames:24, movingSeconds:2.4});
    beginLinked(f, "save", false);
    f.calls[2].done(true, "/private/art");
    for (let i=0; i<48; ++i) f.captureFrame();
    const embed = f.calls[3];
    assert.equal(embed.argv[3], "--scene");
    assert.equal(JSON.parse(embed.argv[4]).loopMs, 1920);
    assert.equal(embed.argv[5], JSON.stringify(edition.levels));
    assert.deepEqual(embed.argv.slice(-3), ["/private/art", "/private/linked.png", "/private/linked.png"]);
    embed.done(true, "", "", 0);
    assert.equal(f.root.sceneCapture, null);
    assert.deepEqual(f.calls[4].argv, ["rm", "-rf", "--", "/private/art"]);
    f.root.sampleCount = 24;
    f.calls[5].done(true, "/private/gif");
    assert.equal(f.root.host.time, 0);
    for (let i=0; i<24; ++i) f.captureFrame();
    const send = f.calls[6];
    assert.deepEqual(send.argv, ["ryoku-hub", "profile", "card", "--linked", "/private/linked.png",
        "--frames", "/private/gif", "--delay", "100", "--name", "ryoku-card-user", "/pictures/ryoku-card-user-stamp.gif"]);
    send.done(false, "", "scene upload requires an active plan", 1);
    assert.match(f.root.error, /team badge or Ember/);
    assert.equal(f.root.host.time, 0);
    assert.deepEqual(f.calls.at(-2).argv, ["rm", "-rf", "--", "/private/gif"]);
    assert.deepEqual(f.calls.at(-1).argv, ["rm", "-f", "--", "/private/linked.png"]);
    assert.equal(f.root.message, "");
});

test("a bare diorama GIF and PNG use one private scene each and keep the sticker on the original back", () => {
    for (const still of [false, true]) {
        const f = sceneFixture([]);
        f.loader.item.publicArtwork = null;
        f.root.host = null;
        Object.assign(f.root, {sampleCount:24, movingFrames:24, movingSeconds:2.4});
        beginLinked(f, "copy", still);
        const embed = f.calls[2];
        assert.equal(JSON.parse(embed.argv[4]).sticker.back, true);
        assert.deepEqual(embed.argv.slice(-3), ["-", "/private/linked.png", "/private/linked.png"]);
        embed.done(true, "", "", 0);
        if (!still) {
            f.calls.at(-1).done(true, "/private/gif");
            for (let i=0; i<24; ++i) f.captureFrame();
        }
        const send = f.calls.at(-1);
        assert.deepEqual(send.argv.slice(3,5), ["--linked", "/private/linked.png"]);
        assert.equal(send.argv.includes("--frames"), !still);
        assert.equal(send.argv.at(-1), "--copy");
        send.done(true, "", "", 0);
        assert.match(f.root.message, still ? /PNG/ : /GIF/);
        assert.equal(f.loader.item.sticker.back, true);
    }
});

test("only an explicit front code moves the sticker during linked playback", () => {
    const f = sceneFixture([]);
    f.loader.item.publicArtwork = null;
    f.root.frontCode = true;
    beginLinked(f, "copy", true);
    assert.deepEqual(JSON.parse(f.calls[2].argv[4]).sticker, { enabled:true, back:false, hidden:false, x:.965, y:.975 });
});

test("linked failures stop before sharing and the next offline job stays offline", () => {
    const f = sceneFixture([]);
    f.loader.item.publicArtwork = null;
    beginLinked(f, "copy", true);
    f.calls[2].done(false, "", "scene limit", 1);
    assert.match(f.root.error, /12/);
    assert.match(f.root.refusal("copy", "scene upload failed"), /connection/);
    assert.ok(f.calls.every(c => !c.argv.includes("--linked")));
    f.root.retry();
    assert.equal(f.root.job, "");
    f.root.take("copy", true, false, true);
    f.root.draw("copy");
    assert.equal(f.calls.at(-1).argv[3], "--edition");
    f.calls.at(-1).done(true, "{}", "", 0);
    assert.ok(f.root.error);
    f.start("copy");
    f.calls.at(-1).done(true, "/private/plain.png");
    assert.equal(f.calls.at(-1).argv.at(-1), "--copy");
    assert.equal(f.calls.at(-1).argv[5], "[[0,2]]");
    for (const job of ["sync", "portable", "copyFile"]) {
        const other = sceneFixture([]);
        other.root.take(job, true, false, true);
        other.root.draw(job);
        assert.equal(other.calls[0].argv[0], "mktemp");
        assert.equal(other.root.linked, false);
    }
});

test("interactive Copy sends the original PNG and skips hidden motion, emblems and custom faces", () => {
    const f = sceneFixture([
        { plane: "art0", kind: "image", visible: false, src: "bird.webp" },
        { plane: "emblem", kind: "qml" }
    ]);
    f.loader.item.publicArtwork = null;
    f.start("copy");
    f.calls[0].done(true, "/private/card.png");
    const cmd = f.calls[1].argv;
    assert.deepEqual(cmd.slice(0, 4), ["ryoku-hub", "profile", "card", "--signed-scene"]);
    assert.deepEqual(JSON.parse(cmd[4]), { preset: "pond", sticker: { enabled: true, back: true } });
    assert.deepEqual(cmd.slice(5), ["[[0,2]]", "-", "/private/card.png", "--copy"]);
    f.calls[1].done(true, "", "", 0);
    assert.match(f.root.message, /PNG.*attachment/i);
});

test("only the signed print can request its project's music", () => {
    for (const dir of ["/private/0123abcdef45", "/private/untrusted", ""]) {
        const f = sceneFixture([]);
        f.root.live.project = { dir };
        f.loader.item.publicArtwork = null;
        f.start("copy");
        f.calls[0].done(true, "/private/out.png");
        const cmd = f.calls[1].argv;
        assert.deepEqual(cmd.slice(9), dir.endsWith("abcdef45") ? ["--music-project", "0123abcdef45"] : []);
        assert.ok(!cmd[4].includes("private"));
    }
    const linked = sceneFixture([]);
    linked.root.live.project = { dir: "/private/0123abcdef45" };
    beginLinked(linked, "copy", true);
    assert.ok(!linked.calls.at(-1).argv.includes("--music-project"));
});

test("signed GIF stages a private scene, adds its sticker to the frames and never uploads", () => {
    const f = sceneFixture([]);
    f.root.live.project = { dir: "/private/0123abcdef45" };
    const card = f.loader.item;
    card.sticker.hidden = true;
    card.publicArtwork = null;
    Object.assign(f.root, {sampleCount:24, movingFrames:24, movingSeconds:2.4, forceMoving:true});
    f.root.take("copy", false);
    f.root.draw("copy");
    assert.ok(f.root.signedImage);
    assert.match(source, /omitExportSticker: root.signsImage\(drawnCard\)/);
    f.calls[0].done(true, "/private/gif.png");
    const embed = f.calls[1];
    assert.equal(embed.argv[3], "--signed-scene");
    assert.deepEqual(JSON.parse(embed.argv[4]).sticker, {enabled:true, back:true, hidden:true});
    assert.deepEqual(embed.argv.slice(-5), ["-", "/private/gif.png", "/private/gif.png", "--music-project", "0123abcdef45"]);
    embed.done(true, "", "", 0);
    f.calls.at(-1).done(true, "/private/gif");
    for (let i=0; i<24; ++i) f.captureFrame();
    const send = f.calls.at(-1);
    assert.deepEqual(send.argv, ["ryoku-hub", "profile", "card", "--signed-frames", "/private/gif.png",
        "--frames", "/private/gif", "--delay", "100", "--name", "ryoku-card-user", "--copy"]);
    send.done(true, "", "", 0);
    assert.equal(f.root.job, "");
    assert.match(f.root.message, /GIF.*attachment/i);
    assert.deepEqual(f.calls.at(-2).argv, ["rm", "-rf", "--", "/private/gif"]);
    assert.deepEqual(f.calls.at(-1).argv, ["rm", "-f", "--", "/private/gif.png"]);
    assert.ok(f.calls.every(c => !c.argv.includes("--linked")));
});

test("a custom GIF signs the visible artwork loop before rendering chat frames locally", () => {
    const f = sceneFixture([{ plane: "art0", kind: "image", src: "bird.webp" }]);
    Object.assign(f.root, {sampleCount:48, movingFrames:24, movingSeconds:2.4});
    f.root.take("save", false);
    f.root.draw("save");
    f.calls[0].done(true, "/private/stage.png");
    f.calls[1].done(true, "/private/art");
    for (let i=0; i<48; ++i) f.captureFrame();
    const embed = f.calls[2];
    assert.equal(embed.argv[3], "--signed-scene");
    assert.equal(JSON.parse(embed.argv[4]).loopMs, 1920);
    assert.deepEqual(embed.argv.slice(-3), ["/private/art", "/private/stage.png", "/private/stage.png"]);
    embed.done(true, "", "", 0);
    assert.equal(f.root.sceneCapture, null);
    assert.deepEqual(f.calls[3].argv, ["rm", "-rf", "--", "/private/art"]);
    f.root.sampleCount = 24;
    f.calls[4].done(true, "/private/frames");
    for (let i=0; i<24; ++i) f.captureFrame();
    const send = f.calls[5];
    assert.deepEqual(send.argv.slice(3,7), ["--signed-frames", "/private/stage.png", "--frames", "/private/frames"]);
    assert.equal(send.argv.at(-1), "/pictures/ryoku-card-user-stamp.gif");
    send.done(true, "", "", 0);
    assert.equal(f.root.host.time, 0);
    assert.ok(f.calls.every(c => !c.argv.includes("--linked")));
});

test("a custom local face with a sticker shares only its signed raster print", () => {
    const f = sceneFixture([{ plane:"art0", kind:"image", src:"bird.webp" }]);
    Object.assign(f.loader.item, {
        ownFace: true, worldShown: false,
        publicArtwork: null, publicComposite: null,
        liveDesign: { face:"file:///private/LocalFace.qml" }
    });
    f.start("copy");
    f.calls[0].done(true, "/private/stage.png");
    const cmd = f.calls[1].argv;
    assert.equal(cmd[3], "--signed-scene");
    assert.deepEqual(JSON.parse(cmd[4]), { preset:"print", sticker:{ enabled:true, back:true } });
    assert.deepEqual(cmd.slice(-3), ["-", "/private/stage.png", "--copy"]);
    assert.ok(!cmd.join(" ").includes("LocalFace.qml"));
    assert.deepEqual(f.saved, ["/private/stage.png"]);
});

test("a failed signature stops GIF export without a still, linked upload or unsigned fallback", () => {
    const f = sceneFixture([]);
    f.loader.item.publicArtwork = null;
    f.root.take("save", false);
    f.root.draw("save");
    f.calls[0].done(true, "/private/card.png");
    assert.equal(f.calls[1].argv[3], "--signed-scene");
    f.calls[1].done(false, "", "could not sign", 1);
    assert.ok(f.root.error);
    assert.equal(f.root.message, "");
    assert.equal(f.root.job, "");
    assert.deepEqual(f.calls[2].argv, ["rm", "-f", "--", "/private/card.png"]);
    assert.equal(f.calls.length, 3);
});

test("signed prints and legacy front and archive output keep separate paths", () => {
    for (const option of [{}, {frontCode:true}, {output:"/private/backup.ryokucard"}]) {
        const f = sceneFixture([]);
        Object.assign(f.root, option);
        Object.assign(f.loader.item, {publicArtwork:null, worldShown:false, sceneSettings:{}});
        f.start("save");
        f.calls[0].done(true, "/private/card.png");
        const cmd = f.calls[1].argv;
        assert.equal(cmd[3], Object.keys(option).length ? "--scene" : "--signed-scene");
        assert.equal(JSON.parse(cmd[4]).preset, "print");
    }
});

test("copying a playable file sends the scene as a file even when the preview animates", () => {
    const f = sceneFixture([]);
    f.loader.item.publicArtwork = null;
    f.loader.item.animates = true;
    f.root.take("copyFile", false);
    assert.equal(f.root.still, true);
    f.root.draw("copyFile");
    f.calls[0].done(true, "/private/scene.png");
    const cmd = f.calls[1].argv;
    assert.equal(cmd[3], "--scene");
    assert.equal(JSON.parse(cmd[4]).preset, "pond");
    assert.equal(cmd.at(-1), "--copy-file");
    f.calls[1].done(false, "", "wl-copy failed", 1);
    assert.match(f.root.error, /clipboard/);
    f.root.retry();
    assert.equal(f.root.job, "copyFile");
    assert.equal(f.root.still, true);
});

test("a playable export cannot quietly fall back to sharing a plain picture", () => {
    for (const job of ["copyFile", "portable"]) {
        const f = fixture();
        f.root.take(job, true);
        f.root.draw(job);
        assert.equal(f.calls.length, 0);
        assert.match(f.root.error, /Free canvas/);
        assert.equal(f.root.job, "");
    }
});

test("portable visible movement samples a single loop of the art and cleans up private files", () => {
    const f = sceneFixture([{ plane: "art0", kind: "image", src: "bird.webp" }]);
    f.root.sampleCount = 48;
    f.start("portable");
    f.calls[0].done(true, "/private/card.png");
    assert.deepEqual(f.calls[1].argv.slice(0, 2), ["mktemp", "-d"]);
    f.calls[1].done(true, "/private/art");
    for (let i = 0; i < 48; ++i) {
        assert.equal(Math.floor(f.root.host.time * 1000 / 40), i);
        f.captureFrame();
    }
    assert.equal(f.saved.length, 50);
    assert.equal(f.saved[1], "/private/art/still.png");
    assert.equal(f.saved[49], "/private/art/frame-047.png");
    const cmd = f.calls[2].argv;
    assert.deepEqual(cmd.slice(0, 4), ["ryoku-hub", "profile", "card", "--scene"]);
    assert.equal(JSON.parse(cmd[4]).loopMs, 1920);
    assert.deepEqual(cmd.slice(6), ["/private/art", "/private/card.png", "/pictures/ryoku-card-user-stamp.ryokucard"]);
    f.calls[2].done(true, "", "", 0);
    assert.equal(f.root.host.time, 0);
    assert.equal(f.root.sceneCapture, null);
    assert.deepEqual(f.calls[3].argv, ["rm", "-rf", "--", "/private/art"]);
});

test("a two-plane print sends only the visible art at its two authored depths", () => {
    const f = sceneFixture([
        { plane: "background", visible: false, kind: "image", src: "hidden.webp" },
        { plane: "art0", visible: true, kind: "image", src: "repaired.png" },
        { plane: "art3", visible: true, kind: "image", src: "cutout.png" }
    ]);
    const card = f.loader.item;
    const art = [
        { depth: 0.15, item: { width: 1120, height: 780 } },
        { depth: 1, blend: "screen", item: { width: 1120, height: 780 } }
    ];
    card.worldShown = false;
    card.publicComposite = {};
    card.liveDesign = { art, palette: { plate: "#123456" } };
    f.start("copy");
    f.calls[0].done(true, "/private/card.png");
    f.calls[1].done(true, "/private/pair");
    const capture = f.root.depthCapture;
    assert.equal(capture.planes.length, 2);
    const crop = f.root.depthCrop(art[1]);
    assert.ok(crop.x > 200 && crop.y > 0 && crop.w < 600 && crop.h < 780);
    capture.done();
    const cmd = f.calls[2].argv;
    assert.deepEqual(JSON.parse(cmd[4]).parallax, { back: .15, front: 1, blend: "screen", plate: "#123456" });
    assert.ok(!cmd.join(" ").includes("hidden.webp"));
    assert.deepEqual(cmd.slice(-3), ["/private/pair/depth.png", "/private/card.png", "--copy"]);
});

test("a full background stays fixed and an extra frame retains the composite path", () => {
    const f = fixture();
    const bg = { width: 1260, height: 1760 };
    const card = { worldShown: true, liveDesign: { background: bg, art: [{ depth: 1, blend: "add" }] } };
    const pair = f.root.depthPair(card);
    assert.equal(pair.settings.blend, "normal");
    assert.equal(pair.settings.back, 0);
    assert.deepEqual(f.root.depthCrop(pair.planes[0]), { x: 0, y: 0, w: 1260, h: 1760 });
    card.liveDesign.frame = {};
    assert.equal(f.root.depthPair(card), null);
});

test("video uses only the saved revision on the signed PNG path", () => {
    function video() {
        const f = sceneFixture([{plane: "art0", kind: "image", visible: true, src: "bird.webp"}]);
        Object.assign(f.loader.item, {worldShown: false, sceneSettings: {preset: "print"}, publicArtwork: null, publicComposite: null});
        Object.assign(f.root.live, {project: {dir: "/private/0123abcdef45"}, video: {revision: "ab".repeat(12), source: "/private/video.mp4"}});
        return f;
    }
    for (const job of ["copy", "save"]) {
        const f = video();
        f.start(job);
        f.calls[0].done(true, "/private/still.png");
        const cmd = f.calls[1].argv;
        assert.equal(cmd[3], "--signed-scene");
        assert.equal(cmd[6], "-");
        assert.deepEqual(cmd.slice(9), ["--video-project", "0123abcdef45", "ab".repeat(12)]);
        assert.ok(!cmd.join(" ").includes("video.mp4"));
        assert.ok(!cmd[4].includes("loopMs"));
    }
    for (const args of [["copy", false], ["portable", true], ["save", true, true], ["save", true, false, true]]) {
        const f = video();
        f.root.take(...args);
        f.root.draw(args[0]);
        assert.match(f.root.error, /original PNG/);
        assert.equal(f.calls.length, 0);
    }
    const changed = video();
    changed.start("copy");
    changed.root.live.video = null;
    changed.calls[0].done(true, "/private/still.png");
    assert.match(changed.root.error, /video changed/);
    assert.ok(!changed.calls.some(c => c.argv.includes("--signed-scene")));
});
