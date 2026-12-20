import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";
import vm from "node:vm";

const source = fs.readFileSync(new URL("CardShare.qml", import.meta.url), "utf8");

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
        root, stillLoader: loader, ready: timer, settle: timer,
        I18n: { tr: text => text }, Quickshell: { env: () => "/private" },
        Paths: { picturesDir: "/pictures" }, Qt: { size() {}, formatDateTime: () => "stamp" },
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
    return { calls, root, loader, results, saved, captured, failures, start };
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
