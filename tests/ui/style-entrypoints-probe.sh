#!/usr/bin/env bash
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/imports/Ryoku" "$work/home/.config/ryoku" "$work/run"
chmod 700 "$work/run"
ln -s "$repo/ryoku/ui" "$work/imports/Ryoku/Ui"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/imports/Lithic"
ln -s "$repo/docs/lithic/library/go" "$work/go"
printf '%s\n' '{"theme":{"design":"material","colours":"ryoku"}}' > "$work/home/.config/ryoku/shell.json"
printf '%s\n' '{"mode":"light"}' > "$work/home/.config/ryoku/matugen.json"

for entry in welcome keys-hint ryopin; do
    source="$repo/ryoku/shell/quickshell/$entry/shell.qml"
    # Carry the production environment declarations into a windowless probe.
    # Setting XHR permission in this harness would hide a missing entrypoint flag.
    sed -n '/^\/\/@ pragma /p' "$source" > "$work/probe.qml"
    cat >> "$work/probe.qml" <<'QML'
import QtQuick
import Quickshell
import Ryoku.Ui.Singletons as Ui
ShellRoot {
    Timer {
        interval: 200
        running: true
        onTriggered: {
            if (Ui.Tokens.design === "material" && Ui.StylePalette.dark === false)
                console.log("STYLE-ENTRYPOINT-PASS");
            else
                console.error("STYLE-ENTRYPOINT-FAIL", Ui.Tokens.design, Ui.StylePalette.dark);
            Qt.quit();
        }
    }
}
QML
    env -u QML_XHR_ALLOW_FILE_READ -u LITHIC_DESIGN -u LITHIC_MODE \
        HOME="$work/home" XDG_CONFIG_HOME="$work/home/.config" \
        XDG_STATE_HOME="$work/home/.local/state" XDG_DATA_HOME="$work/home/.local/share" \
        XDG_CACHE_HOME="$work/home/.cache" XDG_RUNTIME_DIR="$work/run" \
        QT_QPA_PLATFORM=offscreen QML_IMPORT_PATH="$work/imports:$HOME/.local/lib/qt6/qml" \
        QML2_IMPORT_PATH="$work/imports:$HOME/.local/lib/qt6/qml" \
        timeout 12 qs --no-color -p "$work/probe.qml" > "$work/$entry.log" 2>&1 || true
    if ! rg -q STYLE-ENTRYPOINT-PASS "$work/$entry.log"; then
        cat "$work/$entry.log"
        echo "style-entrypoints-probe: $entry did not read desktop appearance" >&2
        exit 1
    fi
    echo "style-entrypoints-probe: $entry follows Material/light from files"
done
