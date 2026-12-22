#!/usr/bin/env bash
# Loads the real WidgetSlot offscreen and clicks it.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

source "$here/probe-shell-tree.sh"
prepare_probe_shell_tree "$repo" "$work"
cp "$here/widget-tap-probe.qml" "$work/shell/probe.qml"

import_path="$work:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}"
XDG_RUNTIME_DIR="$work/xdg" XDG_CONFIG_HOME="$work/cfg" HOME="$work/home" QT_QPA_PLATFORM=offscreen \
    QML2_IMPORT_PATH="$import_path" \
    timeout 30 qs -p "$work/shell/probe.qml" >"$work/probe.log" 2>&1 || true
if ! grep -q WIDGET-TAP-PROBE-PASS "$work/probe.log"; then
    echo "widget-tap-probe: FAILED" >&2
    sed -n '1,80p' "$work/probe.log" >&2
    exit 1
fi
echo "widget-tap-probe: a click reaches the widget, a drag and a button do not"
