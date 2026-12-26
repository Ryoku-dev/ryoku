#!/usr/bin/env bash
# window-blur-probe: the real WindowBlur service decides from the user's
# desktop.json whether windows blur from a kept picture, which pins the
# visualizer to the desktop. Each case is written the way the Hub writes it (and
# in place, by hand) and read back through the service. Offscreen, private HOME,
# runtime dir and buses. Commit nothing.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

source "$here/probe-shell-tree.sh"
prepare_probe_shell_tree "$repo" "$work"
# capabilities the probe can set, as a compositor switch would
cat >"$work/Ryoku/Ui/Singletons/Wm.qml" <<'QML'
pragma Singleton
import Quickshell
Singleton {
    property var caps: ({ cachedWindowBlur: true })
}
QML
cp "$here/window-blur-probe.qml" "$work/shell/probe.qml"

export QML2_IMPORT_PATH="$work:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}"
export HOME="$work/home" QT_QPA_PLATFORM=offscreen XDG_RUNTIME_DIR="$work/xdg" \
    XDG_CONFIG_HOME="$work/cfg" XDG_STATE_HOME="$work/state" XDG_CACHE_HOME="$work/cache" \
    DBUS_SESSION_BUS_ADDRESS="unix:path=$work/none" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/none" \
    PIPEWIRE_REMOTE="$work/none"
env -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u WAYLAND_DISPLAY -u DISPLAY \
    timeout 90 qs -p "$work/shell/probe.qml" >"$work/probe.log" 2>&1 || true

if ! grep -q WINDOW-BLUR-PASS "$work/probe.log"; then
    echo "window-blur-probe: FAILED" >&2
    grep -E 'WINDOW-BLUR|ERROR|WARN' "$work/probe.log" | head -40 >&2
    exit 1
fi
grep -oE 'WINDOW-BLUR-PASS.*' "$work/probe.log"
