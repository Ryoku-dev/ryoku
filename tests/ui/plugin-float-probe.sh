#!/usr/bin/env bash
# plugin-float-probe: a pop-out plugin opens with `ryoku-shell plugin <id>` under
# a style that mounts no frame menus (#1162). Drives the real PluginFloatHost
# through the ShellState surface bus with a fixture plugin: the request opens
# it, loads its service and content, a second request closes it, a disabled or
# unknown id stays shut, and a mounted frame host keeps the request for itself.
# Offscreen, private HOME, runtime dir and buses. Commit nothing.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

source "$here/probe-shell-tree.sh"
prepare_probe_shell_tree "$repo" "$work"
ln -s "$repo/ryoku/shell/quickshell/plugins/kit" "$work/Ryoku/PluginKit"
# a layer-shell window has no backend offscreen: the host's copy gets a plain
# window that takes the same layer-shell properties
rm "$work/shell/modules/bar"
cp -R "$repo/ryoku/shell/quickshell/shell/modules/bar" "$work/shell/modules/bar"
mkdir -p "$work/Probe"
printf 'module Probe\nProbeWindow 1.0 ProbeWindow.qml\n' >"$work/Probe/qmldir"
cat >"$work/Probe/ProbeWindow.qml" <<'QML'
import QtQuick
import Quickshell
FloatingWindow {
    component Edges: QtObject { property var top; property var bottom; property var left; property var right }
    property Edges anchors: Edges {}
    property var exclusionMode
    property var exclusiveZone
    property var layer
    property var namespace
    property var keyboardFocus
}
QML
sed -i -E -e 's/\bPanelWindow \{/ProbeWindow {/; s/WlrLayershell\.(layer|namespace|keyboardFocus):/\1:/' \
    -e '0,/^import /s/^import /import Probe\nimport /' "$work/shell/modules/bar/PluginFloatHost.qml"
cp "$here/plugin-float-probe.qml" "$work/shell/probe.qml"

mkdir -p "$work/plugins/fixture/content" "$work/plugins/fixture/service"
cat >"$work/plugins/fixture/manifest.json" <<'JSON'
{ "id": "fixture", "name": "Fixture", "version": "1.0.0",
  "entryPoints": { "main": "service/Main.qml", "content": "content/Widget.qml" },
  "hosts": ["framePopout"],
  "defaults": { "host": "framePopout", "framePopout": { "edge": "bottom", "align": "center" } } }
JSON
printf 'import QtQuick\nQtObject { property var pluginApi; readonly property string marker: "service-up"; property bool shown; property real budget }\n' \
    >"$work/plugins/fixture/service/Main.qml"
printf 'import QtQuick\nItem { property var pluginApi; property string density; property real s: 1; property real widthBudget; property bool active; implicitWidth: 300; implicitHeight: 160; onActiveChanged: if (active) { pluginApi.mainInstance.shown = true; pluginApi.mainInstance.budget = widthBudget } }\n' \
    >"$work/plugins/fixture/content/Widget.qml"
cp -R "$work/plugins/fixture" "$work/plugins/off"
sed -i 's/"fixture"/"off"/g' "$work/plugins/off/manifest.json"
cat >"$work/cfg/ryoku/plugins.json" <<'JSON'
{ "fixture": { "enabled": true, "host": "framePopout",
  "framePopout": { "edge": "bottom", "align": "center" }, "settings": {} },
  "off": { "enabled": false, "host": "framePopout", "settings": {} } }
JSON

# nothing here may reach the machine: no session or system bus, and every
# command that could touch services, packages or privileges is a stub
mkdir -p "$work/stub"
for c in systemctl loginctl pacman pacman-key gpg sudo pkexec ryoku ryoku-shell hyprctl niri busctl dbus-send gdbus notify-send; do
    printf '#!/bin/sh\necho "stub: %s $*" >>"%s/stub.log"\nexit 1\n' "$c" "$work" >"$work/stub/$c"
    chmod +x "$work/stub/$c"
done

export QML2_IMPORT_PATH="$work:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}"
export PATH="$work/stub:$PATH" HOME="$work/home" QT_QPA_PLATFORM=offscreen \
    XDG_RUNTIME_DIR="$work/xdg" XDG_CONFIG_HOME="$work/cfg" XDG_DATA_HOME="$work/data" \
    XDG_STATE_HOME="$work/state" XDG_CACHE_HOME="$work/cache" \
    DBUS_SESSION_BUS_ADDRESS="unix:path=$work/none" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/none"
RYOKU_SHELL_DIR="$repo/ryoku/shell" RYOSTORE_PLUGINS_DIR="$work/plugins" \
    timeout 15 qs -p "$work/shell/probe.qml" >"$work/probe.log" 2>&1 || true

if ! grep -q PLUGIN-FLOAT-PASS "$work/probe.log"; then
    echo "plugin-float-probe: FAILED" >&2
    sed -n '1,120p' "$work/probe.log" >&2
    exit 1
fi
echo "plugin-float-probe: a pop-out plugin opens and closes by command with no frame host, and stands down for one"
