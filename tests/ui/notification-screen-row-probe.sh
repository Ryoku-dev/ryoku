#!/usr/bin/env bash
# notification-screen-row-probe: the "Show notifications on" row of Settings >
# Notifications lists the connected displays, keeps a saved one that is
# unplugged, and says so only when something else draws the notification cards.
# Loads the real page offscreen with two outputs and a fixture shells index.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/Ryoku" "$work/qml" "$work/bin" "$work/run" "$work/config/ryoku" "$work/state/ryoku/store"
chmod 700 "$work/run"
ln -s "$repo/ryoku/ui" "$work/Ryoku/Ui"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/qml/Lithic"
ln -s "$repo/docs/lithic/library/go" "$work/go"
cp -a "$repo/ryoku/hub/quickshell" "$work/hub"
cp "$here/notification-screen-row-probe.qml" "$work/hub/probe.qml"
cat > "$work/screens.json" <<'JSON'
{"screens": [
  {"name": "DP-1", "x": 0, "y": 0, "width": 1920, "height": 1080, "logicalDpi": 96, "dpr": 1},
  {"name": "HDMI-A-1", "x": 1920, "y": 0, "width": 1920, "height": 1080, "logicalDpi": 96, "dpr": 1}
]}
JSON
# a bar style and a full desktop that draw their own notifications, each with a
# switch, one desktop not unpacked yet, and a card ready next to one that is not
cat > "$work/state/ryoku/store/shells.json" <<'JSON'
{"schema":1,"active":"orpheus","fallback":"orpheus","items":[
 {"id":"orpheus","category":"subshells","name":"Orpheus","prepared":true},
 {"id":"barred","category":"subshells","name":"Barred","prepared":true,"owns":["notifications"],"ownsSetting":{"notifications":"fixture.bar"}},
 {"id":"packed-bar","category":"subshells","name":"PackedBar","prepared":false,"owns":["notifications"]},
 {"id":"desk","category":"subshells","name":"Desk","prepared":true,"subshellEntry":"desk.qml","subshellOwns":["notifications"],"ownsSetting":{"notifications":"fixture.desk"}},
 {"id":"packed","category":"subshells","name":"Packed","prepared":false,"subshellEntry":"desk.qml","subshellOwns":["notifications"]},
 {"id":"cards","category":"subshells","name":"Cards","prepared":true,"provides":{"notification":[{"id":"paper-card","name":"Paper Card","entry":"/private/card.qml"}]}},
 {"id":"boxed","category":"subshells","name":"Boxed","prepared":false,"provides":{"notification":[{"id":"boxed-card","name":"Boxed Card","entry":"/private/card.qml"}]}}
]}
JSON
for tool in ryoku-hub ryoku ryoku-shell ryostore ryogami; do
    printf '#!/usr/bin/env bash\nexit 0\n' > "$work/bin/$tool"
    chmod +x "$work/bin/$tool"
done
env -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u WAYLAND_DISPLAY -u DISPLAY \
PATH="$work/bin:$PATH" HOME="$work/home" XDG_CONFIG_HOME="$work/config" XDG_CACHE_HOME="$work/cache" \
XDG_STATE_HOME="$work/state" XDG_DATA_HOME="$work/data" XDG_RUNTIME_DIR="$work/run" \
DBUS_SESSION_BUS_ADDRESS="unix:path=$work/run/no-bus" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/run/no-system-bus" \
QT_QPA_PLATFORM="offscreen:configfile=$work/screens.json" QML_XHR_ALLOW_FILE_READ=1 QS_DISABLE_CRASH_HANDLER=1 \
QT_LOGGING_RULES="qml.debug=true" \
QML2_IMPORT_PATH="$work/qml:$work:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}" \
    timeout 60 qs -p "$work/hub/probe.qml" > "$work/log" 2>&1 || true
if ! grep -qa NOTIFICATION-SCREEN-ROW-PASS "$work/log" || grep -Eqa 'TypeError|ReferenceError|NOTIFICATION-SCREEN-ROW-FAIL' "$work/log"; then
    grep -a -E 'NOTIFICATION-SCREEN-ROW|TypeError|ReferenceError' "$work/log" || sed -n '1,80p' "$work/log"
    exit 1
fi
echo "notification-screen-row-probe: displays listed, unplugged choice kept, note follows who draws the cards"
