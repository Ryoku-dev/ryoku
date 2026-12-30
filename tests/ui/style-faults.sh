#!/usr/bin/env bash
# Every Settings page in the four styles: words must not overlap, spill or leave their shape.
# In a wide and a narrow window. style-faults.sh [style...] checks only those;
# STYLE_FAULTS_WIDTH=1000 checks one width, STYLE_FAULTS_LOG=<path> keeps the logs.
# STYLE_LANG=de (or pseudo) checks the pages in that language, see probe-lang.sh.
# STYLE_LANG=he draws them from right to left.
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
read -ra widths <<<"${STYLE_FAULTS_WIDTH:-1280 680}"
qml="$(qmake6 -query QT_HOST_BINS)/qml"

mkdir -p "$work/Ryoku" "$work/bin" "$work/qml"
ln -s "$repo/ryoku/ui" "$work/Ryoku/Ui"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/qml/Lithic"
ln -s "$repo/docs/lithic/library/go" "$work/go"
cp -a "$repo/ryoku/hub/quickshell" "$work/hub"
cp "$here/style-faults-probe.qml" "$here/style-faults.js" "$work/hub/"
lang_env=() # filled by probe_lang
. "$here/probe-lang.sh"
probe_lang "$repo" "$work/i18n"

# Settings asks its backends for settings and remembers the last page; stub them so the
# check never reads or writes the real configuration.
for tool in ryoku-hub ryoku ryoku-shell ryostore ryogami; do
    printf '#!/usr/bin/env bash\nexit 0\n' >"$work/bin/$tool"
    chmod +x "$work/bin/$tool"
done

check() {
    local style=$1 width=$2 run="$work/$1-$2"
    mkdir -p "$run/config" "$run/run"
    chmod 700 "$run/run"
    env -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u WAYLAND_DISPLAY -u RYOKU_HUB_START \
    DBUS_SESSION_BUS_ADDRESS="unix:path=$work/no-bus" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/no-bus" \
    PATH="$work/bin:$PATH" XDG_RUNTIME_DIR="$run/run" XDG_CONFIG_HOME="$run/config" \
    XDG_STATE_HOME="$run/state" XDG_CACHE_HOME="$run/cache" LITHIC_DESIGN="$style" LITHIC_MODE=dark \
    STYLE_FAULTS_WIDTH="$width" QT_QPA_PLATFORM=offscreen QML_XHR_ALLOW_FILE_READ=1 \
    QML2_IMPORT_PATH="$work/qml:$work:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}" \
    env "${lang_env[@]}" \
        timeout 150 qs -p "$work/hub/style-faults-probe.qml" >"$run/log" 2>&1 || true
}

QT_QPA_PLATFORM=offscreen QT_FORCE_STDERR_LOGGING=1 timeout 30 "$qml" "$here/style-faults-check.qml" >"$work/check.log" 2>&1 || true
if ! grep -q STYLE-FAULTS-CHECK-PASS "$work/check.log"; then
    echo "style-faults: the checker fails its own check"
    cat "$work/check.log"
    exit 1
fi

failed=0
for width in "${widths[@]}"; do
    for style in "${styles[@]}"; do check "$style" "$width" & done
    wait
    for style in "${styles[@]}"; do
        log="$work/$style-$width/log"
        [[ -z ${STYLE_FAULTS_LOG:-} ]] || cp "$log" "$STYLE_FAULTS_LOG.$style-$width"
        if ! grep -q "STYLE-FAULTS-DONE $style" "$log"; then
            echo "style-faults: $style at $width px did not finish"
            tail -20 "$log"
            failed=1
        elif grep -q "STYLE-FAULT " "$log"; then
            grep -oE "STYLE-FAULT .*" "$log" | sed "s/^STYLE-FAULT/$width px/"
            failed=1
        fi
        # a report, not a failure: names of people's own things are English too
        grep -oE "STYLE-UNTRANSLATED .*" "$log" | sed "s/^STYLE-UNTRANSLATED/untranslated, $width px/" | sort -u || true
    done
done
((failed == 0)) || exit 1
echo "style-faults: no words overlap, spill, are cut off or leave their shape in ${styles[*]} at ${widths[*]} px"
