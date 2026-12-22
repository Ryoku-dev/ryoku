#!/usr/bin/env bash
# Pictures of the card file screens: the binder with a card file and its page, and the author's
# QR screen. A real card is made, added and drawn by the real ryoku-hub in an isolated profile.
# usage: CARD_PROBE_SHOTS=<folder> [LITHIC_DESIGN=..] [LITHIC_MODE=..] card-file-shots.sh
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
: "${CARD_PROBE_SHOTS:?set CARD_PROBE_SHOTS to a folder}"
mkdir -p "$CARD_PROBE_SHOTS"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work"/{bin,qml,home,run,cache,data,state,config,Ryoku,box/shell,card}
chmod 700 "$work/run"
ln -s "$repo/ryoku/ui" "$work/Ryoku/Ui"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/qml/Lithic"
ln -s "$repo/docs/lithic/library/go" "$work/go"
cp -a "$repo/ryoku/hub/quickshell" "$work/hub"
mkdir -p "$work/box/hub" && ln -s "$work/hub" "$work/box/hub/quickshell"
cp "$here/card-file-shots.qml" "$work/hub/Probe.qml"

hub="${CARD_HUB_BIN:-}"
if [[ -z $hub ]]; then
    (cd "$repo/ryoku/hub/backend" && go build -o "$work/ryoku-hub-real" .)
    hub="$work/ryoku-hub-real"
fi
cat >"$work/bin/ryoku-hub" <<STUB
#!/usr/bin/env bash
exec env RYOKU_SHELL_DIR="$work/box/shell" "$hub" "\$@"
STUB
chmod +x "$work/bin/ryoku-hub"
for tool in ryoku ryoku-shell ryostore ryoku-host xdg-open wl-copy; do
    printf '#!/usr/bin/env bash\nexit 0\n' >"$work/bin/$tool"; chmod +x "$work/bin/$tool"
done

# the card: drawn with the data names Studio gives a face
mkdir "$work/card/Night Fox"
cat >"$work/card/Night Fox/Card.qml" <<'QML'
import QtQuick
Item {
    property real time: 0
    property real loop: 2
    property var colors: ({})
    property var card: ({})
    width: 630; height: 880
    Rectangle { anchors.fill: parent; gradient: Gradient { GradientStop { position: 0; color: colors.plate || "#14110f" } GradientStop { position: 1; color: "#3a1f12" } } }
    Rectangle { x: 40; y: 40; width: 550; height: 390; radius: 12; color: "#1c1612"; border.color: colors.rim || "#3a2f27"; border.width: 4 }
    Rectangle { width: 120; height: 120; radius: 60; color: colors.accent || "#ff7a1a"
        x: 255 + 150 * Math.sin(2 * Math.PI * time / loop); y: 175 }
    Text { x: 40; y: 470; width: 550; text: card.name || ""; color: colors.ink || "white"; font.pixelSize: 56; font.bold: true }
    Text { x: 40; y: 550; width: 550; text: card.tagline || ""; color: colors.accent || "orange"; font.pixelSize: 28 }
}
QML
printf '%s' '{"loop":2,"tagline":"Quiet and quick","epithet":"Fox","palette":{"ink":"#f5efe6","accent":"#ff7a1a","plate":"#14110f","rim":"#3a2f27"}}' >"$work/card/Night Fox/studio.json"
export HOME="$work/home" XDG_DATA_HOME="$work/data" XDG_CACHE_HOME="$work/cache" XDG_CONFIG_HOME="$work/config" XDG_RUNTIME_DIR="$work/run"
"$work/bin/ryoku-hub" cardfile make "$work/card/Night Fox" "$work/fox.ryocard" >"$work/make.json"
python3 -c "import json,sys;print(json.load(open('$work/make.json'))['qr'])" >"$work/qr.txt"
"$work/bin/ryoku-hub" cardfile qr "$work/qr.png" <"$work/qr.txt" >/dev/null
sum="$(python3 -c "import json,sys;print(json.load(sys.stdin)['sha256'])" < <("$work/bin/ryoku-hub" cardfile check "$work/fox.ryocard" <"$work/qr.txt"))"
/var/tmp/sandbox-gate.sh
"$work/bin/ryoku-hub" cardfile accept --hash "$sum" "$work/fox.ryocard" <"$work/qr.txt" >"$work/accept.json"
grep -q '"rendered":true' "$work/accept.json" || { cat "$work/accept.json"; echo "the card was not drawn"; exit 1; }

env -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u WAYLAND_DISPLAY -u DISPLAY \
    PATH="$work/bin:$PATH" QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
    LC_ALL=C.UTF-8 QML_XHR_ALLOW_FILE_READ=1 QML_DISABLE_DISK_CACHE=1 \
    CARD_PROBE_DIR="$work" CARD_PROBE_SHOTS="$CARD_PROBE_SHOTS" \
    QML2_IMPORT_PATH="$work/qml:$work:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}" \
    timeout -k 2 60 dbus-run-session -- qs -p "$work/hub/Probe.qml" >"$work/log" 2>&1 || { cat "$work/log"; exit 1; }
if grep -Eq 'TypeError|ReferenceError|Binding loop|CARD-SHOTS-FAIL' "$work/log" || ! grep -q CARD-SHOTS-DONE "$work/log"; then
    cat "$work/log"
    exit 1
fi
echo "pictures in $CARD_PROBE_SHOTS"
