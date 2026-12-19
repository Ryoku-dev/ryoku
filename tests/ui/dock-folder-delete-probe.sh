#!/usr/bin/env bash
# #1164 (dock half): creating then deleting a desktop folder must not hide the
# dock. The rename dialog lifts the desktop's opaque wallpaper surface to Top and
# back to Bottom; a layer change re-maps a surface to the top of its layer, so the
# desktop can land above the dock and cover it. The probe drives the real
# create+delete flow on the real Desktop and UniversalDockHost and models the
# compositor's layer ordering, requiring the dock to stay above the desktop.
# Needs a real Wayland session for PanelWindow, so it runs under a private nested
# weston (headless outer + wayland-backend inner), like bar-display-visibility-probe.
# Nothing here reaches the live shell, daemon or config.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
inner=""
outer=""
trap 'kill ${inner:-} ${outer:-} 2>/dev/null || true; rm -rf "$work"' EXIT

tree="$work/tree"
# shellcheck source=tests/ui/probe-shell-tree.sh
. "$here/probe-shell-tree.sh"
prepare_probe_shell_tree "$repo" "$tree"
ln -s "$repo/ryoku/shell/quickshell/stage" "$tree/stage"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$tree/Lithic"
cp "$repo/ryoku/ui/Singletons/Wm.qml" "$tree/Ryoku/Ui/Singletons/Wm.qml"
cp "$here/dock-folder-delete-probe.qml" "$tree/shell/probe.qml"

mkdir -p "$work/cfg/ryoku" "$work/state" "$work/cache" "$work/data" "$work/home" "$work/run" "$work/bin"
chmod 700 "$work/run"
for tool in ryoku ryoku-hub ryoku-shell ryoku-kit ryogami ryostore ryostage ryoku-ryoni ryoku-ryoni-engine nmcli bluetoothctl pactl; do
    printf '#!/usr/bin/env bash\nexit 0\n' >"$work/bin/$tool"
    chmod +x "$work/bin/$tool"
done
cat >"$work/cfg/ryoku/shell.json" <<'JSON'
{ "dock": { "enabled": true, "design": "ryoku", "autohide": false, "pinned": [] } }
JSON

XDG_RUNTIME_DIR="$work/run" weston --backend=headless --renderer=gl --socket=dfd-outer \
    --width=1920 --height=1080 --idle-time=0 >"$work/outer.log" 2>&1 &
outer=$!
for _ in $(seq 1 50); do [[ -S $work/run/dfd-outer ]] && break; sleep 0.1; done
XDG_RUNTIME_DIR="$work/run" WAYLAND_DISPLAY=dfd-outer weston --backend=wayland --output-count=1 \
    --socket=dfd --idle-time=0 >"$work/inner.log" 2>&1 &
inner=$!
for _ in $(seq 1 50); do [[ -S $work/run/dfd ]] && break; sleep 0.1; done
sleep 1

plugin="${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}"
env -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u DISPLAY -u RYOKU_SHELL_DIR \
    HOME="$work/home" PATH="$work/bin:$PATH" XDG_RUNTIME_DIR="$work/run" \
    XDG_CONFIG_HOME="$work/cfg" XDG_STATE_HOME="$work/state" XDG_CACHE_HOME="$work/cache" \
    XDG_DATA_HOME="$work/data" \
    DBUS_SESSION_BUS_ADDRESS="unix:path=$work/no-bus" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/no-bus" \
    PIPEWIRE_REMOTE="$work/no-sound" \
    WAYLAND_DISPLAY=dfd QT_QPA_PLATFORM=wayland QT_WAYLAND_DISABLE_WINDOWDECORATION=1 \
    QML_XHR_ALLOW_FILE_READ=1 \
    QML2_IMPORT_PATH="$tree:$repo/ryoku/shell/quickshell:$plugin" \
    timeout 60 qs -p "$tree/shell/probe.qml" >"$work/probe.log" 2>&1 || true
kill ${inner:-} ${outer:-} 2>/dev/null || true
inner=""
outer=""

if grep -q DOCK-FOLDER-DELETE-PROBE-FAIL "$work/probe.log" || ! grep -q DOCK-FOLDER-DELETE-PROBE-PASS "$work/probe.log"; then
    echo "dock-folder-delete-probe: FAILED" >&2
    sed -n '1,120p' "$work/probe.log" >&2
    exit 1
fi
echo "dock-folder-delete-probe: the dock stays above the desktop across create+delete folder"