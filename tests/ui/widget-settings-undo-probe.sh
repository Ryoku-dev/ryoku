#!/usr/bin/env bash
# Changes widget settings through the real provider and walks them back.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

source "$here/probe-shell-tree.sh"
prepare_probe_shell_tree "$repo" "$work"
cp "$here/widget-settings-undo-probe.qml" "$work/shell/probe.qml"

import_path="$work:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}"
XDG_RUNTIME_DIR="$work/xdg" XDG_CONFIG_HOME="$work/cfg" HOME="$work/home" QT_QPA_PLATFORM=offscreen \
    QML2_IMPORT_PATH="$import_path" \
    timeout 30 qs -p "$work/shell/probe.qml" >"$work/probe.log" 2>&1 || true
if ! grep -q WIDGET-SETTINGS-UNDO-PROBE-PASS "$work/probe.log"; then
    echo "widget-settings-undo-probe: FAILED" >&2
    sed -n '1,80p' "$work/probe.log" >&2
    exit 1
fi
echo "widget-settings-undo-probe: each settings change in the editor is one undo step"
