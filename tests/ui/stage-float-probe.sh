#!/usr/bin/env bash
# The parallax idle float must not redraw the rest of the shell. Runs the real StageLayer
# in a private headless weston at 120 Hz, where a restarted animation driver shows up as
# frames drawn by a window nothing changes in.
set -euo pipefail
export QT_LOGGING_RULES="qml.debug=true${QT_LOGGING_RULES:+;$QT_LOGGING_RULES}"

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
work="$(mktemp -d)"
weston=
trap '[[ -z $weston ]] || kill "$weston" 2>/dev/null || true; rm -rf "$work"' EXIT

source "$here/probe-shell-tree.sh"
prepare_probe_shell_tree "$repo" "$work"
ln -s "$repo/ryoku/shell/quickshell/stage" "$work/stage"
cp "$here/stage-float-probe.qml" "$work/shell/probe.qml"
printf '{"version": 3, "parallax": {"motion": {"amount": "normal", "idle": "float", "music": true, "musicLevel": 0.6, "speed": 2}}}\n' \
    >"$work/cfg/ryoku/stage.json"
mkdir "$work/bin"
for tool in ryoku ryoku-shell ryostage ryogami; do
    printf '#!/usr/bin/env bash\nexit 0\n' >"$work/bin/$tool"
    chmod +x "$work/bin/$tool"
done

XDG_RUNTIME_DIR="$work/xdg" weston --backend=headless --renderer=gl --refresh-rate=120000 \
    --socket=probe --idle-time=0 >"$work/weston.log" 2>&1 &
weston=$!
for _ in {1..50}; do [[ -S $work/xdg/probe ]] && break; sleep 0.1; done

env -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u DISPLAY -u RYOKU_SHELL_DIR \
    HOME="$work/home" PATH="$work/bin:$PATH" XDG_RUNTIME_DIR="$work/xdg" XDG_CONFIG_HOME="$work/cfg" \
    XDG_STATE_HOME="$work/home/state" XDG_CACHE_HOME="$work/home/cache" XDG_DATA_HOME="$work/home/data" \
    DBUS_SESSION_BUS_ADDRESS="unix:path=$work/no-bus" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/no-bus" \
    PIPEWIRE_REMOTE="$work/no-sound" WAYLAND_DISPLAY=probe QT_QPA_PLATFORM=wayland \
    PROBE_IMAGE="file://$repo/ryoku/hub/quickshell/art/plates/david-hand.jpg" \
    QML2_IMPORT_PATH="$work:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}" \
    timeout 40 qs -p "$work/shell/probe.qml" --no-color >"$work/log" 2>&1 || true

if ! grep -q STAGE-FLOAT-DONE "$work/log" || grep -q STAGE-FLOAT-FAULT "$work/log"; then
    echo "stage-float-probe: FAILED" >&2
    grep -oE 'STAGE-FLOAT-FAULT .*' "$work/log" >&2 || tail -30 "$work/log" >&2
    exit 1
fi
echo "stage-float-probe: the float moves alone, pointer drift and music lift still glide"
