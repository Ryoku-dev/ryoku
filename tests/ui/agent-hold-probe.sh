#!/usr/bin/env bash
# A panel or a password field that has the keyboard has to say so, or an agent
# types into it. AgentHold once imported a module without the Bus, and every
# call failed with nothing but a line in the log.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
shell="$repo/ryoku/shell/quickshell/shell"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

lost=0
while IFS= read -r file; do
    grep -q '^import Ryoku.Ui.Singletons$' "$file" || { echo "agent-hold-probe: ${file#"$repo/"} calls the Bus and does not import it" >&2; lost=1; }
done < <(grep -rlE '\bBus\.call\("agent\.secure"' --include='*.qml' "$shell")
[ "$lost" = 0 ]

# shellcheck source=tests/ui/probe-shell-tree.sh
. "$here/probe-shell-tree.sh"
prepare_probe_shell_tree "$repo" "$work"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/Lithic"
cat >"$work/Ryoku/Ui/Singletons/Bus.qml" <<'QML'
pragma Singleton
import Quickshell
Singleton {
    property bool connected: true
    property var heard: []
    function call(method, args, cb) { if (method === "agent.secure") heard = heard.concat([args]); }
    function subscribe(topic, fn) { return 0; }
    function unsubscribe(token) {}
    function serve(target, handler) {}
    function unserve(target, handler) {}
}
QML
cp "$here/agent-hold-probe.qml" "$work/shell/probe.qml"

plugin="${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}"
env -u WAYLAND_DISPLAY -u DISPLAY -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET \
    HOME="$work/home" XDG_RUNTIME_DIR="$work/xdg" XDG_CONFIG_HOME="$work/cfg" QML_XHR_ALLOW_FILE_READ=1 \
    QML_IMPORT_PATH="$work:$plugin" QML2_IMPORT_PATH="$work:$plugin" \
    QT_QPA_PLATFORM=offscreen timeout 30 qs -p "$work/shell/probe.qml" >"$work/log" 2>&1 || true
if grep -q AGENT-HOLD-PROBE-FAIL "$work/log" || ! grep -q AGENT-HOLD-PROBE-PASS "$work/log"; then
    sed -n '1,80p' "$work/log" >&2
    exit 1
fi
echo "agent-hold-probe: panels and password fields say when they have the keyboard"
