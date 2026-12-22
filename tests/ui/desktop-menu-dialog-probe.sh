#!/usr/bin/env bash
# Desktop right-click "Add app" never opened its dialog (#1164). The menu
# closed first, `showing` dropped for a moment, and the Overlay surface that
# hosts both unmapped, taking the dialog's window with it. Offscreen Qt keeps
# the window, so this checks the cause instead: `showing` must stay true from
# the menu closing until the dialog is open.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

mkdir -p "$work/Ryoku" "$work/menu" "$work/xdg" "$work/cfg" "$work/home"
chmod 700 "$work/xdg"
ln -s "$repo/ryoku/ui" "$work/Ryoku/Ui"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/Lithic"
cp "$repo/ryoku/shell/quickshell/shell/modules/desktop/DesktopPopupMenu.qml" "$work/menu/"
cp "$here/desktop-menu-dialog-probe.qml" "$work/probe.qml"

import_path="$work:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}"
# Fluent is the one style with a gap between rows, which a submenu has to count.
mkdir -p "$work/cfg/ryoku"
for design in lithic fluent; do
    echo "{\"theme\":{\"design\":\"$design\"}}" >"$work/cfg/ryoku/shell.json"
    XDG_RUNTIME_DIR="$work/xdg" XDG_CONFIG_HOME="$work/cfg" HOME="$work/home" QML_XHR_ALLOW_FILE_READ=1 \
        QT_QPA_PLATFORM=offscreen QML2_IMPORT_PATH="$import_path" \
        timeout 30 qs -p "$work/probe.qml" >"$work/probe.log" 2>&1 || true

    if grep -q DESKTOP-MENU-DIALOG-PROBE-FAIL "$work/probe.log" || ! grep -q DESKTOP-MENU-DIALOG-PROBE-PASS "$work/probe.log"; then
        echo "desktop-menu-dialog-probe: FAILED in $design" >&2
        sed -n '1,120p' "$work/probe.log" >&2
        exit 1
    fi
done
echo "desktop-menu-dialog-probe: the menu stays on its surface, with its submenu and its dialog"
