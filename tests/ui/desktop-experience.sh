#!/usr/bin/env bash
set -euo pipefail

repo=$(cd "$(dirname "$0")/../.." && pwd)
shell=${1:-"$repo/ryoku/shell/quickshell/shell"}
export RYOSTORE_SHIPPED_ROOT=$(realpath "$shell")
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
export HOME="$tmp" XDG_CONFIG_HOME="$tmp/config" XDG_DATA_HOME="$tmp/data"
export XDG_RUNTIME_DIR="$tmp/runtime" XDG_STATE_HOME="$tmp/state" XDG_CACHE_HOME="$tmp/cache"
unset WAYLAND_DISPLAY DISPLAY SWAYSOCK NIRI_SOCKET UMBRIEL_SOCKET HYPRLAND_INSTANCE_SIGNATURE
export DBUS_SESSION_BUS_ADDRESS="unix:path=$tmp/no-bus"
mkdir -m 700 "$XDG_RUNTIME_DIR" "$XDG_CONFIG_HOME" "$XDG_CONFIG_HOME/ryoku"

item="$RYOSTORE_SHIPPED_ROOT/subshells/desktop-experience"
for f in item.toml preview.webp qml/{Launcher,Preview,Scene,Shelf,Preferences}.qml qml/{folds,lens,dockglass,liquidglass,beats}.frag.qsb; do
    test -s "$item/$f"
done

sync_index() {
    ryostore internal shells-sync --json > "$tmp/status"
    jq -e --arg id "$1" '.active==$id and (.problems|length)==0' "$tmp/status" >/dev/null
}

sync_index orpheus
config="$XDG_CONFIG_HOME/ryoku"
printf '%s\n' '{"dock":{"enabled":false,"design":"ryoku","pinned":["test"]}}' > "$config/shell.json"
printf '%s\n' '{"version":1,"screens":{},"style":{"size":56}}' > "$config/desktop-experience.json"
cp "$config/desktop-experience.json" "$tmp/before"
for round in 1 2; do
    ryostore internal shells-apply desktop-experience
    sync_index desktop-experience
    jq -e '.variant=="desktop-experience"' "$config/launcher.json" >/dev/null
    jq -e '.activeOwns|sort==["dock","notifications","osd"]' "$tmp/status" >/dev/null
    ryostore internal shells-apply orpheus
    sync_index orpheus
    jq -e '.inUse==["subshells/orpheus"]' "$tmp/status" >/dev/null
    jq -e '.dock=={"enabled":false,"design":"ryoku","pinned":["test"]}' "$config/shell.json" >/dev/null
    cmp "$tmp/before" "$config/desktop-experience.json"
    printf 'Switch and recovery %s passed\n' "$round"
done
