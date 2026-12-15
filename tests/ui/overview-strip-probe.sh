#!/usr/bin/env bash
set -euo pipefail

# Runs overview-strip-probe.qml offscreen in Material and in Lithic on a mirror of the shell
# tree, with its own runtime, config and home, so nothing reaches the running desktop.

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
# shellcheck source=tests/ui/probe-shell-tree.sh
. "$here/probe-shell-tree.sh"
prepare_probe_shell_tree "$repo" "$work"
# this checkout's library, not the installed one
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/Lithic"
cp "$here/overview-strip-probe.qml" "$work/shell/probe.qml"

plugin="${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}"
for design in material lithic; do
    printf '{"theme":{"design":"%s"}}\n' "$design" >"$work/cfg/ryoku/shell.json"
    HOME="$work/home" XDG_RUNTIME_DIR="$work/xdg" XDG_CONFIG_HOME="$work/cfg" QML_XHR_ALLOW_FILE_READ=1 \
    QML_IMPORT_PATH="$work:$plugin" QML2_IMPORT_PATH="$work:$plugin" \
    QT_QPA_PLATFORM=offscreen timeout 30 qs -p "$work/shell/probe.qml" \
        >"$work/log-$design" 2>&1 || true
    if ! grep -q 'OVERVIEW-STRIP-PROBE-PASS' "$work/log-$design"; then
        cat "$work/log-$design"
        exit 1
    fi
done
echo "overview-strip-probe: the current space's dot is a pill in Material and round elsewhere"
