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

item="$RYOSTORE_SHIPPED_ROOT/modules/gokkoEnhanced"
test ! -e "$RYOSTORE_SHIPPED_ROOT/subshells/desktop-experience/item.toml"
for f in qml/{Enhanced,Host,Launcher,Scene,Shelf,GlassPanel,Preferences}.qml qml/beats.frag.qsb; do
    test -s "$item/$f"
done
grep -q widgetMaterialUrl "$item/qml/GlassPanel.qml"
if grep -Erq '^import gokko([[:space:]]|$)' "$item/qml"; then
    echo "The optional module must load its renderer through the host" >&2
    exit 1
fi

sync_index() {
    ryostore internal shells-sync --json > "$tmp/status"
    jq -e --arg id "$1" '.active==$id and (.problems|length)==0' "$tmp/status" >/dev/null
}

sync_index orpheus
if ryostore internal shells-apply desktop-experience 2>/dev/null; then
    echo "Standalone selection unexpectedly available" >&2
    exit 1
fi
if [[ $# -lt 3 ]]; then
    echo "Opt-in module verified. Supply shell, catalogue content and ryostore-content for Gokko switching."
    exit 0
fi
content=$(realpath "$2")
helper=$(realpath "$3")
read -r version sha < <(jq -r '.subshells[] | select(.id=="gokko") | [.version,.manifestSha256] | @tsv' "$content/subshells/registry.json")
"$helper" install "$content" gokko "$version" "$sha" desktop > "$tmp/install.json"
config="$XDG_CONFIG_HOME/ryoku"
printf '%s\n' '{"dock":{"enabled":false,"design":"ryoku","pinned":["test"]}}' > "$config/shell.json"
printf '%s\n' '{"version":1,"screens":{},"style":{"size":56}}' > "$config/desktop-experience.json"
cp "$config/desktop-experience.json" "$tmp/before"
for round in 1 2; do
    ryostore internal shells-apply gokko
    sync_index gokko
    jq -e '.variant=="gokko-spotlight"' "$config/launcher.json" >/dev/null
    jq -e '.dock.design=="gokko-dock"' "$config/shell.json" >/dev/null
    runtime="$XDG_STATE_HOME/ryoku/store/qml/gokko"
    test -s "$runtime/widgets/WidgetMaterial.qml"
    grep -q widgetMaterialUrl "$runtime/runtime/Runtime.qml"
    ryostore internal shells-apply orpheus
    sync_index orpheus
    jq -e '.inUse==["subshells/orpheus"]' "$tmp/status" >/dev/null
    jq -e '.dock=={"enabled":false,"design":"ryoku","pinned":["test"]}' "$config/shell.json" >/dev/null
    cmp "$tmp/before" "$config/desktop-experience.json"
    printf 'Switch and recovery %s passed\n' "$round"
done
