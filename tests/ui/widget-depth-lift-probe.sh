#!/usr/bin/env bash
# Loads the real components against a mirrored shell/ tree, the way
# center-popout-probe.sh does. Commit nothing.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

source "$here/probe-shell-tree.sh"
prepare_probe_shell_tree "$repo" "$work"

cp "$here/widget-depth-lift-probe.qml" "$work/shell/probe.qml"

import_path="$work:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}"

run_probe() {
    RYOKU_PROBE_RESTART="$1" XDG_RUNTIME_DIR="$work/xdg" XDG_CONFIG_HOME="$work/cfg" \
        HOME="$work/home" QT_QPA_PLATFORM=offscreen QML2_IMPORT_PATH="$import_path" \
        timeout 30 qs -p "$work/shell/probe.qml" >"$work/probe.log" 2>&1 || true

    if ! grep -q WIDGET-DEPTH-LIFT-PROBE-PASS "$work/probe.log"; then
        echo "widget-depth-lift-probe: FAILED" >&2
        sed -n '1,160p' "$work/probe.log" >&2
        exit 1
    fi
}

run_probe 0

# The lift the probe ended with must be the file the next shell start reads:
stage="$work/cfg/ryoku/stage.json"
if [[ ! -f "$stage" ]]; then
    echo "widget-depth-lift-probe: stage.json was never written" >&2
    exit 1
fi
grep -q '"clock"' "$stage" || { echo "widget-depth-lift-probe: clock missing from stage.json" >&2; exit 1; }
grep -q '"probe.tile"' "$stage" || { echo "widget-depth-lift-probe: plugin tile missing from stage.json" >&2; exit 1; }
if grep -q '"visualizer"' "$stage"; then
    echo "widget-depth-lift-probe: the shared visualizer key was saved in place of an instance" >&2
    exit 1
fi
grep -q '"version": 3' "$stage" || { echo "widget-depth-lift-probe: stage.json is not v3" >&2; exit 1; }
grep -q '"parallax"' "$stage" || { echo "widget-depth-lift-probe: stage.json lost the parallax section" >&2; exit 1; }

run_probe 1

echo "widget-depth-lift-probe: Depth rows gate on the cut and widget lifts survive a restart"
