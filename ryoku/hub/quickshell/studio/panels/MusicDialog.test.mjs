import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { homedir, tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";

const imports = join(homedir(), ".local/lib/qt6/qml");
const available = ["/usr/bin/qs", "/usr/bin/ffmpeg", join(imports, "Lithic/qmldir"),
    join(imports, "Ryoku/Ui/Singletons/qmldir")].every(existsSync);

test("Music previews only the selected range, saves, reopens, removes and discards private previews", {
    skip: !available && "requires Quickshell, ffmpeg and the Ryoku QML modules"
}, t => {
    const temp = mkdtempSync(join(tmpdir(), "ryoku-music-"));
    t.after(() => rmSync(temp, { recursive: true, force: true, maxRetries: 3 }));
    mkdirSync(join(temp, "runtime"), { mode: 0o700 });
    mkdirSync(join(temp, "Music"));
    const source = join(temp, "Music", "Test #1.wav");
    const audio = spawnSync("ffmpeg", ["-loglevel", "error", "-f", "lavfi", "-i", "anullsrc=r=16000:cl=mono",
        "-t", "67", source], { encoding: "utf8" });
    assert.equal(audio.status, 0, audio.stderr);
    const peaks = Array.from({ length: 600 }, (_, i) => .65 + .24 * Math.sin(i / 9) + .11 * Math.sin(i * .6));
    // A private temporary CLI records exactly which interval is committed.
    writeFileSync(join(temp, "ryoku-hub"), `#!/bin/sh
[ "$1 $2" = "studio music" ] || exit 1
echo "$@" >> "$HOME/calls"
case "$3" in
  inspect) echo '${JSON.stringify({ source, peaks, durationMs: 67000, revision: "draft" })}' ;;
  set) echo '${JSON.stringify({ source, peaks, durationMs: 5000, revision: "saved" })}' > "$HOME/saved"; cat "$HOME/saved" ;;
  get) if [ -f "$HOME/saved" ]; then cat "$HOME/saved"; else echo '{}'; fi ;;
  remove) rm "$HOME/saved"; echo '{}' ;;
  cancel) echo '{}' ;;
esac
`, { mode: 0o700 });
    const file = join(temp, "shell.qml");
    writeFileSync(file, `//@ pragma ShellId ryoku-studio-music-test
import QtQuick
import Quickshell
import "${new URL(".", import.meta.url).href.slice(0, -1)}" as Panels
ShellRoot {
    FloatingWindow {
        visible: true
        implicitWidth: 640
        implicitHeight: 540
        Item {
            id: host
            anchors.fill: parent
            property string projectId: "123456789012"
            property bool previewBack: true
            property var data: ({card:{}})
            function setCard(card) { data = { card }; }
            function find(item, test) {
                if (test(item)) return item;
                for (const child of item.children) {
                    const found = find(child, test);
                    if (found) return found;
                }
                return null;
            }
            Panels.MusicDialog {
                id: dialog
                overlayParent: host
                project: host
                Component.onCompleted: open()
            }
            Timer {
                property int step: 0
                property int ticks: 0
                property bool past: false
                interval: 60
                running: true
                repeat: true
                onTriggered: {
                    if (++ticks > 180) {
                        console.error("TIMEOUT", step, dialog.message);
                        Qt.quit();
                        return;
                    }
                    if (dialog.job) return;
                    const find = predicate => host.find(dialog.contentItem, predicate);
                    const wave = find(i => !!i.peaks && !!i.moved);
                    const picker = find(i => i.chooseFiles === true);
                    if (step === 0 && dialog.opened) {
                        find(i => i.text === "Switch to Free canvas" && !!i.clicked).clicked();
                        if (!dialog.free || !dialog.sticker.back || host.previewBack) return;
                        picker.currentFolder = picker.urlOf("${join(temp, "Music")}");
                        find(i => i.text === "Choose song" && !!i.clicked).clicked();
                        step++;
                    } else if (step === 1 && picker.opened && picker.canAttach) {
                        picker.enter(0);
                    } else if (step === 1 && dialog.editing) {
                        if (!wave || !wave.visible || dialog.height < 340 || dialog.height > host.height || dialog.listening || dialog.span !== 15000) return;
                        if (!find(i => i.text === "Test #1.wav" && i.visible && i.width > 0)) return;
                        const drag = find(i => !!i.begin && !!i.slide);
                        drag.begin(wave.width * .25);
                        drag.slide(wave.width * .45);
                        if (dialog.start !== 6000 || dialog.span !== 15000) return;
                        drag.begin(wave.rightEdge);
                        drag.slide(0);
                        if (dialog.start !== 6000 || dialog.span !== 5000) return;
                        drag.begin(wave.leftEdge);
                        drag.slide(0);
                        if (dialog.start !== 0 || dialog.span !== 11000) return;
                        dialog.select(70000, 90000);
                        if (dialog.start !== 7000 || dialog.span !== 60000) return;
                        wave.moved(14000, 5000);
                        find(i => i.caption === "Start").adjusted(14100);
                        if (dialog.start !== 14100 || dialog.span !== 5000) return;
                        step++;
                    } else if (step === 2 && find(i => i.accessibleName === "Loop selection" && i.enabled)) {
                        find(i => i.accessibleName === "Loop selection").clicked();
                        step++;
                    } else if (step === 3 && dialog.listening) {
                        if (wave.playhead >= 18500) past = true;
                        if (past && wave.playhead >= 14100 && wave.playhead < 14700) {
                            console.log("LOOPED", wave.playhead);
                            dialog.actionTriggered(1);
                            step++;
                        }
                    } else if (step === 4 && !dialog.editing && dialog.total === 5000 && !dialog.listening) {
                        dialog.close();
                        step++;
                    } else if (step === 5 && !dialog.visible) {
                        dialog.open();
                        step++;
                    } else if (step === 6 && dialog.opened && dialog.total === 5000 && !dialog.listening) {
                        find(i => i.text === "Remove clip" && !!i.clicked).clicked();
                        step++;
                    } else if (step === 7 && !dialog.total) {
                        dialog.command("inspect", ["${source}"]);
                        dialog.close();
                        step++;
                        dialog.finish(() => {
                            if (!dialog.total && !dialog.pending) console.log("MUSIC_PASS");
                            Qt.quit();
                        });
                    }
                }
            }
        }
    }
}
`);
    const result = spawnSync("/usr/bin/qs", ["-p", file], {
        encoding: "utf8", timeout: 21000,
        env: { ...process.env, HOME: temp, PATH: temp + ":" + process.env.PATH, LANG: "C.UTF-8",
            XDG_CONFIG_HOME: join(temp, "config"), XDG_CACHE_HOME: join(temp, "cache"),
            XDG_DATA_HOME: join(temp, "data"), XDG_RUNTIME_DIR: join(temp, "runtime"),
            QML_IMPORT_PATH: imports, QML2_IMPORT_PATH: imports, QML_XHR_ALLOW_FILE_READ: "1",
            QT_QPA_PLATFORM: "offscreen", QT_QUICK_BACKEND: "software", MESA_SHADER_CACHE_DISABLE: "true", WAYLAND_DISPLAY: "" }
    });
    const log = result.stdout + result.stderr;
    assert.match(log, /LOOPED/, log);
    assert.match(log, /MUSIC_PASS/, log);
    assert.doesNotMatch(log, /TypeError|ReferenceError|Binding loop|Unable to assign/);
    const calls = readFileSync(join(temp, "calls"), "utf8").trim().split("\n");
    assert.deepEqual(calls.map(line => line.slice("studio music ".length)), [
        "get 123456789012", "inspect 123456789012 " + source, "set 123456789012 14100 5000 draft",
        "get 123456789012", "remove 123456789012 saved", "inspect 123456789012 " + source, "cancel 123456789012 draft"
    ]);
});
