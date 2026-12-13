#!/usr/bin/env bash
# A saved screenshot's notification must open the file it saved.
#
# Print, Super+Shift+S and the bar's capture popout announced the shot with a
# bare notify-send, so the toast showed a path and nothing else. Each run of
# this test posts that notification through Capture, checks its three actions,
# and clicks one of them: the detached waiter must then reach xdg-open or
# wl-copy with the saved file. The three actions are one notification each,
# since the sender exits on the first click, as notify-send does.
#
#   bash tests/capture-saved-actions.sh
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/imports/Ryoku" "$tmp/bin" "$tmp/home" "$tmp/config" "$tmp/state" "$tmp/cache" "$tmp/data" "$tmp/runtime" "$tmp/shots"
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
# The two tools the action branches run. They record what they were given
# instead of opening anything: xdg-open takes a path as an argument, wl-copy
# reads the clipboard text on stdin.
printf '#!/bin/sh\nprintf "xdg-open %%s\\n" "$1" >> "%s"\n' "$tmp/calls" > "$tmp/bin/xdg-open"
printf '#!/bin/sh\ncat >> "%s"\n' "$tmp/clip" > "$tmp/bin/wl-copy"
chmod +x "$tmp/bin/ryoku-shell" "$tmp/bin/xdg-open" "$tmp/bin/wl-copy"
: > "$tmp/calls"
: > "$tmp/clip"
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
shot="$tmp/shots/2026_12_01_12_00_00_screenshot.png"
cp "$root/tests/capture-saved-actions.qml" "$tmp/shell.qml"

run() {
    local action="$1" output="$tmp/output-$1"
    # I18n follows the process locale when shell.json says auto. A German host
    # would post "Screenshot gespeichert" and the probe, which waits for the
    # English summary, would time out. C has no catalog, so the keys stay English.
    env -u WAYLAND_DISPLAY -u DISPLAY -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u DBUS_SESSION_BUS_ADDRESS \
        LC_ALL=C LANG=C LANGUAGE=C \
        PATH="$tmp/bin:$PATH" HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/config" XDG_STATE_HOME="$tmp/state" \
        XDG_CACHE_HOME="$tmp/cache" XDG_DATA_HOME="$tmp/data" XDG_RUNTIME_DIR="$tmp/runtime" \
        PROBE_ACTION="$action" PROBE_SHOT_DIR="$tmp/shots" \
        QT_QPA_PLATFORM=offscreen QS_DISABLE_CRASH_HANDLER=1 \
        QML_IMPORT_PATH="$tmp/imports:$root/ryoku/shell/quickshell:${QML_IMPORT_PATH:-}" \
        QML2_IMPORT_PATH="$tmp/imports:$root/ryoku/shell/quickshell:${QML2_IMPORT_PATH:-}" \
        timeout 60s dbus-run-session --config-file="$tmp/bus.conf" -- qs -p "$tmp/shell.qml" > "$output" 2>&1 || true
    grep -a 'PROBE:' "$output" || tail -20 "$output"
    if grep -qa 'FAIL:' "$output" || ! grep -qa 'PASS:' "$output"; then
        return 1
    fi
}

expect() {
    local file="$1" line="$2"
    if ! grep -qxF "$line" "$file"; then
        echo "FAIL: $line was never called" >&2
        sed 's/^/  recorded: /' "$file" >&2
        return 1
    fi
    grep -qxF "$line" "$file"
}

: > "$tmp/calls"
run open
expect "$tmp/calls" "xdg-open $shot"

: > "$tmp/calls"
run folder
expect "$tmp/calls" "xdg-open $tmp/shots"

: > "$tmp/clip"
run copy
expect "$tmp/clip" "$shot"
