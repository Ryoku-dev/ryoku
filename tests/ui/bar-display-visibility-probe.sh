#!/usr/bin/env bash
# The per-display bar toggle in Ryoku Settings was ignored by every bar style
# hosted on each screen (Orpheus, Kairos): bar/Frame.qml never asked Tokens.
# Stage 1 loads the real Frame.qml with stand-in Shells, ShellState and Tokens
# on two fake screens. Stage 2 loads the real shipped Scenes under a private
# two-output weston and checks IPC requests skip a screen whose bar is off.
# No live shell or settings file is involved.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
inner=""
outer=""
trap 'kill ${inner:-} ${outer:-} 2>/dev/null || true; rm -rf "$work"' EXIT

mkdir -p "$work/frame" "$work/Ryoku/Ui/Singletons" "$work/shell/services" "$work/xdg" "$work/cfg" "$work/home"
chmod 700 "$work/xdg"
cp "$repo/ryoku/shell/quickshell/shell/modules/bar/Frame.qml" "$work/frame/"
cp "$here/bar-display-visibility-probe.qml" "$work/probe.qml"

cat >"$work/Ryoku/Ui/Singletons/qmldir" <<'QMLDIR'
module Ryoku.Ui.Singletons
singleton Tokens Tokens.qml
QMLDIR
cat >"$work/Ryoku/Ui/Singletons/Tokens.qml" <<'QML'
pragma Singleton
import QtQuick
QtObject {
    property var barVisibility: ({ "DP-2": false })
    function barEnabledFor(name) {
        var v = (name && barVisibility) ? barVisibility[name] : undefined;
        return v !== false;
    }
}
QML
cat >"$work/shell/services/qmldir" <<'QMLDIR'
module shell.services
singleton Shells Shells.qml
singleton ShellState ShellState.qml
QMLDIR
cat >"$work/shell/services/ShellState.qml" <<'QML'
pragma Singleton
import QtQuick
QtObject {
    property var screens: [{ name: "DP-1" }, { name: "DP-2" }]
}
QML
cat >"$work/shell/services/Shells.qml" <<QML
pragma Singleton
import QtQuick
QtObject {
    property bool activePending: false
    property bool pendingExpired: false
    property url fallbackEntry: ""
    property string fallbackId: ""
    property var fallbackItem: ({})
    property string active: "probe"
    property bool primaryHosted: false
    property url activeEntry: "file://$work/scene.qml"
    property var scenes: []
    function markBroken(id) { console.log("BAR-DISPLAY-VISIBILITY-PROBE-FAIL: scene broke"); }
}
QML
cat >"$work/scene.qml" <<'QML'
import QtQuick
import Quickshell
import shell.services
Scope {
    id: scene
    property var modelData
    Component.onCompleted: Shells.scenes = Shells.scenes.concat([scene.modelData.name])
    Component.onDestruction: {
        const i = Shells.scenes.indexOf(scene.modelData.name);
        if (i >= 0) Shells.scenes = Shells.scenes.slice(0, i).concat(Shells.scenes.slice(i + 1));
    }
}
QML

XDG_RUNTIME_DIR="$work/xdg" XDG_CONFIG_HOME="$work/cfg" HOME="$work/home" \
    QT_QPA_PLATFORM=offscreen QML2_IMPORT_PATH="$work" QML_IMPORT_PATH="$work" \
    timeout 30 qs -p "$work/probe.qml" >"$work/probe.log" 2>&1 || true

if grep -q BAR-DISPLAY-VISIBILITY-PROBE-FAIL "$work/probe.log" || ! grep -q BAR-DISPLAY-VISIBILITY-PROBE-PASS "$work/probe.log"; then
    echo "bar-display-visibility-probe: FAILED" >&2
    cat "$work/probe.log" >&2
    exit 1
fi

# Stage 2: the full Scenes need a real Wayland session (Quickshell aborts on
# WindowManager offscreen), so they run under a private headless weston with a
# nested two-output weston. Nothing here may reach the live daemon or bus.
tree="$work/tree"
# shellcheck source=tests/ui/probe-shell-tree.sh
. "$here/probe-shell-tree.sh"
prepare_probe_shell_tree "$repo" "$tree"
cp "$repo/ryoku/ui/Singletons/Wm.qml" "$tree/Ryoku/Ui/Singletons/Wm.qml"
cp "$here/bar-display-visibility-probe-scenes.qml" "$tree/shell/probe-scenes.qml"

mkdir -p "$work/bin" "$work/run" "$work/state" "$work/cache" "$work/data"
chmod 700 "$work/run"
for tool in ryoku ryoku-hub ryoku-shell ryoku-kit ryogami ryostore ryostage ryoku-ryoni ryoku-ryoni-engine nmcli bluetoothctl pactl; do
    printf '#!/usr/bin/env bash\nexit 0\n' >"$work/bin/$tool"
    chmod +x "$work/bin/$tool"
done

XDG_RUNTIME_DIR="$work/run" weston --backend=headless --renderer=gl --socket=barvis-outer \
    --width=1600 --height=900 --idle-time=0 >"$work/outer.log" 2>&1 &
outer=$!
for _ in {1..50}; do [[ -S $work/run/barvis-outer ]] && break; sleep 0.1; done
XDG_RUNTIME_DIR="$work/run" WAYLAND_DISPLAY=barvis-outer weston --backend=wayland \
    --output-count=2 --socket=barvis --idle-time=0 >"$work/inner.log" 2>&1 &
inner=$!
for _ in {1..50}; do [[ -S $work/run/barvis ]] && break; sleep 0.1; done

plugin="${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}"
env -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u DISPLAY -u RYOKU_SHELL_DIR \
    HOME="$work/home" PATH="$work/bin:$PATH" XDG_RUNTIME_DIR="$work/run" \
    XDG_CONFIG_HOME="$work/cfg" XDG_STATE_HOME="$work/state" XDG_CACHE_HOME="$work/cache" \
    XDG_DATA_HOME="$work/data" \
    DBUS_SESSION_BUS_ADDRESS="unix:path=$work/no-bus" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/no-bus" \
    PIPEWIRE_REMOTE="$work/no-sound" \
    WAYLAND_DISPLAY=barvis QT_QPA_PLATFORM=wayland QT_WAYLAND_DISABLE_WINDOWDECORATION=1 \
    QML_XHR_ALLOW_FILE_READ=1 \
    QML2_IMPORT_PATH="$tree:$repo/ryoku/shell/quickshell:$plugin" \
    timeout 60 qs -p "$tree/shell/probe-scenes.qml" >"$work/scenes.log" 2>&1 || true
kill ${inner:-} ${outer:-} 2>/dev/null || true
inner=""
outer=""

if grep -q BAR-DISPLAY-VISIBILITY-PROBE-FAIL "$work/scenes.log" || ! grep -q BAR-DISPLAY-VISIBILITY-PROBE-PASS "$work/scenes.log"; then
    echo "bar-display-visibility-probe: FAILED (scene routing)" >&2
    sed -n '1,120p' "$work/scenes.log" >&2
    exit 1
fi
echo "bar-display-visibility-probe: the per-display bar toggle reaches each-hosted styles, keeps the primary host and routes scene requests to a bar-on screen"
