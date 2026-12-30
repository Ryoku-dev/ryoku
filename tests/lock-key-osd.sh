#!/usr/bin/env bash
# Run the lock-key service and OSD feed without the live session or its keyboards.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
run() (
mode="$1"
discovery=3000
if [[ "$mode" == fast-discovery ]]; then
    # Make a discovery scan see the old LED go dark before the new one appears.
    mode=fallback
    discovery=50
fi
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
mkdir -p bin shell/services Ryoku/Ui/Singletons home runtime leds board headset
chmod 700 runtime
service="$root/ryoku/shell/quickshell/shell/services"
sed -e "s|/sys/class/leds|$tmp/leds|g" \
    -e "s|root.ledFallback ? 3000 : 30000|root.ledFallback ? $discovery : 30000|" \
    "$service/LockKeys.qml" > shell/services/LockKeys.qml
cp "$service/OsdFeed.qml" shell/services/
printf 'singleton LockKeys 1.0 LockKeys.qml\nsingleton OsdFeed 1.0 OsdFeed.qml\n' > shell/services/qmldir
printf 'import QtQuick\nQtObject { property string target }\n' > Ryoku/Ui/BusIpcHandler.qml
printf 'import QtQuick\nQtObject { property string topic; property var data; signal updated() }\n' > Ryoku/Ui/BusTopic.qml
printf 'pragma Singleton\nimport QtQuick\nQtObject { function tr(text) { return text; } }\n' > Ryoku/Ui/Singletons/I18n.qml
printf 'singleton I18n 1.0 I18n.qml\n' > Ryoku/Ui/Singletons/qmldir
printf '%s\n' '#!/bin/sh' 'test "$*" = "wm locks" && test "$LOCK_TEST_MODE" != fallback || exit 1' \
    'if [ "$LOCK_TEST_MODE" = native ] && [ ! -e "$LOCK_TEST_DIR/probed" ]; then' \
    '    : > "$LOCK_TEST_DIR/probed"; sleep 1' 'fi' 'cat "$LOCK_TEST_DIR/boards.json"' > bin/ryoku
chmod +x bin/ryoku
for key in caps num scroll fn win; do
    mkdir "board/$key"
    ln -s "../board/$key" "leds/input3::${key}lock"
    printf '0\n' > "board/$key/brightness"
done
for key in caps num scroll; do
    mkdir "headset/$key"
    ln -s "../headset/$key" "leds/input8::${key}lock"
done
printf '0\n' > headset/caps/brightness
printf '0\n' > headset/scroll/brightness
printf '1\n' > headset/num/brightness
printf '1\n' > board/num/brightness
printf '%s\n' '{"keyboards":[{"name":"headset","main":true,"capsLock":false,"numLock":true},{"name":"board","capsLock":false,"numLock":true}]}' > boards.json
if [[ "$mode" == recover ]]; then
    printf '%s\n' '{"keyboards":[{"name":"board"}]}' > boards.json
fi
cp "$root/tests/lock-key-osd.qml" shell.qml

# Keep the private socket path short even when TMPDIR is nested.
env -u WAYLAND_DISPLAY -u DISPLAY -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u UMBRIEL_SOCKET -u DBUS_SESSION_BUS_ADDRESS \
    HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/home" XDG_STATE_HOME="$tmp/home" XDG_RUNTIME_DIR="/proc/$BASHPID/cwd/runtime" \
    XDG_CACHE_HOME="$tmp/home" XDG_DATA_HOME="$tmp/home" QML_IMPORT_PATH="$tmp" QML2_IMPORT_PATH="$tmp" \
    PATH="$tmp/bin:$PATH" LOCK_TEST_DIR="$tmp" LOCK_TEST_MODE="$mode" QT_QPA_PLATFORM=offscreen QS_DISABLE_CRASH_HANDLER=1 \
    timeout 20s qs --no-color -p "$tmp/shell.qml" > output 2>&1 || { cat output; exit 1; }
if grep -q 'FAIL:' output || ! grep -Fq "PASS: $mode lock-key OSD" output; then
    cat output
    exit 1
fi
printf 'PASS: %s lock-key OSD\n' "$1"
)

if (($# == 0)); then set -- fallback fast-discovery native recover; fi
for mode; do
    run "$mode"
done
