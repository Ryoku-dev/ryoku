# shellcheck shell=bash
# shellcheck disable=SC2034 # failed is read by the probes that source this
# Sourced by the seat probes (visualizer, widget): a private shell tree holding
# the real window, cover and stage layer, a headless weston whose frames really
# swap, and the picture comparison. Needs weston and python-pillow.

# seat_tree <probe>: sets $work, $src and the tree $t.
seat_tree() {
    local here repo
    here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
    repo="$(cd "$here/../.." && pwd)"
    src="$repo/ryoku/shell/quickshell"
    work="$(mktemp -d)"
    trap 'seat_stop; rm -rf "$work"' EXIT
    export QT_LOGGING_RULES="qml.debug=true${QT_LOGGING_RULES:+;$QT_LOGGING_RULES}"

    t="$work/shell"
    mkdir -p "$work/qml/Ryoku" "$work/home" "$work/run" "$t/modules/desktop" \
        "$t/modules/stage/Singletons" "$t/modules/wallpaper" "$t/services" \
        "$work/stage/services" "$work/stage/modules/common/functions"
    chmod 700 "$work/run"
    ln -s "$repo/ryoku/ui" "$work/qml/Ryoku/Ui"

    cp "$src/shell/modules/desktop"/{SceneCover.qml,DeckFrost.qml,deck-frost.frag.qsb} "$t/modules/desktop/"
    cp -r "$src/shell/modules/desktop/attached" "$t/modules/desktop/"
    cp "$src/shell/modules/stage/StageLayer.qml" "$t/modules/stage/"
    cp "$src/shell/modules/wallpaper/WallpaperFramedPlane.qml" "$t/modules/wallpaper/"
    cp "$src/stage/modules/common/functions"/{WallpaperFraming.qml,wallpaper_framing.js} \
        "$work/stage/modules/common/functions/"
    printf 'module stage.modules.common.functions\nsingleton WallpaperFraming 1.0 WallpaperFraming.qml\n' \
        >"$work/stage/modules/common/functions/qmldir"
    stub "$work/stage/services/WallpaperLayout.qml" '    function geometryFor(name) { return null; }
    function framingFor(name, path) { return null; }
    function angleFor(name, path) { return 0; }'
    printf 'module stage.services\nsingleton WallpaperLayout 1.0 WallpaperLayout.qml\n' \
        >"$work/stage/services/qmldir"

    cp "$here/SeatProbe.qml" "$t/"
    cp "$here/$1.qml" "$t/probe.qml"
}

# the compositors still listed, so runs side by side stop with an interrupted probe
seat_stop() {
    local f
    for f in "$work"/weston-*.pid; do
        [[ ! -e $f ]] || kill "$(<"$f")" 2>/dev/null || true
    done
}

stub() { # stub <file> <body>: a singleton standing in for one of the shell's
    printf 'pragma Singleton\nimport QtQuick\nimport Quickshell\nSingleton {\n    id: root\n%s\n}\n' "$2" >"$1"
}

# seat_cut <file> <regex>...: the block each regex's first line opens, as the
# file holds it, so a stub runs the shell's own lines.
seat_cut() {
    python3 -I - "$@" <<'PY'
import re
import sys

lines = open(sys.argv[1]).read().split("\n")
for pattern in sys.argv[2:]:
    i = next((i for i, line in enumerate(lines) if re.search(pattern, line)), None)
    if i is None:
        sys.exit(f"seat_cut: {sys.argv[1]} has no line matching {pattern!r}")
    depth = 0
    for j in range(i, len(lines)):
        depth += lines[j].count("{") - lines[j].count("}")
        if depth <= 0:
            print("\n".join(lines[i:j + 1]))
            break
PY
}

# seat_layer_z <root>: the probe's cut layers sit at the height Desktop.qml gives
# them, with <root> for the object that stands in for the desktop.
seat_layer_z() {
    python3 -I - "$src/shell/modules/desktop/Desktop.qml" "$t/probe.qml" "$1" <<'PY'
import re
import sys

desktop, probe, host = sys.argv[1:4]
found = re.findall(r"^\s*(z: StageCfg\.StageBackend\.layerFront\(.*)$", open(desktop).read(), re.M)
text = open(probe).read()
if len(found) != 1 or text.count("//@desktop:layerZ") != 1:
    sys.exit(f"seat_layer_z: {len(found)} layer heights in Desktop.qml for one place in the probe")
open(probe, "w").write(text.replace("//@desktop:layerZ", found[0].replace("root.", host + ".")))
PY
}

