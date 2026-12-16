#!/usr/bin/env bash
# Exercise the real Orpheus power card without changing the user's power policy.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin" "$tmp/imports/Ryoku" "$tmp/home" "$tmp/config" "$tmp/state" "$tmp/cache" "$tmp/data" "$tmp/runtime"
chmod 700 "$tmp/runtime"
cp -r "$root/ryoku/ui" "$tmp/imports/Ryoku/Ui"
# Offscreen the compositor has no outputs; make Wm harmless for the shared UI kit.
cat > "$tmp/imports/Ryoku/Ui/Singletons/Wm.qml" <<'QML'
pragma Singleton
import Quickshell
Singleton {
    readonly property string focusedOutput: ""
    function outputHasFullscreen(name) { return false; }
}
QML
# The daemon bus is simulated only in the isolated import tree. A card that
# invokes ryoku-power to read state will fail: it must consume the shared topic.
cat > "$tmp/imports/Ryoku/Ui/Singletons/Bus.qml" <<'QML'
pragma Singleton
import QtQuick
import Quickshell
import Quickshell.Io
Singleton {
    id: bus
    property bool connected: true
    property var frame: null
    property var readDone: null
    property var pendingFrame: null
    property int readCount: 0
    property int delayNextMs: 0
    property bool holding: false
    Timer {
        id: holdRead
        onTriggered: bus.completeRead()
    }
    Process {
        id: read
        command: ["jq", "-c", ".", Quickshell.env("POWER_TEST_FILE")]
        stdout: StdioCollector { id: output }
        onExited: code => {
            if (code === 0)
                bus.pendingFrame = JSON.parse(output.text);
            if (bus.delayNextMs > 0) {
                holdRead.interval = bus.delayNextMs;
                bus.delayNextMs = 0;
                bus.holding = true;
                holdRead.start();
            } else {
                bus.completeRead();
            }
        }
    }
    function completeRead() {
        bus.holding = false;
        if (bus.pendingFrame)
            bus.frame = bus.pendingFrame;
        bus.pendingFrame = null;
        if (bus.readDone) {
            const done = bus.readDone;
            bus.readDone = null;
            done(bus.frame !== null, bus.frame, bus.frame === null ? "read failed" : "");
        }
    }
    function call(method, args, cb) {
        if (method !== "lidpolicy.refresh" || read.running)
            return;
        bus.readCount++;
        bus.readDone = cb;
        read.running = true;
    }
}
QML
cat > "$tmp/imports/Ryoku/Ui/BusTopic.qml" <<'QML'
import QtQuick
import Ryoku.Ui.Singletons
Item {
    id: view
    property string topic: ""
    property var data: null
    signal updated()
    Connections {
        target: Bus
        function onFrameChanged() {
            if (view.topic === "lidpolicy") {
                view.data = Bus.frame;
                view.updated();
            }
        }
    }
    Component.onCompleted: {
        if (topic === "lidpolicy" && Bus.frame) {
            data = Bus.frame;
            updated();
        }
    }
}
QML
printf '{"keepRunningOnAc":true,"onlyWhenPluggedIn":true}\n' > "$tmp/lid.json"
cat > "$tmp/bin/ryoku-power" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
[[ "$1 $2" == "lid set" ]] || { printf 'FAIL: card bypassed shared lid state\n' >&2; exit 2; }
jq --argjson value "$4" --arg key "$3" '.[$key] = $value' "$POWER_TEST_FILE" > "$POWER_TEST_FILE.next"
mv "$POWER_TEST_FILE.next" "$POWER_TEST_FILE"
SH
cat > "$tmp/bin/ryoku-hub" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
[[ "$1 $2 $3" == "cpu set lid" ]] || exit 2
case "$4" in
    keepRunningOnAc|onlyWhenPluggedIn) ;;
    *) exit 2 ;;
esac
case "$5" in
    on) value=true ;;
    off) value=false ;;
    *) exit 2 ;;
esac
ryoku-power lid set "$4" "$value"
SH
chmod +x "$tmp/bin/ryoku-power" "$tmp/bin/ryoku-hub"
# Prevent the card's power-profile service from reaching the real session.
env -u WAYLAND_DISPLAY -u DISPLAY -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u DBUS_SESSION_BUS_ADDRESS \
    PATH="$tmp/bin:$PATH" HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/config" XDG_STATE_HOME="$tmp/state" \
    XDG_CACHE_HOME="$tmp/cache" XDG_DATA_HOME="$tmp/data" XDG_RUNTIME_DIR="$tmp/runtime" \
    POWER_TEST_FILE="$tmp/lid.json" RYOKU_REPO="$root" QT_QPA_PLATFORM=offscreen QS_DISABLE_CRASH_HANDLER=1 \
    QML_IMPORT_PATH="$tmp/imports:$root/ryoku/shell/quickshell:${QML_IMPORT_PATH:-}" \
    QML2_IMPORT_PATH="$tmp/imports:$root/ryoku/shell/quickshell:${QML2_IMPORT_PATH:-}" \
    timeout 20s qs -p "$root/tests/lid-power-card.qml" > "$tmp/output" 2>&1 || {
        grep -aE 'FAIL:|PowerCard|error:|Error:|PASS:|[Ff]ailed|[Uu]nable|[Mm]odule|qml' "$tmp/output" || true
        exit 1
    }
if grep -qa 'FAIL:' "$tmp/output" || ! grep -qa 'PASS:' "$tmp/output"; then
    grep -aE 'FAIL:|PowerCard|error:|Error:|PASS:|[Ff]ailed|[Uu]nable|[Mm]odule|qml' "$tmp/output" || true
    exit 1
fi
if ! jq -e '.keepRunningOnAc == true and .onlyWhenPluggedIn == false' "$tmp/lid.json" > /dev/null; then
    printf 'FAIL: isolated settings did not finish in Always mode\n'
    exit 1
fi
grep -a 'PASS:' "$tmp/output"
