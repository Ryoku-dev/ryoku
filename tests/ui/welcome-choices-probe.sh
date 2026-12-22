#!/usr/bin/env bash
# What the first-run tour's choices ask for. Colours wrote only a mirror in shell.json, so the
# next wallpaper undid them. A subshell changed only the bar and left the other one's launcher.
# An account from before the tour's own wallpaper saw a nearly empty page. And its recordings stayed still: told to play before they had a file, they never started.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

mkdir -p "$work"/{bin,cfg/ryoku,state,cache,home,run,data}
chmod 700 "$work/run"
mkdir -p "$work/home/Pictures/Wallpapers"
touch "$work/home/Pictures/Wallpapers"/{a,b,c,d,e,wallhaven-yqv2wx}.webp
cmp "$repo/ryoku/assets/rices/default/farnese-atlas.webp" "$repo/ryoku/shell/quickshell/welcome/art/farnese-atlas.webp"
cp -R "$repo/ryoku/shell/quickshell/welcome" "$work/welcome"
cp "$here/welcome-choices-probe.qml" "$work/welcome/probe.qml"
printf '#!/bin/sh\necho "$*" >>"%s/asked"\n' "$work" >"$work/bin/ryogami"
chmod +x "$work/bin/ryogami"

env -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u WAYLAND_DISPLAY -u DISPLAY -u RYOKU_SHELL_DIR \
    PATH="$work/bin:$PATH" \
    HOME="$work/home" XDG_RUNTIME_DIR="$work/run" XDG_CONFIG_HOME="$work/cfg" XDG_STATE_HOME="$work/state" \
    XDG_CACHE_HOME="$work/cache" XDG_DATA_HOME="$work/data" \
    DBUS_SESSION_BUS_ADDRESS="unix:path=$work/no-bus" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/no-bus" \
    QT_QPA_PLATFORM=offscreen PROBE_CLIP="$repo/ryoku/shell/quickshell/shell/subshells/kairos/preview.webm" \
    QML2_IMPORT_PATH="$repo/docs/lithic/library/qml:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}" \
    timeout 30 qs -p "$work/welcome/probe.qml" >"$work/probe.log" 2>&1 || true

for asked in "settings set theme.policy ryoku" "wallpaper set /pictures/one.webp" \
    "wallpaper import $work/welcome/art/farnese-atlas.webp"; do
    if ! grep -qx "$asked" "$work/asked" 2>/dev/null; then
        echo "welcome-choices-probe: FAILED, Ryogami was never asked: $asked" >&2
        sed -n '1,60p' "$work/probe.log" >&2
        exit 1
    fi
done
for said in "kairos: shells apply kairos" "iris: barstyle iris" \
    "tiles: farnese-atlas wallhaven-yqv2wx a b c d$" "clip: \(plays\|no multimedia\)"; do
    if ! grep -q "$said" "$work/probe.log"; then
        echo "welcome-choices-probe: FAILED, expected $said" >&2
        sed -n '1,60p' "$work/probe.log" >&2
        exit 1
    fi
done
echo "welcome-choices-probe: colours, wallpaper and subshell ask for the right thing, and the recordings play"
