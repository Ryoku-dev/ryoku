#!/usr/bin/env bash
# The shell's own surfaces in the four styles: words must not overlap, spill or leave their
# shape. shell-style-faults.sh [style...] checks only those. LITHIC_FAULTS_LOG keeps the log.
# SHELL_STYLE_PICTURES=<dir> also saves a picture of every surface. Runs in a private headless
# weston: Quickshell 0.3.2 aborts on WindowManager.windowsets with no Wayland to ask.
# RYOKU_TEST_QML_PLUGINS names a plugin build to load, as in qml-loads.sh.
# STYLE_LANG=de (or pseudo) checks them in that language, see probe-lang.sh.
set -euo pipefail
# The probes report through console.log, which is debug output; Fedora's
# qtlogging.ini turns all debug output off, so every probe looked silent there.
export QT_LOGGING_RULES="qml.debug=true${QT_LOGGING_RULES:+;$QT_LOGGING_RULES}"

here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
styles=("$@")
((${#styles[@]})) || styles=(lithic material adwaita fluent)
pictures="${SHELL_STYLE_PICTURES:-}"

mkdir -p "$work/Ryoku" "$work/bin" "$work/qml"
ln -s "$repo/ryoku/ui" "$work/Ryoku/Ui"
ln -s "$repo/ryoku/shell/framebars" "$work/Ryoku/FrameBars"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/qml/Lithic"
ln -s "$repo/docs/lithic/library/go" "$work/go"
cp -a "$repo/ryoku/shell/quickshell/shell" "$work/shell"
cp -a "$repo/ryoku/shell/quickshell/stage" "$work/stage"
cp -a "$repo/ryoku/shell/quickshell/ryoshot" "$work/shell/ryoshot"
cp "$here/shell-style-faults.qml" "$here/style-faults.js" "$work/shell/"

# A layer-shell window does not map offscreen, so each one becomes a plain window that keeps
# its own content and joins the list the probe reads.
mkdir "$work/qml/Probe"
printf 'module Probe\nProbeWindow 1.0 ProbeWindow.qml\nsingleton Windows 1.0 Windows.qml\n' >"$work/qml/Probe/qmldir"
cat >"$work/qml/Probe/Windows.qml" <<'QML'
pragma Singleton
import QtQuick
QtObject { property var open: [] }
QML
cat >"$work/qml/Probe/ProbeWindow.qml" <<'QML'
import QtQuick
import QtQuick.Controls
import Quickshell

FloatingWindow {
    id: window
    default property alias body: page.data
    readonly property alias page: page
    // the page with its popups on it, for a picture: the popup overlay cannot be grabbed itself
    readonly property alias view: view
    property bool posing: false
    Item {
        id: view
        anchors.fill: parent
        ShaderEffectSource { anchors.fill: parent; sourceItem: window.posing ? page : null }
        ShaderEffectSource { anchors.fill: parent; sourceItem: window.posing ? page.Overlay.overlay : null }
    }
    Item {
        id: page
        anchors.fill: parent
        Rectangle { anchors.fill: parent; color: "#4b5563" }
    }
    component Edges: QtObject {
        property var top
        property var bottom
        property var left
        property var right
    }
    property Edges anchors: Edges {}
    property Edges margins: Edges {}
    property var exclusionMode
    property var exclusiveZone
    property var layer
    property var namespace
    property var keyboardFocus
    implicitWidth: Quickshell.screens[0].width
    implicitHeight: Quickshell.screens[0].height
    Component.onCompleted: Windows.open = Windows.open.concat([window])
    Component.onDestruction: Windows.open = Windows.open.filter(other => other !== window)
}
QML
grep -rlZ --include='*.qml' 'PanelWindow {' "$work/shell/modules" "$work/shell/subshells" "$work/stage" | xargs -0 sed -i -E \
    -e 's/\bPanelWindow \{/ProbeWindow {/; s/WlrLayershell\.(layer|namespace|keyboardFocus):/\1:/' \
    -e '0,/^import /s/^import /import Probe\nimport /'

# No surface may reach the real daemon, sound or network from here.
for tool in ryoku ryoku-hub ryoku-shell ryoku-kit ryogami ryostore ryostage ryoku-ryoni ryoku-ryoni-engine nmcli bluetoothctl pactl; do
    printf '#!/usr/bin/env bash\nexit 0\n' >"$work/bin/$tool"
    chmod +x "$work/bin/$tool"
done

# The monitors on this desk must not decide the result: the probe names three buses, and each
# answers with a level whose handle stands on or beside the slider's own words.
cat >"$work/bin/ddcutil" <<'SH'
#!/usr/bin/env bash
[[ $1 == getvcp ]] || exit 0
levels=([1]=5 [2]=20 [3]=25)
echo "VCP 10 C ${levels[${*: -1}]} 100"
SH
chmod +x "$work/bin/ddcutil"


lang_env=() # filled by probe_lang
. "$here/probe-lang.sh"
probe_lang "$repo" "$work/i18n"

check() {
    local style=$1 run="$work/$1" weston
    mkdir -p "$run/config/ryoku" "$run/run" "$run/home"
    chmod 700 "$run/run"
    printf '{"theme": {"design": "%s", "motion": {"reduce": true}}, "dock": {"enabled": true, "autohide": false, "pinned": ["kitty", "chromium", "org.kde.dolphin"]}}\n' "$style" >"$run/config/ryoku/shell.json"
    # voice typing on, so Quick Settings draws its Voice control tile too
    printf 'enabled=true\naction=control\n' >"$run/config/ryoku/dictation.conf"
    mkdir -p "$run/state/ryoku" "$run/home/Pictures/Screenshots"
    cp "$repo/ryoku/hub/quickshell/art/plates/david-hand.jpg" "$run/home/Pictures/Screenshots/"
    echo "$repo/ryoku/hub/quickshell/art/plates/david-hand.jpg" >"$run/state/ryoku-wallpaper"
    printf '{"open": true, "pinned": [], "cards": ["capture", "performance", "resources", "media", "voice", "gallery"], "monitor": "headless"}\n' \
        >"$run/state/ryoku/gamebar.json"
    [[ -z $pictures ]] || mkdir -p "$pictures/$style"
    XDG_RUNTIME_DIR="$run/run" weston --backend=headless --renderer=gl --socket=probe \
        --width=1440 --height=900 --idle-time=0 >"$run/weston.log" 2>&1 &
    weston=$!
    for _ in {1..50}; do [[ -S $run/run/probe ]] && break; sleep 0.1; done
    env -u XDG_PICTURES_DIR -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u DISPLAY -u RYOKU_SHELL_DIR \
    HOME="$run/home" PATH="$work/bin:$PATH" XDG_RUNTIME_DIR="$run/run" XDG_CONFIG_HOME="$run/config" \
    XDG_STATE_HOME="$run/state" XDG_CACHE_HOME="$run/cache" XDG_DATA_HOME="$run/data" \
    DBUS_SESSION_BUS_ADDRESS="unix:path=$run/no-bus" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$run/no-bus" \
    PIPEWIRE_REMOTE="$run/no-sound" LITHIC_DESIGN="$style" LITHIC_MODE="${LITHIC_MODE:-dark}" USER=reader \
    WAYLAND_DISPLAY=probe QT_QPA_PLATFORM=wayland QT_WAYLAND_DISABLE_WINDOWDECORATION=1 QML_XHR_ALLOW_FILE_READ=1 \
    SHELL_STYLE_PICTURES="${pictures:+$pictures/$style}" \
    QML2_IMPORT_PATH="$work/qml:$work:$repo/ryoku/shell/quickshell:${RYOKU_TEST_QML_PLUGINS:-$HOME/.local/lib/qt6/qml}" \
        env "${lang_env[@]}" timeout 300 qs -p "$work/shell/shell-style-faults.qml" --no-color >"$run/log" 2>&1 || true
    kill "$weston" 2>/dev/null || true
}

for style in "${styles[@]}"; do check "$style" & done
wait

failed=0
for style in "${styles[@]}"; do
    log="$work/$style/log"
    [[ -z ${LITHIC_FAULTS_LOG:-} ]] || cp "$log" "$LITHIC_FAULTS_LOG.$style"
    if ! grep -q "STYLE-FAULTS-DONE $style" "$log"; then
        echo "shell-style-faults: $style did not finish"
        tail -20 "$log"
        failed=1
    elif grep -q "STYLE-FAULT " "$log"; then
        grep -oE "STYLE-FAULT .*" "$log"
        failed=1
    fi
    # a report, not a failure: names of people's own things are English too
    grep -oE "STYLE-UNTRANSLATED .*" "$log" | sed "s/^STYLE-UNTRANSLATED/untranslated/" | sort -u || true
done
((failed == 0)) || exit 1
echo "shell-style-faults: no words overlap, spill or leave their shape in ${styles[*]}"
