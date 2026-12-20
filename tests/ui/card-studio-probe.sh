#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work"/{bin,qml,home,run,cache,data,state,config/ryoku,Ryoku}
chmod 700 "$work/run"
ln -s "$repo/ryoku/ui" "$work/Ryoku/Ui"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/qml/Lithic"
ln -s "$repo/docs/lithic/library/go" "$work/go"
cp -a "$repo/ryoku/hub/quickshell" "$work/hub"
cp "$here/card-studio-probe.qml" "$work/hub/Probe.qml"
cp "$work/hub/studio/templates/pond.png" "$work/home/0011223344556677.png"

# Only the isolated profile is real. Do not publish a card, open another app
# or reach a running desktop when exercising the Studio controls.
for tool in ryoku-hub ryoku ryoku-shell ryostore ryoku-host xdg-open; do
    printf '#!/usr/bin/env bash\nexit 0\n' >"$work/bin/$tool"
    chmod +x "$work/bin/$tool"
done
printf '%s\n' '{"heroSide":"left","homeView":"card","blocks":{"telemetry":false},"keep":"fixture"}' >"$work/config/ryoku/profile.json"

for reopen in 0 1; do
    if [[ $reopen == 1 ]]; then
        studio="$work/data/ryoku/card-studio"
        mkdir -p "$studio/projects/0123456789ab"
        cp "$work/hub/studio/templates/pond.json" "$studio/projects/0123456789ab/project.json"
        printf '%s\n' '{"project":"0123456789ab"}' >"$studio/worn.json"
    fi
    env -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u WAYLAND_DISPLAY -u DISPLAY \
        PATH="$work/bin:$PATH" HOME="$work/home" XDG_RUNTIME_DIR="$work/run" \
        XDG_CONFIG_HOME="$work/config" XDG_STATE_HOME="$work/state" XDG_DATA_HOME="$work/data" \
        XDG_CACHE_HOME="$work/cache" QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
        LC_ALL=C.UTF-8 QML_XHR_ALLOW_FILE_READ=1 QML_DISABLE_DISK_CACHE=1 CARD_PROBE_REOPEN="$reopen" \
        QML2_IMPORT_PATH="$work/qml:$work:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}" \
        timeout -k 2 25 dbus-run-session -- qs -p "$work/hub/Probe.qml" >"$work/log" 2>&1 || {
            cat "$work/log"
            exit 1
        }
    if grep -Eq 'TypeError|ReferenceError|Binding loop|CARD-STUDIO-FAIL|Model size of -' "$work/log" || ! grep -q CARD-STUDIO-PASS "$work/log"; then
        cat "$work/log"
        exit 1
    fi
    grep CARD-STUDIO-PASS "$work/log"
done
