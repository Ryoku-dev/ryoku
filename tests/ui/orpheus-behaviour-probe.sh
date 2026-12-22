#!/usr/bin/env bash
set -euo pipefail

# Runs orpheus-behaviour-probe.qml offscreen on a mirror of the shell tree. It
# gets its own runtime, config and home directories, so nothing it sends
# reaches the running desktop or its settings.

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
# shellcheck source=tests/ui/probe-shell-tree.sh
. "$here/probe-shell-tree.sh"
prepare_probe_shell_tree "$repo" "$work"
cp "$here/orpheus-behaviour-probe.qml" "$work/shell/probe.qml"

# With a card open, the bar has to sit over the backdrop that closes it. Under
# it, a click on another bar item only closed the card. The scene is a layer
# surface, which cannot open here, so this reads the order from its source.
scene="$repo/ryoku/shell/quickshell/shell/subshells/orpheus/qml/Scene.qml"
layer_z() { local z; z="$(grep -A4 "id: $1\$" "$scene" | sed -n 's/^ *z: \([0-9]*\)$/\1/p' | head -1)"; echo "${z:-0}"; }
if ! (( $(layer_z frameLayer) > $(layer_z cardDismiss) )); then
    echo "orpheus: the bar is under the card's dismiss backdrop" >&2
    exit 1
fi

plugin="${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}"
HOME="$work/home" XDG_RUNTIME_DIR="$work/xdg" XDG_CONFIG_HOME="$work/cfg" \
QML_IMPORT_PATH="$work:$plugin" QML2_IMPORT_PATH="$work:$plugin" \
QT_QPA_PLATFORM=offscreen timeout 30 qs -p "$work/shell/probe.qml" \
    >"$work/log" 2>&1 || true

if ! grep -q 'ORPHEUS-BEHAVIOUR-PROBE-PASS' "$work/log"; then
    cat "$work/log"
    exit 1
fi
echo "orpheus-behaviour-probe: rows, fields, launcher, workspaces and cards behave"
