#!/usr/bin/env bash
# A panel closes when the keyboard goes to a window behind it while the grab is
# still up (#1293). Real FocusGrab, stub compositor bridge.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/Ryoku/Ui/Singletons" "$work/Ryoku/Wm/Hyprland" "$work/Quickshell/Wayland" "$work/run"
chmod 700 "$work/run"
cp "$here/../../ryoku/shell/quickshell/shell/components/FocusGrab.qml" "$here/tst_focus_grab.qml" "$work/"
printf 'module Ryoku.Ui.Singletons\nsingleton Wm 1.0 Wm.qml\nsingleton App 1.0 App.qml\n' >"$work/Ryoku/Ui/Singletons/qmldir"
printf 'pragma Singleton\nimport QtQuick\nQtObject { property var caps: ({}) }\n' >"$work/Ryoku/Ui/Singletons/Wm.qml"
printf 'module Ryoku.Wm.Hyprland\nFocusGrabBridge 1.0 FocusGrabBridge.qml\n' >"$work/Ryoku/Wm/Hyprland/qmldir"
printf 'import QtQuick\nQtObject { property bool active; property var windows; signal cleared() }\n' >"$work/Ryoku/Wm/Hyprland/FocusGrabBridge.qml"
printf 'module Quickshell.Wayland\nWlrKeyboardFocus 1.0 WlrKeyboardFocus.qml\n' >"$work/Quickshell/Wayland/qmldir"
printf 'import QtQuick\nQtObject { enum Focus { None, Exclusive, OnDemand } }\n' >"$work/Quickshell/Wayland/WlrKeyboardFocus.qml"
# No headless platform takes the keyboard from every window of a program, so a
# stand-in for Qt.application plays the compositor here.
printf 'pragma Singleton\nimport QtQuick\nQtObject { property bool active: true }\n' >"$work/Ryoku/Ui/Singletons/App.qml"
sed -i 's/Qt\.application/App/g' "$work/FocusGrab.qml"
# a bare qmltestrunner can be Qt 5
for runner in /usr/lib/qt6/bin/qmltestrunner qmltestrunner-qt6 qmltestrunner; do
  command -v "$runner" >/dev/null && break
done
XDG_RUNTIME_DIR="$work/run" QT_QPA_PLATFORM=offscreen timeout 60 \
  "$runner" -import "$work" -input "$work/tst_focus_grab.qml"
