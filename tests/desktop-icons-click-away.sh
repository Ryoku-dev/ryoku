#!/usr/bin/env bash
# #1372: a click on empty desktop outside the editor lets an icon selection go.
# The marquee that does it only runs while editing, so the desktop's right-click
# catcher also takes a left press and passes it on.
#
#   bash tests/desktop-icons-click-away.sh
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

grep -Fq 'desktopIcons.item?.clickAway(mouse.x, mouse.y)' "$root/ryoku/shell/quickshell/shell/modules/desktop/Desktop.qml" \
  || { echo "desktop icons click away: the desktop does not pass a press to the icons" >&2; exit 1; }

mkdir -p "$tmp/imports/Ryoku" "$tmp/home" "$tmp/config" "$tmp/state/quickshell" "$tmp/cache" "$tmp/data" "$tmp/runtime"
chmod 700 "$tmp/runtime"
cp -r "$root/ryoku/ui" "$tmp/imports/Ryoku/Ui"
cat > "$tmp/imports/Ryoku/Ui/Singletons/Wm.qml" <<'QML'
pragma Singleton
import Quickshell

Singleton {
    readonly property string focusedOutput: ""
    function outputHasFullscreen(name) { return false; }
}
QML
cp "$root/tests/desktop-icons-click-away.qml" "$tmp/shell.qml"
cat > "$tmp/state/quickshell/states.json" <<'JSON'
{"desktopShortcutsJson":"{\"T\":[{\"id\":\"a\",\"type\":\"app\",\"name\":\"A\",\"icon\":\"x\",\"path\":\"\",\"x\":300,\"y\":200}]}"}
JSON
# a bus with no service files, so nothing installed is activated
cat > "$tmp/bus.conf" <<BUS
<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN"
 "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
<busconfig>
  <type>session</type>
  <listen>unix:dir=$tmp/runtime</listen>
  <policy context="default"><allow send_destination="*" eavesdrop="true"/><allow eavesdrop="true"/><allow own="*"/></policy>
</busconfig>
BUS
env -u WAYLAND_DISPLAY -u DISPLAY -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u DBUS_SESSION_BUS_ADDRESS -u XDG_CURRENT_DESKTOP -u ZEN_SOCKET -u UMBRIEL_SOCKET \
  HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/config" XDG_STATE_HOME="$tmp/state" XDG_CACHE_HOME="$tmp/cache" \
  XDG_DATA_HOME="$tmp/data" XDG_RUNTIME_DIR="$tmp/runtime" QT_QPA_PLATFORM=offscreen QS_DISABLE_CRASH_HANDLER=1 \
  QML_IMPORT_PATH="$tmp/imports:$root/ryoku/shell/quickshell:${QML_IMPORT_PATH:-}" \
  QML2_IMPORT_PATH="$tmp/imports:$root/ryoku/shell/quickshell:${QML2_IMPORT_PATH:-}" \
  timeout 60s dbus-run-session --config-file="$tmp/bus.conf" -- qs -p "$tmp/shell.qml" >"$tmp/output" 2>&1 || true
if ! grep -qa 'PROBE: PASS:' "$tmp/output"; then
  tail -20 "$tmp/output" >&2
  exit 1
fi
echo "desktop icons click away: ok"
