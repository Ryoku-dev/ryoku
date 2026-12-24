#!/usr/bin/env bash
# notifications.screen picks the outputs that draw a notification card. This
# drives the shell's own notification server on a private session bus, with two
# offscreen outputs, and reads back which output's card column draws what:
# "focused" keeps each card where it arrived, an output that is unknown or not
# connected means every output, and no card is ever on none.
#
#   bash tests/notification-screen.sh
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/imports/Ryoku" "$tmp/imports/Probe" "$tmp/bin" "$tmp/home" "$tmp/config/ryoku" "$tmp/state" "$tmp/cache" "$tmp/data" "$tmp/runtime"
chmod 700 "$tmp/runtime"
cp -R "$root/ryoku/ui" "$tmp/imports/Ryoku/Ui"
ln -s "$root/ryoku/shell/framebars" "$tmp/imports/Ryoku/FrameBars"
ln -s "$root/docs/lithic/library/qml/Lithic" "$tmp/imports/Lithic"
ln -s "$root/docs/lithic/library/go" "$tmp/go"
cp -a "$root/ryoku/shell/quickshell/shell" "$tmp/imports/shell"
# No compositor behind the offscreen platform: the test says which output has focus.
cat > "$tmp/imports/Ryoku/Ui/Singletons/Wm.qml" <<'EOF'
pragma Singleton
import Quickshell

Singleton {
    property string focusedOutput: ""
    function outputHasFullscreen(name) { return false; }
}
EOF
# A layer-shell window does not map offscreen, so the card column becomes a plain
# window that joins the list the test reads (as tests/ui/shell-style-faults.sh).
printf 'module Probe\nProbeWindow 1.0 ProbeWindow.qml\nsingleton Windows 1.0 Windows.qml\n' > "$tmp/imports/Probe/qmldir"
cat > "$tmp/imports/Probe/Windows.qml" <<'EOF'
pragma Singleton
import QtQuick
QtObject { property var open: [] }
EOF
cat > "$tmp/imports/Probe/ProbeWindow.qml" <<'EOF'
import QtQuick
import Quickshell

FloatingWindow {
    id: window
    default property alias body: page.data
    readonly property alias page: page
    Item { id: page; anchors.fill: parent }
    component Edges: QtObject {
        property var top
        property var bottom
        property var left
        property var right
    }
    property Edges anchors: Edges {}
    property Edges margins: Edges {}
    property var exclusionMode
    property var exclusiveZone
    property var layer
    property var namespace
    property var keyboardFocus
    Component.onCompleted: Windows.open = Windows.open.concat([window])
    Component.onDestruction: Windows.open = Windows.open.filter(other => other !== window)
}
EOF
sed -i -E -e 's/\bPanelWindow \{/ProbeWindow {/; s/WlrLayershell\.(layer|namespace|keyboardFocus):/\1:/' \
    -e '0,/^import /s/^import /import Probe\nimport /' "$tmp/imports/shell/modules/notifications/NotificationColumn.qml"
cp "$root/tests/notification-screen.qml" "$tmp/imports/shell/probe.qml"
cat > "$tmp/screens.json" <<'EOF'
{"screens": [
  {"name": "DP-1", "x": 0, "y": 0, "width": 1920, "height": 1080, "logicalDpi": 96, "dpr": 1},
  {"name": "HDMI-A-1", "x": 1920, "y": 0, "width": 1920, "height": 1080, "logicalDpi": 96, "dpr": 1}
]}
EOF
printf '{"notifications": {"screen": "focused", "notification_position": "Right", "critical_bypass_dnd": true}}\n' \
    > "$tmp/config/ryoku/shell.json"
# The chime would ask the daemon to play; nothing here needs the sound.
printf '#!/bin/sh\nexit 0\n' > "$tmp/bin/ryoku-shell"
chmod +x "$tmp/bin/ryoku-shell"
# A bus of its own with no service files, so no installed notification daemon
# is activated in place of the server under test.
cat > "$tmp/bus.conf" <<EOF
<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN"
 "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
<busconfig>
  <type>session</type>
  <listen>unix:dir=$tmp/runtime</listen>
  <policy context="default">
    <allow send_destination="*" eavesdrop="true"/>
    <allow eavesdrop="true"/>
    <allow own="*"/>
  </policy>
</busconfig>
EOF
env -u WAYLAND_DISPLAY -u DISPLAY -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u DBUS_SESSION_BUS_ADDRESS \
    PATH="$tmp/bin:$PATH" HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/config" XDG_STATE_HOME="$tmp/state" \
    XDG_CACHE_HOME="$tmp/cache" XDG_DATA_HOME="$tmp/data" XDG_RUNTIME_DIR="$tmp/runtime" \
    QT_QPA_PLATFORM="offscreen:configfile=$tmp/screens.json" QS_DISABLE_CRASH_HANDLER=1 \
    QT_LOGGING_RULES="qml.debug=true" \
    QML_IMPORT_PATH="$tmp/imports:${QML_IMPORT_PATH:-}" \
    QML2_IMPORT_PATH="$tmp/imports:${QML2_IMPORT_PATH:-}" \
    timeout 120s dbus-run-session --config-file="$tmp/bus.conf" -- qs -p "$tmp/imports/shell/probe.qml" > "$tmp/output" 2>&1 || {
        grep -a 'PASS:\|FAIL:' "$tmp/output" || true
        tail -20 "$tmp/output"
        exit 1
    }
if grep -qa 'FAIL:' "$tmp/output" || ! grep -qa 'PASS: done' "$tmp/output"; then
    grep -a 'PASS:\|FAIL:' "$tmp/output" || tail -20 "$tmp/output"
    exit 1
fi
grep -a 'PASS:' "$tmp/output"
