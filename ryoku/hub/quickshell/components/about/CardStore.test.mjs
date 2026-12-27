// node components/about/CardStore.test.mjs
// the Undo of the system card in Qt's own engine: CardStore.qml as it is, and the undo of Changes.qml
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const runner = "/usr/lib/qt6/bin/qmltestrunner";
const local = path => fileURLToPath(new URL(path, import.meta.url));

test("the card goes back edit by edit, through its reset too, and keeps only what another program wrote", {
    skip: !existsSync(runner) && "needs Qt 6 Quick Test"
}, t => {
    const dir = mkdtempSync(join(tmpdir(), "ryoku-card-undo-"));
    t.after(() => rmSync(dir, { recursive: true, force: true, maxRetries: 3 }));
    const singletons = (module, definitions) => {
        mkdirSync(join(dir, module), { recursive: true });
        writeFileSync(join(dir, module, "qmldir"), Object.keys(definitions).map(n => `singleton ${n} ${n}.qml\n`).join(""));
        for (const name in definitions)
            writeFileSync(join(dir, module, name + ".qml"), `pragma Singleton\nimport QtQuick\nQtObject {\nid: root\n${definitions[name]}\n}\n`);
    };
    const source = readFileSync(local("../../Singletons/Changes.qml"), "utf8");
    const real = ["keyOf", "clone", "stable", "same", "value", "stored", "beforeOf", "changeValue", "absent", "set", "sameSetting", "relist",
        "reverted", "isMap", "undoEntry", "putBack", "undo", "changedSince", "writtenSince", "writtenOutside", "keysChangedSince", "entryGone", "writeChange"].map(name => {
        const m = source.match(new RegExp(`^( *)function ${name}\\([^)]*\\) \\{[^]*?\\n\\1\\}`, "m"));
        assert.ok(m, name);
        return m[0];
    });
    singletons("Ryoku/Ui/Singletons", {
        I18n: "function tr(s) { return s; }",
        ProfileStore: `property var data: ({})
            function get(path, def) { var o = data; path.split(".").forEach(k => o = o === undefined || o === null ? undefined : o[k]); return o === undefined || o === null || o === "" ? def : o; }
            function replace(next, answer) { data = JSON.parse(JSON.stringify(next)); answer(true, ""); }`
    });
    singletons("Singletons", {
        Changes: `property var undoStack: []
            property var recent: []
            property var undoing: []
            property var outside: ({})
            property var stores: ({})
            property var said: []
            property bool writingChange: false
            property int revision: 0
            signal announced(var entry)
            signal undone(var entry)
            function spared(labels) { said = said.concat([labels]); }
            function touch() { revision++; }
            function registerStore(name, store) { stores[name] = store; }
            function write(bind, v) { stores[bind.store].write(bind.key, v, () => {}); }
            // nothing to read again: the card's file is watched
            function undoNext() { var next = undoing[0]; putBack(next.entry); undoing = []; }
            ${real.join("\n")}`
    });
    mkdirSync(join(dir, "components/about"), { recursive: true });
    copyFileSync(local("CardStore.qml"), join(dir, "components/about/CardStore.qml"));
    writeFileSync(join(dir, "tst_card.qml"), `
import QtQuick
import QtTest
import Ryoku.Ui.Singletons
import "Singletons"
import "components/about"
TestCase {
    name: "Card"
    CardStore {}
    readonly property var stock: ({ kind: "default", source: "", zoom: 1 })
    readonly property var fallback: ({ "text.name": "", "text.tagline": "", "text.epithets": [], "blocks.telemetry": true, heroSide: "right", homeView: "plate", hero: stock })
    readonly property var mine: ({ text: { name: "Mine", tagline: "hello" }, hero: { kind: "custom", source: "a.png", zoom: 1.4 }, blocks: { telemetry: false }, preset: "minimal", homeView: "plate" })
    function bind(key) { return key === "*" ? { store: "card", key: key } : { store: "card", key: key, fallback: fallback[key] }; }
    // steps: [key, value] is an edit, [key, value, "quick"] one right after the one before it
    function run(start, steps, end, said) {
        ProfileStore.data = JSON.parse(JSON.stringify(start));
        Changes.undoStack = []; Changes.recent = []; Changes.said = [];
        steps.forEach(step => {
            if (step === "undo") Changes.undo("");
            else if (step.theirs) ProfileStore.data = Object.assign({}, ProfileStore.data, step.theirs);
            else if (step.undo) Changes.undoEntry(Changes.undoStack.find(e => e.label === step.undo));
            else {
                if (!step[2]) Changes.undoStack.forEach(e => e.at -= 5000);
                Changes.set(bind(step[0]), step[1], step[0], "");
            }
        });
        compare(Changes.stable(ProfileStore.data), Changes.stable(end));
        compare(JSON.stringify(Changes.said), JSON.stringify(said || []));
    }
    readonly property var reset: ["*", {}]
    function test_edits_data() {
        return [["text.name", "New"], ["text.epithets", ["a", "b"]], ["blocks.telemetry", false], ["heroSide", "left"], ["homeView", "card"],
            ["hero", { kind: "default", source: "", zoom: 2 }], ["layout", { preset: "minimal", blocks: { telemetry: false } }]].map(e => ({ tag: e[0], edit: e }));
    }
    function test_edits(row) {
        run(mine, [reset, "undo"], mine);
        run({}, [row.edit, "undo"], {});
        run(mine, [reset, row.edit, "undo"], {});
        run(mine, [reset, row.edit, "undo", "undo"], mine);
        run(mine, [reset, "undo", row.edit, "undo"], mine);
        run(mine, [reset, row.edit, reset, "undo", "undo", "undo"], mine);
    }
    function test_there_and_back() {
        run(mine, [reset, ["blocks.telemetry", false], ["blocks.telemetry", true, "quick"], "undo"], mine);
        run(mine, [reset, ["blocks.telemetry", false], ["blocks.telemetry", true], "undo", "undo", "undo"], mine);
        run(mine, [reset, ["text.name", "New"], ["text.name", ""], "undo", "undo", "undo"], mine);
        run(mine, [reset, ["text.name", "Ne"], ["text.name", "New", "quick"], "undo", "undo"], mine);
    }
    function test_default_written_out() {
        run({ blocks: { telemetry: true } }, [["blocks.telemetry", false], "undo"], { blocks: { telemetry: true } });
        run({ text: { name: "Mine" } }, [["text.tagline", "x"], "undo"], { text: { name: "Mine" } });
    }
    function test_another_program() {
        var theirs = { text: { name: "Theirs" } }, kept = Object.assign({}, mine, theirs);
        run(mine, [reset, { theirs: theirs }, "undo"], kept, [["Words"]]);
        run(mine, [reset, ["text.name", "New"], "undo", { theirs: theirs }, "undo"], kept, [["Words"]]);
        run(mine, [reset, ["text.name", "New"], { theirs: theirs }, "undo", "undo"], kept, [["text.name"], ["Words"]]);
        run(mine, [reset, ["homeView", "card"], "undo", { theirs: { heroSide: "left" } }, "undo"], Object.assign({ heroSide: "left" }, mine));
        run({}, [["text.epithets", ["a"]], { theirs: { text: { epithets: ["a", "b"] } } }, "undo"], { text: { epithets: ["b"] } });
    }
    function test_older_one_first() {
        run(mine, [reset, ["text.name", "New"], { undo: "*" }], Object.assign({}, mine, { text: { name: "New" } }), [["text.name"]]);
    }
}
`);
    const result = spawnSync(runner, ["-input", join(dir, "tst_card.qml"), "-import", dir, "-silent"], {
        encoding: "utf8", timeout: 60000, env: { ...process.env, QT_QPA_PLATFORM: "offscreen", QT_QUICK_BACKEND: "software" }
    });
    assert.equal(result.status, 0, result.stdout + result.stderr);
});
