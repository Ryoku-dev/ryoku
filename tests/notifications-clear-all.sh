#!/usr/bin/env bash
# Clear all must not rebuild the notification list once per message.
#
# The card's app groups were a live binding over Notifs.history, and dismissing
# one notification re-evaluates that history: every message rebuilt every row,
# so a full history froze the panel for seconds (9,268 ms at 100 notifications
# measured here). This drives the real card and the shell's own notification
# server on a private session bus, fills the history with 100 messages, and
# times the call the Clear all button makes. It then replaces one notification
# in place under a new app name and icon, and checks the card's group heading
# and icon follow, which only works through the card's signal watches. Last, the
# sender closes that message, and the history must keep it until it is dismissed.
#
#   bash tests/notifications-clear-all.sh
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/imports/Ryoku" "$tmp/bin" "$tmp/home" "$tmp/config" "$tmp/state" "$tmp/cache" "$tmp/data" "$tmp/runtime"
chmod 700 "$tmp/runtime"
# Offscreen there is no compositor behind Quickshell's WindowManager, so the
# copy of Ryoku.Ui gets a Wm that reports one output with nothing fullscreen.
cp -r "$root/ryoku/ui" "$tmp/imports/Ryoku/Ui"
cat > "$tmp/imports/Ryoku/Ui/Singletons/Wm.qml" <<'EOF'
pragma Singleton
import Quickshell

Singleton {
    readonly property string focusedOutput: ""
    function outputHasFullscreen(name) { return false; }
}
EOF
# The chime would ask the daemon to play; nothing here needs the sound.
printf '#!/bin/sh\nexit 0\n' > "$tmp/bin/ryoku-shell"
chmod +x "$tmp/bin/ryoku-shell"
# A bus of its own with no service files, so no installed notification daemon
# is activated in place of the server under test.
cat > "$tmp/bus.conf" <<EOF
<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN"
 "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
<busconfig>
  <type>session</type>
  <listen>unix:dir=$tmp/runtime</listen>
  <policy context="default">
    <allow send_destination="*" eavesdrop="true"/>
    <allow eavesdrop="true"/>
    <allow own="*"/>
  </policy>
</busconfig>
EOF
cp "$root/tests/notifications-clear-all.qml" "$tmp/shell.qml"
env -u WAYLAND_DISPLAY -u DISPLAY -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u DBUS_SESSION_BUS_ADDRESS \
    PATH="$tmp/bin:$PATH" HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/config" XDG_STATE_HOME="$tmp/state" \
    XDG_CACHE_HOME="$tmp/cache" XDG_DATA_HOME="$tmp/data" XDG_RUNTIME_DIR="$tmp/runtime" \
    RYOKU_REPO="$root" QT_QPA_PLATFORM=offscreen QS_DISABLE_CRASH_HANDLER=1 \
    QML_IMPORT_PATH="$tmp/imports:$root/ryoku/shell/quickshell:${QML_IMPORT_PATH:-}" \
    QML2_IMPORT_PATH="$tmp/imports:$root/ryoku/shell/quickshell:${QML2_IMPORT_PATH:-}" \
    timeout 90s dbus-run-session --config-file="$tmp/bus.conf" -- qs -p "$tmp/shell.qml" > "$tmp/output" 2>&1 || {
        grep -a 'PROBE:' "$tmp/output" || tail -20 "$tmp/output"
        exit 1
    }
if grep -aE 'NotificationsCard.qml.*TypeError' "$tmp/output"; then
    echo "FAIL: the card read a notification that was already closed"
    exit 1
fi
if grep -qa 'FAIL:' "$tmp/output" || ! grep -qa 'PASS:' "$tmp/output"; then
    grep -a 'PROBE:' "$tmp/output"
    exit 1
fi
grep -a 'PROBE:' "$tmp/output"
