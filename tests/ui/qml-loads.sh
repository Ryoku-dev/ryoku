#!/usr/bin/env bash
# Every QML file of the shell and Settings must load. One missing property in a file nobody
# opens still takes the whole shell down, because the shell compiles its tree at start.
# qml-loads.sh [dir...] also compiles the QML under those folders against the shell, for
# store shells and plugins. Needs weston, like shell-style-faults.sh.
# RYOKU_TEST_QML_PLUGINS names a plugin build to load instead of the installed one,
# for a change that adds to the plugin and its QML together.
set -euo pipefail
# The probes report through console.log, which is debug output; Fedora's
# qtlogging.ini turns all debug output off, so every probe looked silent there.
export QT_LOGGING_RULES="qml.debug=true${QT_LOGGING_RULES:+;$QT_LOGGING_RULES}"

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
work="$(mktemp -d)"
weston=
trap '[[ -z $weston ]] || kill "$weston" 2>/dev/null || true; rm -rf "$work"' EXIT

mkdir -p "$work/qml/Ryoku" "$work/run" "$work/home" "$work/quickshell"
chmod 700 "$work/run"
ln -s "$repo/ryoku/ui" "$work/qml/Ryoku/Ui"
ln -s "$repo/ryoku/shell/framebars" "$work/qml/Ryoku/FrameBars"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/qml/Lithic"
ln -s "$repo/docs/lithic/library/go" "$work/go"
cp -a "$repo/ryoku/shell/quickshell/." "$work/quickshell/"
cp -a "$repo/ryoku/hub/quickshell" "$work/quickshell/hub"

XDG_RUNTIME_DIR="$work/run" weston --backend=headless --renderer=gl --socket=probe --idle-time=0 >"$work/weston.log" 2>&1 &
weston=$!
for _ in {1..50}; do [[ -S $work/run/probe ]] && break; sleep 0.1; done

failed=0
check() { # check <config> [extra dir...]
    local config=$1 root="$work/quickshell/$1"
    shift
    cp "$here/qml-loads.qml" "$root/qml-loads.qml"
    find "$root" "$@" -name '*.qml' -not -name qml-loads.qml >"$work/$config.files"
    env -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u DISPLAY \
    HOME="$work/home" XDG_RUNTIME_DIR="$work/run" XDG_CONFIG_HOME="$work/home/config" \
    XDG_STATE_HOME="$work/home/state" XDG_CACHE_HOME="$work/home/cache" \
    DBUS_SESSION_BUS_ADDRESS="unix:path=$work/no-bus" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/no-bus" \
    PIPEWIRE_REMOTE="$work/no-sound" WAYLAND_DISPLAY=probe QT_QPA_PLATFORM=wayland QML_LOADS_LIST="$work/$config.files" \
    QML2_IMPORT_PATH="$work/qml:$work/quickshell:${RYOKU_TEST_QML_PLUGINS:-$HOME/.local/lib/qt6/qml}" \
        timeout 300 qs -p "$root/qml-loads.qml" --no-color >"$work/$config.log" 2>&1 || true
    if ! grep -q "QML-LOADS-DONE" "$work/$config.log"; then
        echo "qml-loads: $config did not finish"
        tail -20 "$work/$config.log"
        failed=1
    elif grep -q "QML-LOADS-FAULT" "$work/$config.log"; then
        grep -oE "QML-LOADS-FAULT .*" "$work/$config.log" | sed "s|file://$work/quickshell/||"
        failed=1
    fi
}

# the Stage Editor and ryoshot load inside the shell, with its own root
check shell "$work/quickshell/stage" "$@"
for config in hub ryoshot ryopin welcome keys-hint reload-cover; do check "$config"; done

((failed == 0)) || exit 1
echo "qml-loads: every file loads"
