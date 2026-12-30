#!/usr/bin/env bash
# After two wrong passwords the window took no third one, because the retry
# carried the very same error text and the daemon's busy flag never dropped.
# The probe drives the real Polkit service and PolkitPrompt with the frames the
# daemon pushes and answers a third time, and checks that PAM's system lines
# reach another shell's window ahead of the request instead of in a second field.
# Also checks keyboard scrolling in the update prompt. Runs offscreen with a
# private HOME, runtime dir and buses.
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
for module in polkit confirm; do
    rm "$tree/shell/modules/$module"
    cp -R "$repo/ryoku/shell/quickshell/shell/modules/$module" "$tree/shell/modules/$module"
done
mkdir -p "$tree/Probe" "$work/state" "$work/cache" "$work/bin"
printf 'module Probe\nProbeWindow 1.0 ProbeWindow.qml\n' >"$tree/Probe/qmldir"
cat >"$tree/Probe/ProbeWindow.qml" <<'QML'
import QtQuick
import Quickshell
FloatingWindow {
    implicitWidth: 1024
    implicitHeight: 600
    component Edges: QtObject { property var top; property var bottom; property var left; property var right }
    property Edges anchors: Edges {}
    property var exclusionMode
    property var layer
    property var namespace
    property var keyboardFocus
}
QML
sed -i -E -e 's/\bPanelWindow \{/ProbeWindow {/; s/WlrLayershell\.(layer|namespace|keyboardFocus):/\1:/' \
    -e '0,/^import /s/^import /import Probe\nimport /' \
    "$tree/shell/modules/polkit/PolkitPrompt.qml" "$tree/shell/modules/confirm/RyokuConfirmationDialog.qml"
cp "$here/polkit-prompt-probe.qml" "$tree/shell/probe.qml"
printf '#!/usr/bin/env bash\nexit 0\n' >"$work/bin/ryoku-shell"
chmod +x "$work/bin/ryoku-shell"

env -u RYOKU_SHELL_DIR -u WAYLAND_DISPLAY -u DISPLAY -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET \
    HOME="$tree/home" PATH="$work/bin:$PATH" XDG_RUNTIME_DIR="$tree/xdg" XDG_CONFIG_HOME="$tree/cfg" \
    XDG_STATE_HOME="$work/state" XDG_CACHE_HOME="$work/cache" \
    DBUS_SESSION_BUS_ADDRESS="unix:path=$work/no-bus" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/no-bus" \
    PIPEWIRE_REMOTE="$work/no-sound" QT_QPA_PLATFORM=offscreen QML_XHR_ALLOW_FILE_READ=1 \
    QML2_IMPORT_PATH="$tree:$repo/ryoku/shell/quickshell:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}" \
    timeout 30 qs -p "$tree/shell/probe.qml" >"$work/probe.log" 2>&1 || true

if grep -q POLKIT-PROMPT-PROBE-FAIL "$work/probe.log" || ! grep -q POLKIT-PROMPT-PROBE-PASS "$work/probe.log"; then
    echo "polkit-prompt-probe: FAILED" >&2
    sed -n '1,120p' "$work/probe.log" >&2
    exit 1
fi
echo "polkit-prompt-probe: the password window keeps taking answers and the update list scrolls by keyboard"
