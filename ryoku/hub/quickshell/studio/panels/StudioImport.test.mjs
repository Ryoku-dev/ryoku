import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { homedir, tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import vm from "node:vm";

const panel = readFileSync(new URL("StudioImport.qml", import.meta.url), "utf8");
const binder = readFileSync(new URL("../../components/about/Binder.qml", import.meta.url), "utf8");

function functions(source, names, scope) {
    const context = vm.createContext(scope);
    for (const name of names) {
        const fn = source.match(new RegExp("^    function " + name + "\\([^]*?^    }", "m"))[0];
        vm.runInContext(fn, context);
        scope.root[name] = context[name];
    }
}

test("Binder lists before opening the file dialog and drops cancelled actions", () => {
    let listed, picked = 0, pasted = 0;
    const root = {
        job: "", entries: [], pendingSealed: "", forceActiveFocus() {}, take() {}, add() { pasted++; },
        run(job, args, done) { assert.equal(job, "list"); listed = done; }
    };
    functions(binder, ["open", "load", "close"], { root, arrive: { stop() {} }, chooser: { open() { picked++; } } });
    root.open("file");
    assert.equal(picked, 0);
    listed("{}");
    assert.equal(picked, 1);
    root.open("paste");
    root.close();
    root.open();
    listed("{}");
    assert.equal(pasted, 0);
});

test("project copies flush the current edit and only validated imports switch projects", () => {
    const commands = [], opened = [];
    let flush;
    const root = {
        project: { projectId: "123456789012", flush(done) { flush = done; } },
        canSave: true, job: "", finish(message, failed) { this.failed = failed; this.job = ""; },
        projectImported(id) { opened.push(id); }
    };
    const Changes = { run(args, done) { commands.push({ args: Array.from(args), done }); } };
    functions(panel, ["transfer"], { root, Changes, I18n: { tr: s => ({ arg: () => s }) } });
    const path = "/tmp/Artist #1.ryokuproject";
    root.transfer(path, true);
    assert.equal(commands.length, 0);
    flush(true);
    assert.deepEqual(commands[0].args, ["ryoku-hub", "studio", "export-project", root.project.projectId, path]);
    commands[0].done(true, JSON.stringify({ path }));
    assert.equal(root.failed, false);
    root.transfer(path, false);
    assert.deepEqual(commands[1].args, ["ryoku-hub", "studio", "import-project", path]);
    commands[1].done(true, '{"id":"../untrusted"}');
    assert.equal(root.failed, true);
    root.transfer(path, false);
    commands[2].done(true, '{"id":"1234aabbccdd"}');
    assert.deepEqual(opened, ["1234aabbccdd"]);
});

// Use the real Studio panel, Binder and focused card. Supply a disposable
// cards process so the test never reads an actual clipboard or account.
const imports = join(homedir(), ".local/lib/qt6/qml");
const available = ["/usr/bin/xvfb-run", "/usr/bin/qs", join(imports, "Lithic/qmldir"),
    join(imports, "Ryoku/Ui/Singletons/qmldir")].every(existsSync);
test("Studio paste opens the playable print in Binder without importing a project", {
    skip: !available && "requires Quickshell, Xvfb and the Ryoku QML modules"
}, t => {
    const temp = mkdtempSync(join(tmpdir(), "ryoku-studio-import-"));
    t.after(() => rmSync(temp, { recursive: true, force: true, maxRetries: 3 }));
    const cards = join(temp, "data/ryoku/cards");
    mkdirSync(cards, { recursive: true });
    mkdirSync(join(temp, "runtime"), { mode: 0o700 });
    copyFileSync(new URL("../templates/pond.png", import.meta.url), join(cards, "aabbccddeeff0011.png"));
    writeFileSync(join(temp, "ryoku-hub"), `#!/bin/sh
echo "$@" >> "$HOME/calls"
case "$*" in
  "cards list") echo '{"cards":[]}' ;;
  "cards add --clipboard") echo '{"id":"aabbccddeeff0011","printRev":"abcdef000012","name":"Test","sceneSticker":true,"sceneOriginal":true,"sceneCreator":"<b>Luna</b>","epithet":"","hero":{"kind":"default"},"hw":{"width":1920,"threads":12,"ramGb":16,"refresh":60},"scene":{"preset":"pond","sticker":{"enabled":true,"details":false,"back":true}}}' ;;
  *) echo '{}' ;;
esac
`, { mode: 0o700 });
    const file = join(temp, "shell.qml");
    writeFileSync(file, `//@ pragma ShellId ryoku-studio-import-test
import QtQuick
import Quickshell
import "${new URL(".", import.meta.url).href.slice(0, -1)}" as Panels
ShellRoot {
    FloatingWindow {
        visible: true
        implicitWidth: 980
        implicitHeight: 650
        Item {
            id: host
            anchors.fill: parent
            property Item overlayItem: host
            Panels.StudioImport {
                id: panel
                anchors.fill: parent
                hub: host
                onProjectImported: console.log("UNEXPECTED_PROJECT")
                onArtworkRequested: console.log("UNEXPECTED_ART")
            }
            Timer {
                property int tick: 0
                property bool checkGrid: false
                interval: 100
                running: true
                repeat: true
                function find(item, predicate) {
                    if (predicate(item)) return item;
                    for (const child of item.children) {
                        const match = find(child, predicate);
                        if (match) return match;
                    }
                    return null;
                }
                onTriggered: {
                    if (++tick === 2)
                        find(panel, i => i.visible && i.text === "Paste a card" && !!i.clicked).clicked();
                    const credit = find(host, i => i.visible && i.text === "Original by <b>Luna</b>");
                    const device = find(host, i => i.visible && i.text === "Device aabbccdd");
                    if (checkGrid && credit && device && !device.truncated && credit.x + credit.width <= device.x) {
                        console.log("GRID_CREDIT");
                        Qt.quit();
                        return;
                    }
                    const focused = find(host, i => i.playable && i.visible && !i.interactive);
                    if (focused && panel.binderOpen && focused.entry.scene.preset === "pond") {
                        const verified = find(host, i => i.visible && String(i.text).startsWith("Original file verified at import."));
                        if (credit && device && verified && credit.textFormat === Text.PlainText && !device.truncated)
                            console.log("ORIGINAL_CREDIT");
                        const card = find(focused, i => !!i.stickerItem);
                        if (card && card.stickerItem.levels === null)
                            console.log("PREVIEW_WITHOUT_CODE");
                        focused.replay();
                        console.log("PLAYING_IMPORT", focused.entry.id);
                        checkGrid = true;
                        find(host, i => i.visible && i.text === "Back" && !!i.clicked).clicked();
                    }
                    if (tick > 60) Qt.quit();
                }
            }
        }
    }
}
`);
    const result = spawnSync("/usr/bin/xvfb-run", ["-a", "/usr/bin/qs", "-p", file], {
        encoding: "utf8", timeout: 15000,
        env: { ...process.env, HOME: temp, PATH: temp + ":" + process.env.PATH, LANG: "C.UTF-8",
            XDG_CONFIG_HOME: join(temp, "config"), XDG_CACHE_HOME: join(temp, "cache"),
            XDG_DATA_HOME: join(temp, "data"), XDG_RUNTIME_DIR: join(temp, "runtime"),
            QML_IMPORT_PATH: imports, QML2_IMPORT_PATH: imports, QML_XHR_ALLOW_FILE_READ: "1",
            QT_QPA_PLATFORM: "xcb", QT_QUICK_BACKEND: "software", MESA_SHADER_CACHE_DISABLE: "true", WAYLAND_DISPLAY: "" }
    });
    const log = result.stdout + result.stderr;
    assert.match(log, /PLAYING_IMPORT aabbccddeeff0011/, log);
    assert.match(log, /ORIGINAL_CREDIT/, log);
    assert.match(log, /PREVIEW_WITHOUT_CODE/, log);
    assert.match(log, /GRID_CREDIT/, log);
    assert.doesNotMatch(log, /UNEXPECTED_PROJECT|UNEXPECTED_ART|TypeError|ReferenceError/);
    const calls = readFileSync(join(temp, "calls"), "utf8").trim().split("\n");
    assert.deepEqual(calls.filter(line => /^(studio |cards )/.test(line)), ["cards list", "cards add --clipboard"]);
});
