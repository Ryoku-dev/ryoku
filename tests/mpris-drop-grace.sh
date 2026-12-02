#!/usr/bin/env bash
# MprisSelect read the live MPRIS state with no smoothing, so the browser's brief
# Stopped/empty-metadata gap between videos dropped the player and collapsed the
# bar to the idle note. The fake bus below publishes that gap, a quick next
# track and a real disappearance, so the held player and its drop grace are
# exercised without a browser or a session D-Bus.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/imports/FakeMpris" "$tmp/config" "$tmp/runtime"
chmod 700 "$tmp/runtime"
# The C++ MprisPlaybackState enum is stood in for by a QML singleton with
# lowercase properties; only the import and the enum tokens are rewritten.
sed -e 's/^import Quickshell.Services.Mpris$/import FakeMpris/' \
    -e 's/MprisPlaybackState\.Stopped/FakeState.stopped/g' \
    -e 's/MprisPlaybackState\.Playing/FakeState.playing/g' \
    -e 's/MprisPlaybackState\.Paused/FakeState.paused/g' \
  "$root/ryoku/shell/quickshell/shell/modules/bar/barstyles/qsbar/modules/MprisSelect.qml" \
  >"$tmp/MprisSelect.qml"
cp "$root/tests/mpris-drop-grace.qml" "$tmp/shell.qml"

cat >"$tmp/imports/FakeMpris/qmldir" <<'EOF'
module FakeMpris
singleton Mpris 1.0 Mpris.qml
singleton FakeState 1.0 FakeState.qml
EOF
cat >"$tmp/imports/FakeMpris/FakeState.qml" <<'EOF'
pragma Singleton
import QtQuick
QtObject {
    readonly property int stopped: 0
    readonly property int playing: 1
    readonly property int paused: 2
}
EOF
cat >"$tmp/imports/FakeMpris/Mpris.qml" <<'EOF'
pragma Singleton
import QtQuick
QtObject {
    property QtObject players: QtObject {
        property var values: []
    }
}
EOF

env -u WAYLAND_DISPLAY -u DISPLAY -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET \
    XDG_CONFIG_HOME="$tmp/config" XDG_RUNTIME_DIR="$tmp/runtime" \
    QT_QPA_PLATFORM=offscreen QS_DISABLE_CRASH_HANDLER=1 \
    QML_IMPORT_PATH="$tmp/imports" QML2_IMPORT_PATH="$tmp/imports" \
    timeout 40s qs -p "$tmp/shell.qml" >"$tmp/output" 2>&1 || {
    cat "$tmp/output"
    exit 1
}
if grep -q 'FAIL:' "$tmp/output" || ! grep -q 'PASS: mpris widget no longer collapses on a browser track change' "$tmp/output"; then
    cat "$tmp/output"
    exit 1
fi
grep 'PASS:' "$tmp/output"
