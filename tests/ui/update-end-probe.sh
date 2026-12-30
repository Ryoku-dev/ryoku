#!/usr/bin/env bash
# Settings > Updates: a run that ends right after it began keeps its own last words, and one that
# died without any is still called stopped. A stand-in `tr`, the look for the process, plays the end;
# it swaps the folder behind a link, so the file watch is as late as it can be.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

mkdir -p "$work/Ryoku" "$work/bin" "$work/home"
ln -s "$repo/ryoku/ui" "$work/Ryoku/Ui"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/Lithic"
cp -a "$repo/ryoku/hub/quickshell" "$work/hub"
cp "$here/update-end-probe.qml" "$work/hub/probe.qml"
cat >"$work/bin/tr" <<'EOF'
#!/bin/sh
[ -d "$XDG_RUNTIME_DIR/end" ] && ln -sfn end "$XDG_RUNTIME_DIR/now"
exit 1
EOF
printf '#!/bin/sh\nexit 0\n' >"$work/bin/ryoku"
chmod +x "$work/bin/"*

ends() { # NAME WANTED: the words the page and the file are left with
    env -u DBUS_SESSION_BUS_ADDRESS -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u ZEN_SOCKET -u WAYLAND_DISPLAY -u DISPLAY \
        -u XDG_CONFIG_HOME -u XDG_STATE_HOME -u XDG_CACHE_HOME -u XDG_DATA_HOME HOME="$work/home" PATH="$work/bin:$PATH" XDG_RUNTIME_DIR="$work/$1" QT_QPA_PLATFORM=offscreen QML2_IMPORT_PATH="$work" \
        timeout 20 qs -p "$work/hub/probe.qml" >"$work/$1.log" 2>&1 || true
    grep -qF "PROBE $2" "$work/$1.log" && grep -qF "$2" "$work/$1/ryoku-update.json" && return
    echo "update-end-probe: $1: wanted \"$2\"" >&2
    grep PROBE "$work/$1.log" >&2 || cat "$work/$1.log" >&2
    exit 1
}
# the number now belongs to another program
sleep 60 &
other=$!
trap 'kill "$other"; rm -rf "$work"' EXIT
for n in spoke silent; do
    mkdir -m 700 "$work/$n"
    mkdir "$work/$n/begun"
    ln -s begun "$work/$n/now"
    ln -s now/state.json "$work/$n/ryoku-update.json"
    printf '{"phase":"running","pid":%d,"steps":[]}' "$other" >"$work/$n/begun/state.json"
done
mkdir "$work/spoke/end"
printf '{"phase":"error","pid":%d,"steps":[],"error":"The package system is in use by packagekitd."}' "$other" >"$work/spoke/end/state.json"
ends spoke "The package system is in use by packagekitd."
ends silent "The update was no longer running."
echo "update-end-probe: a run's own last words stay, and a silent end is told"
