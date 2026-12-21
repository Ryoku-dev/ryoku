#!/usr/bin/env bash
# Exercise the real project editor and the compact laptop layout with private test data.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work"/{bin,qml,home,run,cache,data,state,config/ryoku,Ryoku,pictures,friend}
chmod 700 "$work/run"
ln -s "$repo/ryoku/ui" "$work/Ryoku/Ui"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/qml/Lithic"
ln -s "$repo/docs/lithic/library/go" "$work/go"
cp -a "$repo/ryoku/hub/quickshell" "$work/hub"
cp "$here/studio-creator-probe.qml" "$work/hub/Probe.qml"
(cd "$repo/ryoku/hub/backend" && go build -o "$work/bin/ryoku-hub" .)
for tool in ryoku ryoku-shell ryostore ryoku-host ryoku-ryoni-engine xdg-open; do
    printf '#!/usr/bin/env bash\nexit 1\n' >"$work/bin/$tool"
    chmod +x "$work/bin/$tool"
done
export PATH="$work/bin:$PATH" QML2_IMPORT_PATH="$work/qml:$work:$HOME/.local/lib/qt6/qml"
export XDG_PICTURES_DIR="$work/pictures"
export HOME="$work/home" XDG_RUNTIME_DIR="$work/run" XDG_CONFIG_HOME="$work/config"
export XDG_STATE_HOME="$work/state" XDG_DATA_HOME="$work/data" XDG_CACHE_HOME="$work/cache"
RYOKU_SHELL_DIR="$(realpath "$repo/ryoku/shell")"
# Match the Studio process started by ryoku-shell, including its QML GC policy.
export RYOKU_SHELL_DIR RYOKU_STUDIO_START=create QV4_GC_TIMELIMIT="${QV4_GC_TIMELIMIT-0}"
export RYOKU_CARDS_URL=http://127.0.0.1:1 RYOKU_TEAM_URL=http://127.0.0.1:1
cp "$work/hub/studio/templates/pond.png" "$HOME/Test picture.png"
worn=$(ryoku-hub studio create --template pond --name 'My pond' | jq -er .id)
ryoku-hub studio wear "$worn" >/dev/null
if ! env -u WAYLAND_DISPLAY -u DISPLAY -u NIRI_SOCKET -u HYPRLAND_INSTANCE_SIGNATURE \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software QML_XHR_ALLOW_FILE_READ=1 \
    timeout -k 2 28 dbus-run-session -- qs -p "$work/hub/Probe.qml" --no-color >"$work/log" 2>&1 ||
    grep -Eq 'TypeError|ReferenceError|Binding loop|CREATOR-FAIL' "$work/log" ||
    ! grep -q CREATOR-PASS "$work/log"; then
    tail -50 "$work/log"
    exit 1
fi
# Browsing and creating must not silently change the card on Home.
jq -e --arg id "$worn" '.project == $id' "$XDG_DATA_HOME/ryoku/card-studio/worn.json" >/dev/null
test "$(ryoku-hub studio list | jq length)" -eq 3
# A second offline profile should get the scene straight from the shared picture.
env HOME="$work/friend" XDG_DATA_HOME="$work/friend/data" XDG_CONFIG_HOME="$work/friend/config" \
    XDG_STATE_HOME="$work/friend/state" XDG_CACHE_HOME="$work/friend/cache" \
    ryoku-hub cards add "$XDG_PICTURES_DIR"/*.png | jq -e '.sceneSticker and .sceneOriginal and .sceneCreator == .name and .scene.preset == "dragon" and .scene.sticker.back' >/dev/null
grep CREATOR-PASS "$work/log"
