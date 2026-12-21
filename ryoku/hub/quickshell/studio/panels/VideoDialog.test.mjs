import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { homedir, tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";

const imports = join(homedir(), ".local/lib/qt6/qml");
const available = ["/usr/bin/qs", "/usr/bin/ffmpeg", "/usr/bin/xvfb-run", join(imports, "Lithic/qmldir"),
    join(imports, "Ryoku/Ui/Singletons/qmldir")].every(existsSync);

test("Video picker previews a local encode, scrubs, saves, reopens, removes and discards abandoned drafts", {
    skip: !available && "requires Xvfb, Quickshell, ffmpeg and the Ryoku QML modules"
}, t => {
    const temp = mkdtempSync(join(tmpdir(), "ryoku-video-"));
    t.after(() => rmSync(temp, { recursive: true, force: true, maxRetries: 3 }));
    mkdirSync(join(temp, "runtime"), { mode: 0o700 });
    const id = "123456789012";
    const cache = join(temp, "cache #1");
    const draft = join(cache, "ryoku", "studio-video", id);
    const project = join(temp, "data", "ryoku", "card-studio", "projects", id);
    const videos = join(temp, "Videos");
    for (const dir of [draft, join(project, "video"), videos])
        mkdirSync(dir, { recursive: true });
    const original = join(videos, "Test #1.mov");
    // This is intentionally not media. Only the encoder's output may reach Qt.
    writeFileSync(original, "selection");
    const source = join(draft, "video.mp4");
    const saved = join(project, "video", "video.mp4");
    const poster = join(draft, "poster.png");
    const video = spawnSync("ffmpeg", ["-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=s=180x256:r=30",
        "-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono", "-c:v", "mpeg4", "-c:a", "aac", "-t", "4", source, "-map", "0:v:0", "-frames:v", "1", poster],
        { encoding: "utf8" });
    assert.equal(video.status, 0, video.stderr);
    copyFileSync(source, saved);
    copyFileSync(poster, join(project, "video", "poster.png"));
    const clip = { source, poster, width: 180, height: 256, audio: true, durationMs: 4000, bytes: 230000, posterMs: 0, revision: "a".repeat(24) };
    const result = { ...clip, source: saved, poster: join(project, "video", "poster.png"), posterMs: 1700, revision: "b".repeat(24) };
    writeFileSync(join(temp, "ryoku-hub"), `#!/bin/sh
[ "$1 $2" = "studio video" ] || exit 1
echo "$@" >> "$HOME/calls"
case "$3" in
  inspect)
    case "$5" in
      */bad) echo '${JSON.stringify({ ...clip, source: original })}' ;;
      */long) echo '{"error":"Choose a clip up to 60 seconds."}'; exit 1 ;;
      *) echo '${JSON.stringify(clip)}' ;;
    esac ;;
  set) echo '${JSON.stringify(result)}' > "$HOME/saved"; cat "$HOME/saved" ;;
  get) if [ -f "$HOME/saved" ]; then cat "$HOME/saved"; else echo '{}'; fi ;;
  remove) rm "$HOME/saved"; echo '{}' ;;
  cancel) echo '{}' ;;
esac
`, { mode: 0o700 });
    const file = join(temp, "shell.qml");
    writeFileSync(file, `//@ pragma ShellId ryoku-studio-video-test
import QtQuick
import Quickshell
import "${new URL(".", import.meta.url).href.slice(0, -1)}" as Panels
import "${new URL("../../components/about", import.meta.url).href}" as About
ShellRoot {
    FloatingWindow {
        visible: true
        implicitWidth: 640
        implicitHeight: 540
        Item {
            id: host
            anchors.fill: parent
            property string projectId: "${id}"
            property string dir: "${project}"
            property var video: null
            property bool previewBack: true
            function refreshVideo(clip) { video = clip; }
            function find(item, key, value) {
                if (item[key] === value) return item;
                for (const child of item.children) {
                    const found = find(child, key, value);
                    if (found) return found;
                }
                return null;
            }
            About.ShareImages {
                id: share
                width: 471
                video: true
                free: true
                exporter: About.CardShare { hub: null }
                function labelFits() {
                    const row = host.find(share, "title", "Share PNG");
                    const title = host.find(row, "typeRole", "row");
                    return title && title.visible && title.width > 0 && title.text === "Share PNG";
                }
            }
            Panels.VideoDialog {
                id: dialog
                overlayParent: host
                project: host
                Component.onCompleted: open()
            }
            Timer {
                property int step: 0
                property int ticks: 0
                interval: 60
                running: true
                repeat: true
                onTriggered: {
                    if (++ticks > 160) {
                        console.error("TIMEOUT", step, dialog.message, dialog.preview?.ready, dialog.duration, dialog.playhead, dialog.preview?.player.position);
                        Qt.quit();
                        return;
                    }
                    if (dialog.job) return;
                    const find = name => host.find(dialog.contentItem, "accessibleName", name);
                    const picker = host.find(dialog.contentItem, "chooseFiles", true);
                    if (Quickshell.env("QT_QUICK_BACKEND") === "software") {
                        if (step === 0 && dialog.opened && share.labelFits()) {
                            share.width = 300;
                            step++;
                        } else if (step === 1 && share.labelFits()) {
                            share.width = 471;
                            step++;
                        } else if (step === 2 && share.labelFits()) {
                            dialog.command("inspect", ["${original}"]);
                            step++;
                        } else if (step === 3 && dialog.actions[1]?.enabled) {
                            if (dialog.preview || find("Play video").enabled) return;
                            step++;
                            dialog.finish(() => {
                                console.log("POSTER_PASS");
                                Qt.quit();
                            });
                        }
                        return;
                    }
                    if (step === 0 && dialog.opened) {
                        dialog.command("inspect", ["/bad"]);
                        step++;
                    } else if (step === 1 && dialog.message && !dialog.preview) {
                        dialog.command("inspect", ["/long"]);
                        step++;
                    } else if (step === 2 && dialog.message.includes("60") && !dialog.preview) {
                        picker.currentFolder = picker.urlOf("${videos}");
                        find("Choose video").clicked();
                        step++;
                    } else if (step === 3 && picker.opened && picker.canAttach) {
                        picker.enter(0);
                    } else if (step === 3 && dialog.preview?.ready && !dialog.playing) {
                        if (dialog.height > host.height || dialog.width > host.width || dialog.preview.height < 100) return;
                        if (!dialog.preview.player.hasAudio || !find("Play video").enabled) return;
                        find("Play video").clicked();
                        step++;
                    } else if (step === 4 && dialog.playhead > 300 && dialog.playing) {
                        find("Pause video").clicked();
                        const slider = find("Thumbnail time");
                        slider.value = 1600;
                        slider.moved();
                        find("Forward 0.1 seconds").clicked();
                        step++;
                    } else if (step === 5 && dialog.posterMs === 1700 && !dialog.playing && dialog.preview.player.position === 1700) {
                        dialog.actionTriggered(1);
                        step++;
                    } else if (step === 6 && !dialog.visible && !host.previewBack && host.video?.posterMs === 1700) {
                        dialog.open();
                        step++;
                    } else if (step === 7 && dialog.opened && dialog.preview?.ready && dialog.posterMs === 1700 && !dialog.playing && dialog.preview.player.position === 1700) {
                        find("Remove video").clicked();
                        step++;
                    } else if (step === 8 && !dialog.visible && !host.video) {
                        dialog.open();
                        step++;
                    } else if (step === 9 && dialog.opened && !dialog.duration) {
                        dialog.command("inspect", ["${original}"]);
                        dialog.close();
                        step++;
                        dialog.finish(() => {
                            if (!dialog.preview && !dialog.pending) console.log("VIDEO_PASS");
                            Qt.quit();
                        });
                    }
                }
            }
        }
    }
}
`);
    const env = { ...process.env, HOME: temp, PATH: temp + ":" + process.env.PATH, LANG: "C.UTF-8",
        XDG_CONFIG_HOME: join(temp, "config"), XDG_CACHE_HOME: cache, XDG_DATA_HOME: join(temp, "data"),
        XDG_RUNTIME_DIR: join(temp, "runtime"), QML_IMPORT_PATH: imports, QML2_IMPORT_PATH: imports,
        QML_XHR_ALLOW_FILE_READ: "1", QT_QPA_PLATFORM: "xcb", QT_QUICK_BACKEND: "", LIBGL_ALWAYS_SOFTWARE: "1",
        MESA_SHADER_CACHE_DISABLE: "true", WAYLAND_DISPLAY: "" };
    const run = spawnSync("/usr/bin/xvfb-run", ["-a", "-n", "290", "-s", "-screen 0 640x540x24", "/usr/bin/qs", "-p", file],
        { encoding: "utf8", timeout: 30000, env });
    const log = run.stdout + run.stderr;
    assert.match(log, /VIDEO_PASS/, log);
    assert.doesNotMatch(log, /TypeError|ReferenceError|Binding loop|Unable to assign/);
    const calls = readFileSync(join(temp, "calls"), "utf8").trim().split("\n");
    assert.deepEqual(calls.map(line => line.slice("studio video ".length)), [
        "get " + id, "inspect " + id + " /bad", "cancel " + id + " " + clip.revision,
        "inspect " + id + " /long", "inspect " + id + " " + original, "set " + id + " 1700 " + clip.revision,
        "get " + id, "remove " + id + " " + result.revision, "get " + id,
        "inspect " + id + " " + original, "cancel " + id + " " + clip.revision
    ]);
    const software = spawnSync("/usr/bin/qs", ["-p", file], { encoding: "utf8", timeout: 18000,
        env: { ...env, QT_QPA_PLATFORM: "offscreen", QT_QUICK_BACKEND: "software" } });
    assert.match(software.stdout + software.stderr, /POSTER_PASS/, software.stdout + software.stderr);
});
