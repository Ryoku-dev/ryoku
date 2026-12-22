#!/usr/bin/env bash
# #1230: a sidebar card that saves two settings in a row kept only the first,
# because the second save found the writer busy and was dropped.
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
mkdir -p "$work/bin" "$work/plugin"
cat >"$work/bin/ryoku-plugins-place" <<'SH'
#!/usr/bin/env bash
sleep 0.2
printf '%s\n' "$*" >>"$PROBE_LOG"
SH
chmod +x "$work/bin/ryoku-plugins-place"
cat >"$tree/shell/probe.qml" <<QML
import QtQuick
import Quickshell
import "modules/sidebar" as S
ShellRoot {
    S.SidebarCardHost {
        id: host
        cardId: "demo"
        s: 1
        pluginEntry: ({ id: "demo", dir: "$work/plugin", manifest: ({}), placement: ({}) })
        Component.onCompleted: {
            pluginApi.saveSetting("a", 1);
            pluginApi.saveSetting("b", 2);
        }
    }
    // Lands while the first write is still running.
    Timer { interval: 100; running: true; onTriggered: { host.pluginApi.saveSetting("b", 3); host.pluginApi.saveSetting("c", 4); } }
    Timer { interval: 1500; running: true; onTriggered: Qt.quit() }
}
QML
env -u RYOKU_SHELL_DIR -u WAYLAND_DISPLAY -u DISPLAY PATH="$work/bin:$PATH" PROBE_LOG="$work/log" \
    HOME="$tree/home" XDG_RUNTIME_DIR="$tree/xdg" XDG_CONFIG_HOME="$tree/cfg" XDG_STATE_HOME="$work/state" \
    XDG_CACHE_HOME="$work/cache" DBUS_SESSION_BUS_ADDRESS="unix:path=$work/no-bus" QT_QPA_PLATFORM=offscreen \
    QML2_IMPORT_PATH="$tree:$repo/ryoku/shell/quickshell:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}" \
    timeout 20 qs -p "$tree/shell/probe.qml" >"$work/qs.log" 2>&1 || true
want='demo settings {"a":1,"b":2}
demo settings {"b":3,"c":4}'
if [[ $(cat "$work/log" 2>/dev/null) != "$want" ]]; then
    echo "sidebar-card-settings-probe: saved $(cat "$work/log" 2>/dev/null)" >&2
    tail -20 "$work/qs.log" >&2
    exit 1
fi
echo "sidebar-card-settings-probe: every save is written, in order"
