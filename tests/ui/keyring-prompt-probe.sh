#!/usr/bin/env bash
# #1203: under a style with no frame menus (Orpheus, Kairos) the keyring prompt
# had no surface, so the app that asked waited for ever. The probe loads the card
# that stands in, checks a mismatch is caught, and answers it.
# Offscreen, private HOME, runtime dir and buses.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

tree="$work/tree"
# shellcheck source=tests/ui/probe-shell-tree.sh
. "$here/probe-shell-tree.sh"
prepare_probe_shell_tree "$repo" "$tree"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$tree/Lithic"
# a layer-shell window has no backend offscreen: the card's copy gets a plain
# window that takes the same layer-shell properties
rm "$tree/shell/modules/polkit"
cp -R "$repo/ryoku/shell/quickshell/shell/modules/polkit" "$tree/shell/modules/polkit"
mkdir -p "$tree/Probe" "$work/state" "$work/cache" "$work/bin"
printf 'module Probe\nProbeWindow 1.0 ProbeWindow.qml\n' >"$tree/Probe/qmldir"
cat >"$tree/Probe/ProbeWindow.qml" <<'QML'
import QtQuick
import Quickshell
FloatingWindow {
    component Edges: QtObject { property var top; property var bottom; property var left; property var right }
    property Edges anchors: Edges {}
    property var exclusionMode
    property var layer
    property var namespace
    property var keyboardFocus
}
QML
sed -i -E -e 's/\bPanelWindow \{/ProbeWindow {/; s/WlrLayershell\.(layer|namespace|keyboardFocus):/\1:/' \
    -e '0,/^import /s/^import /import Probe\nimport /' "$tree/shell/modules/polkit/KeyringPrompt.qml"
cp "$here/keyring-prompt-probe.qml" "$tree/shell/probe.qml"
printf '#!/usr/bin/env bash\nexit 0\n' >"$work/bin/ryoku-shell"
chmod +x "$work/bin/ryoku-shell"

env -u RYOKU_SHELL_DIR -u WAYLAND_DISPLAY -u DISPLAY -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET \
    HOME="$tree/home" PATH="$work/bin:$PATH" XDG_RUNTIME_DIR="$tree/xdg" XDG_CONFIG_HOME="$tree/cfg" \
    XDG_STATE_HOME="$work/state" XDG_CACHE_HOME="$work/cache" \
    DBUS_SESSION_BUS_ADDRESS="unix:path=$work/no-bus" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/no-bus" \
    PIPEWIRE_REMOTE="$work/no-sound" QT_QPA_PLATFORM=offscreen QML_XHR_ALLOW_FILE_READ=1 \
    QML2_IMPORT_PATH="$tree:$repo/ryoku/shell/quickshell:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}" \
    timeout 30 qs -p "$tree/shell/probe.qml" >"$work/probe.log" 2>&1 || true

if grep -q KEYRING-PROMPT-PROBE-FAIL "$work/probe.log" || ! grep -q KEYRING-PROMPT-PROBE-PASS "$work/probe.log"; then
    echo "keyring-prompt-probe: FAILED" >&2
    sed -n '1,120p' "$work/probe.log" >&2
    exit 1
fi
grep -q KeyringPrompt <<<"$(grep -A2 'activeAsync: Keyring.active && ShellState.surfaceHosts === 0' "$repo/ryoku/shell/quickshell/shell/ShellBody.qml")" || {
    echo "keyring-prompt-probe: ShellBody does not raise the card for a style with no frame menus" >&2
    exit 1
}
echo "keyring-prompt-probe: the keyring card shows, checks and answers"
