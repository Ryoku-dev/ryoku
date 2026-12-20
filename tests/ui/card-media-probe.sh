#!/usr/bin/env bash
# Studio writes hero.png in place. An already-open Hub has a separate ProfileStore.
set -euo pipefail
repo="$(cd "$(dirname "$0")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work"/{home,run,config/ryoku/profile,Ryoku/Ui/Singletons,media}
chmod 700 "$work/run"
cp "$repo/ryoku/ui/Singletons/ProfileStore.qml" "$work/Ryoku/Ui/Singletons/"
echo 'singleton ProfileStore ProfileStore.qml' >"$work/Ryoku/Ui/Singletons/qmldir"
cp "$repo/ryoku/hub/quickshell/Singletons/CardMedia.qml" "$work/media/"
printf 'singleton %s %s.qml\n' CardMedia CardMedia Changes Changes >"$work/media/qmldir"
printf '{}' >"$work/config/ryoku/profile.json"
printf 'a' >"$work/config/ryoku/profile/hero.png"

# Observe exactly what media current sees when dispatched, before a fast
# subprocess can mask a request issued ahead of the profile write.
cat >"$work/media/Changes.qml" <<'QML'
pragma Singleton
import QtQuick
import Quickshell
QtObject {
    property int calls: 0
    function read(name) {
        const request = new XMLHttpRequest();
        request.open("GET", "file://" + Quickshell.env("XDG_CONFIG_HOME") + "/ryoku/" + name, false);
        request.send();
        return request.responseText;
    }
    function run(argv, done) {
        calls++;
        const hero = JSON.parse(read("profile.json")).hero;
        if (!hero || argv.join(" ") !== "ryoku-hub media current") {
            console.error("CARD-MEDIA-FAIL inspection before profile write");
            Qt.quit();
            return;
        }
        const digest = read("profile/" + hero.source).repeat(64);
        done(true, JSON.stringify({ source: hero.source, digest: digest }), "");
    }
}
QML
cat >"$work/probe.qml" <<'QML'
import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons
import "media"
ShellRoot {
    id: probe
    property int step: 0
    FileView {
        id: writer
        path: Quickshell.env("XDG_CONFIG_HOME") + "/ryoku/profile/hero.png"
        blockWrites: true
        atomicWrites: true
    }
    Component.onCompleted: {
        Quickshell.watchFiles = false;
        console.log("Initial digest", CardMedia.digest);
        ProfileStore.replace({ hero: { kind: "custom", source: "hero.png" } });
    }
    Timer {
        running: true
        interval: 40
        repeat: true
        onTriggered: {
            if (CardMedia.digest !== "abc"[probe.step].repeat(64))
                return;
            probe.step++;
            if (probe.step < 3) {
                writer.setText("abc"[probe.step]);
                return;
            }
            ProfileStore.put({ hero: { zoom: 2 } });
            stop();
            settled.start();
        }
    }
    Timer {
        id: settled
        interval: 120
        onTriggered: {
            console.log(Changes.calls === 3 ? "CARD-MEDIA-PASS" : "CARD-MEDIA-FAIL extra inspection", Changes.calls);
            Qt.quit();
        }
    }
    Timer {
        running: true
        interval: 2500
        onTriggered: { console.error("CARD-MEDIA-FAIL stale at step", probe.step); Qt.quit(); }
    }
}
QML
env -u WAYLAND_DISPLAY -u DISPLAY HOME="$work/home" XDG_RUNTIME_DIR="$work/run" \
    XDG_CONFIG_HOME="$work/config" XDG_STATE_HOME="$work/state" XDG_CACHE_HOME="$work/cache" \
    QML2_IMPORT_PATH="$work" QT_QPA_PLATFORM=offscreen QML_XHR_ALLOW_FILE_READ=1 \
    timeout 10 qs -p "$work/probe.qml" --no-color >"$work/log" 2>&1 || { cat "$work/log"; exit 1; }
grep -F CARD-MEDIA-PASS "$work/log" || { cat "$work/log"; exit 1; }
