#!/usr/bin/env bash
# A new account's dock starts with a terminal, a browser, a file manager, Settings
# and the Store, whichever of each is installed. The file manager was missing:
# the list asked for "nautilus", but the app's entry is org.gnome.Nautilus.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

tree="$work/tree"
# shellcheck source=tests/ui/probe-shell-tree.sh
. "$here/probe-shell-tree.sh"
prepare_probe_shell_tree "$repo" "$tree"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$tree/Lithic"
cp "$here/dock-starter-apps-probe.qml" "$tree/shell/probe.qml"
mkdir -p "$work"/{cfg/ryoku,state,cache,home,run}
chmod 700 "$work/run"

check() {
    local want="$1" data="$work/data" id
    shift
    rm -rf "${data:?}"
    mkdir -p "$data/applications"
    for id in "$@"; do
        printf '[Desktop Entry]\nType=Application\nName=%s\nExec=true\nIcon=x\n' "$id" >"$data/applications/$id.desktop"
    done
    env -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u WAYLAND_DISPLAY -u DISPLAY -u RYOKU_SHELL_DIR \
        HOME="$work/home" XDG_RUNTIME_DIR="$work/run" XDG_CONFIG_HOME="$work/cfg" XDG_STATE_HOME="$work/state" \
        XDG_CACHE_HOME="$work/cache" XDG_DATA_HOME="$data" XDG_DATA_DIRS="$data" \
        DBUS_SESSION_BUS_ADDRESS="unix:path=$work/no-bus" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/no-bus" \
        PIPEWIRE_REMOTE="$work/no-sound" QT_QPA_PLATFORM=offscreen DOCK_STARTER_WANT="$want" \
        QML2_IMPORT_PATH="$tree:$repo/ryoku/shell/quickshell:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}" \
        timeout 30 qs -p "$tree/shell/probe.qml" >"$work/probe.log" 2>&1 || true
    if ! grep -q DOCK-STARTER-APPS-PROBE-PASS "$work/probe.log"; then
        echo "dock-starter-apps-probe: FAILED, wanted $want" >&2
        sed -n '1,120p' "$work/probe.log" >&2
        exit 1
    fi
}

check '["kitty","chromium","org.gnome.Nautilus","ryoku-hub","ryostore"]' \
    kitty chromium org.gnome.Nautilus org.kde.dolphin ryoku-hub ryostore
check '["kitty","firefox","org.kde.dolphin","ryoku-hub"]' \
    kitty firefox chromium org.kde.dolphin ryoku-hub

echo "dock-starter-apps-probe: a new dock shows one installed app per job"
