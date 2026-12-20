import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { homedir, tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";

const imports = join(homedir(), ".local/lib/qt6/qml");
const available = ["/usr/bin/xvfb-run", "/usr/bin/qs", join(imports, "Lithic/qmldir"),
    join(imports, "Ryoku/Ui/Singletons/qmldir")].every(existsSync);

test("quick motion previews the selection, preserves morphs and makes one undo step", {
    skip: !available && "requires Quickshell, Xvfb and the Ryoku QML modules"
}, t => {
    const temp = mkdtempSync(join(tmpdir(), "ryoku-quick-motion-"));
    t.after(() => rmSync(temp, { recursive: true, force: true }));
    mkdirSync(join(temp, "runtime"), { mode: 0o700 });
    const file = join(temp, "shell.qml");
    writeFileSync(file, `//@ pragma ShellId ryoku-quick-motion-test
import QtQuick
import Quickshell
import Lithic
import "${new URL(".", import.meta.url).href.slice(0, -1)}" as Panels
import "${new URL("../editor/", import.meta.url).href.slice(0, -1)}" as Editor
ShellRoot {
    FloatingWindow {
        visible: true
        implicitWidth: 300
        implicitHeight: 720
        Editor.Project { id: doc }
        QtObject { id: stage; property bool playing: false }
        Panels.PropertiesPanel { id: panel; anchors.fill: parent; project: doc; canvas: stage }
        Timer {
            interval: 100
            running: true
            function find(item, label) {
                if (item.clicked && (item.accessibleName === label || item.text === label))
                    return item;
                for (const child of item.children) {
                    const match = find(child, label);
                    if (match) return match;
                }
                return null;
            }
            function check(ok, what) { if (!ok) throw new Error(what); }
            onTriggered: {
                try {
                    Lithic.reduceMotion = false;
                    doc.data = { layers: [], card: { palette:{} } };
                    const a = doc.addLayer({ kind:"shape", src:"shape/circle" });
                    const b = doc.addLayer({ kind:"path", path:"M0 0L10 10", pathTo:"M0 0L20 20",
                        motion:[{preset:"morph",speed:2,phase:.33,amount:.8}] });
                    const c = doc.addLayer({ kind:"shape", src:"shape/square" });
                    doc.select([a,b]);
                    const before = doc.data;
                    const count = doc.undoStack.length;
                    find(panel,"Firefly").clicked();
                    check(stage.playing && doc.undoStack.length === count + 1, "preview and Undo");
                    check(doc.layer(c).motion.length === 0 && doc.layer(a).motion.length === 3, "selection");
                    check(doc.layer(b).motion.length === 3 && doc.layer(b).motion[0].phase === .33,
                        "preserved morph");
                    check(doc.layer(a).motion[0].phase !== doc.layer(b).motion[1].phase, "group timing");
                    const undo = find(panel,"Undo quick motion");
                    check(undo.enabled, "enabled Undo");
                    doc.select([c]);
                    check(!undo.enabled, "Undo belongs to the edited selection");
                    doc.select([a,b]);
                    find(panel,"Firefly").clicked();
                    check(doc.undoStack.length === count + 1, "same motion did not add an undo step");
                    undo.clicked();
                    check(doc.data === before && !undo.enabled, "single undo");
                    find(panel,"Pause motion").clicked();
                    Lithic.reduceMotion = true;
                    find(panel,"Breathe").clicked();
                    check(!stage.playing && doc.layer(a).motion.length === 2, "reduced motion");
                    find(panel,"Clear motion").clicked();
                    check(doc.layer(b).motion.length === 0 && !!doc.layer(b).pathTo, "clear");
                    doc.update(a, {locked:true});
                    check(!undo.enabled && !find(panel,"Breeze").enabled, "locked selection");
                    panel.quickMotion(panel.looks[1]);
                    check(doc.layer(a).motion.length === 0, "locked action");
                    console.log("MOTION_PASS");
                } catch (e) { console.warn("MOTION_FAILURE", e, e.stack); }
                Qt.quit();
            }
        }
    }
}
`);
    const result = spawnSync("/usr/bin/xvfb-run", ["-a", "/usr/bin/qs", "-p", file], {
        encoding: "utf8", timeout: 15000,
        env: { PATH: process.env.PATH, HOME: temp, LANG: "C.UTF-8", XDG_RUNTIME_DIR: join(temp, "runtime"),
            QML_IMPORT_PATH: imports, QML2_IMPORT_PATH: imports, QT_QPA_PLATFORM: "xcb", QT_QUICK_BACKEND: "software" }
    });
    const log = result.stdout + result.stderr;
    assert.match(log, /MOTION_PASS/, log);
    assert.doesNotMatch(log, /MOTION_FAILURE|TypeError|ReferenceError/);
});
