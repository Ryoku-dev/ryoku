#!/usr/bin/env bash
# Loads the resting Kairos status row offscreen.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

source "$here/probe-shell-tree.sh"
prepare_probe_shell_tree "$repo" "$work"
cp "$here/kairos-rest-status-probe.qml" "$work/shell/probe.qml"

import_path="$work:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}"
XDG_RUNTIME_DIR="$work/xdg" XDG_CONFIG_HOME="$work/cfg" HOME="$work/home" QT_QPA_PLATFORM=offscreen \
    QML2_IMPORT_PATH="$import_path" \
    timeout 30 qs -p "$work/shell/probe.qml" >"$work/probe.log" 2>&1 || true
if ! grep -q KAIROS-REST-STATUS-PROBE-PASS "$work/probe.log"; then
    echo "kairos-rest-status-probe: FAILED" >&2
    sed -n '1,80p' "$work/probe.log" >&2
    exit 1
fi
echo "kairos-rest-status-probe: network, sound and battery show at rest"