# seat_stage <more Config members> <more StageBackend members>
seat_stage() {
    local d="$t/modules/stage/Singletons" motion zoom='    readonly property real spatialZoom: 1'
    [[ $2 != *spatialZoom* ]] || zoom=
    motion="$(seat_cut "$src/shell/modules/stage/Singletons/Config.qml" 'function amountFactor\(' \
        'function followMouse\(' 'function sensitivity\(' 'function range\(')"
    stub "$d/Config.qml" '    property QtObject parallax: QtObject {
        property string idle: "none"
        property real speed: 1
        property bool music: false
        property real musicLevel: 0
        property string amount: "normal"
        property bool mouse: true
        property real sensitivity: 1
        property real range: 1
    }
    function motionOf(mode) { return root.parallax; }
    function edge(mode) { return 0.2; }
    function shadow(mode) { return 0.4; }
    function shadowAngle(mode) { return 45; }'"
$motion
$1"
    stub "$d/StageBackend.qml" "$zoom"'
    function layerEnabled(wall, i) { return true; }
    function layerFront(wall, i) { return i === 1; }
    function layerDepth(wall, i) { return 0.5; }
    function jobFor(wall) { return null; }
    function cancel() {}'"
$2"
    printf 'singleton Config Config.qml\nsingleton StageBackend StageBackend.qml\n' >"$d/qmldir"
}

# seat_run <run> <scale> <refresh mHz> [NAME=value...]: one pass of $t/probe.qml
seat_run() {
    local name=$1 scale=$2 refresh=$3 weston
    shift 3
    local run="$work/run/$name"
    mkdir -p "$run" "$work/shots/$name"
    chmod 700 "$run"
    XDG_RUNTIME_DIR="$run" weston --backend=headless --renderer=gl --shell=kiosk --socket=probe \
        --idle-time=0 --width=800 --height=600 --scale="$scale" --refresh-rate="$refresh" --debug \
        >"$work/weston-$name.log" 2>&1 &
    weston=$!
    echo "$weston" >"$work/weston-$name.pid"
    for _ in {1..50}; do [[ -S $run/probe ]] && break; sleep 0.1; done

    env -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u DISPLAY -u QT_SCALE_FACTOR \
        HOME="$work/home" XDG_RUNTIME_DIR="$run" XDG_CONFIG_HOME="$work/home/config" \
        XDG_STATE_HOME="$work/home/state" XDG_CACHE_HOME="$work/home/cache" \
        DBUS_SESSION_BUS_ADDRESS="unix:path=$work/no-bus" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/no-bus" \
        PIPEWIRE_REMOTE="$work/no-sound" WAYLAND_DISPLAY=probe QT_QPA_PLATFORM=wayland \
        QT_WAYLAND_DISABLE_WINDOWDECORATION=1 QML2_IMPORT_PATH="$work/qml:$work:${RYOKU_TEST_QML_PLUGINS:-$HOME/.local/lib/qt6/qml}" \
        PROBE_SHOTS="$work/shots/$name" "$@" \
        timeout 180 qs -p "$t/probe.qml" --no-color >"$work/probe-$name.log" 2>&1 || true
    kill "$weston" 2>/dev/null || true
    wait "$weston" 2>/dev/null || true
    rm -f "$work/weston-$name.pid"
}

# seat_verdict <probe> <run>: reports the run and sets $failed; false if it never finished.
seat_verdict() {
    local log="$work/probe-$2.log"
    if ! grep -q 'SEAT-DONE' "$log"; then
        echo "$1: run $2 did not finish" >&2
        grep -E 'SEAT-|ERROR|WARN|TypeError|ReferenceError' "$log" | head -40 >&2
        failed=1
        return 1
    fi
    if grep -q 'SEAT-FAIL' "$log"; then
        echo "$1: run $2" >&2
        grep -oE 'SEAT-FAIL .*' "$log" | head -40 >&2
        failed=1
    fi
    grep -oE 'SEAT-DONE.*' "$log" | sed "s/^/run $2: /"
}

# seat_diff <a.png> <b.png> <floor> [x y w h]: prints "<pixels further apart than
# floor> <worst channel gap>", over the box when one is given. -1 -1: no picture.
seat_diff() {
    python3 -I - "$@" <<'PY'
import sys
from PIL import Image, ImageChops
try:
    a, b = (Image.open(p).convert("RGB") for p in sys.argv[1:3])
except FileNotFoundError:
    print(-1, -1)
    sys.exit()
if len(sys.argv) > 4:
    x, y, w, h = (round(float(v)) for v in sys.argv[4:8])
    a, b = a.crop((x, y, x + w, y + h)), b.crop((x, y, x + w, y + h))
r, g, bl = ImageChops.difference(a, b).split()
gap = ImageChops.lighter(ImageChops.lighter(r, g), bl).histogram()
print(sum(gap[int(sys.argv[3]) + 1:]), max((v for v in range(256) if gap[v]), default=0))
PY
}
