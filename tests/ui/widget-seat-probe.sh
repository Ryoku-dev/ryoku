#!/usr/bin/env bash
# widget-seat-probe: the all-in-one widget between the desktop and its own small
# window: real slot, seat, widget, cover and stage layers, wiring and scene maths
# cut out of the shell, a headless weston; only the data is stood in. Needs weston
# and python-pillow. WIDGET_RUNS picks runs: flat and spatial (behaviour), cover
# (a look against the widgets), 1 and 2 (flat pictures at that scale), s1 and s2
# (Spatial ones), f (pictures at 1.25), slow (a desktop that draws once a second).
# Text is smoothed in grey so both surfaces compare pixel for pixel;
# WIDGET_SMOOTHING=subpixel shows where they part under subpixel smoothing.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
# shellcheck source=tests/ui/seat-probe.sh
. "$here/seat-probe.sh"
seat_tree widget-seat-probe

desktop="$src/shell/modules/desktop"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/qml/Lithic"
mkdir -p "$t/modules/desktop/aio" "$t/modules/desktop/Singletons" "$t/services/lib" "$t/utils"
cp "$desktop"/{WidgetSlot,WidgetSeat,PluginDesktopSlot}.qml "$t/modules/desktop/"
ln -s "$repo/ryoku/shell/quickshell/plugins/kit" "$work/qml/Ryoku/PluginKit"
printf 'import QtQuick\nRectangle { implicitWidth: 200; implicitHeight: 160; color: "#d9b020" }\n' >"$work/tile.qml"
cp "$desktop/aio/AioWidget.qml" "$t/modules/desktop/aio/"
cp "$src/shell/modules/stage/StageGesture.js" "$t/modules/stage/"
cp "$src/shell/services/lib/weather.js" "$t/services/lib/"
cp "$src/shell/utils/menupoll.js" "$t/utils/"

# Desktop.qml's own lines go where the probe asks for them.
python3 -I - "$desktop/Desktop.qml" "$t/probe.qml" <<'PY'
import re
import sys

lines = open(sys.argv[1]).read().split("\n")

def find(pattern, start=0):
    for i in range(start, len(lines)):
        if re.search(pattern, lines[i]):
            return i
    sys.exit(f"widget-seat-probe: Desktop.qml has no line matching {pattern!r}")

def block(i):
    depth, opened = 0, False
    for j in range(i, len(lines)):
        depth += lines[j].count("{") - lines[j].count("}")
        opened = opened or "{" in lines[j]
        if opened and depth <= 0:
            return "\n".join(lines[i:j + 1])
    sys.exit(f"widget-seat-probe: Desktop.qml line {i + 1} opens a block that never closes")

def with_id(name):
    i = find(rf"^\s*id: {name}$")
    while not lines[i].rstrip().endswith("{"):
        i -= 1
    return block(i)

parts = find(r"readonly property bool partsDetachable:")
end = parts + 1
while re.match(r"\s*(&&|\|\|)", lines[end]):
    end += 1
frost = find(r"readonly property bool deckFrostHasMotion:")
glass = find(r"layer\.enabled: root\.deckFrostGlass")
haze = [block(i) for i, line in enumerate(lines) if line.strip() == "DeckFrost {"]
haze = [h for h in haze if "root.deckFocusRect" in h]
if len(haze) != 1:
    sys.exit("widget-seat-probe: Desktop.qml no longer has one frost over the desktop")

found = {
    "widgetZ": block(find(r"function widgetZ\(")),
    "frost": "\n".join(lines[frost:find(r"^\s*Component\.onCompleted: \{", frost)]),
    "parts": "\n".join(lines[parts:end]),
    "front": block(find(r"function visualizerFront\(")),
    "covered": block(find(r"function widgetCovered\(")),
    "vcovered": block(find(r"function visualizerCovered\(")),
    "reach": lines[find(r"readonly property int widgetShadowReach:")],
    "paintedOver": block(find(r"function paintedOver\(")),
    "glass": lines[glass] + "\n" + block(find(r"layer\.effect: MultiEffect \{", glass)),
    "frostCover": with_id("frostCover"),
    "widgetCover": with_id("widgetCover"),
    "aio": with_id("aioLoader"),
    "haze": haze[0],
}
probe = open(sys.argv[2]).read()
for name, text in found.items():
    probe, n = re.subn(rf"//@desktop:{name}\b", lambda _: text, probe)
    if n != 1:
        sys.exit(f"widget-seat-probe: the probe asks for {name!r} {n} times")
open(sys.argv[2], "w").write(probe)
PY
seat_layer_z root

d="$t/modules/desktop/Singletons"
stub "$d/Config.qml" '    property var values: ({ aioAnchor: "free", aioX: 40, aioY: 40, aioScale: 0.5,
                            aioOpacity: 1, aioEnabled: false, aioColor: "", aioLocked: false,
                            clockOpacity: 1, weatherOpacity: 1 })
    property var depths: ({})
    property string aioStyle: "wide"
    function get(key, monitor) { return root.values[key]; }
    function set(patch) { root.values = Object.assign({}, root.values, patch); }
    function setManyFor(monitor, patch) { root.set(patch); }
    function setFor(monitor, key, value) { const p = {}; p[key] = value; root.set(p); }
    function isForked(monitor) { return false; }
    function selectMonitor(monitor, fork) {}
    function widgetDepth(id, monitor) { return root.depths[id] ?? 0.5; }'
stub "$d/Scheme.qml" '    readonly property real wallLstar: 40
    function lstarAt(x, y, w, h) { return 40; }
    function overLstar(l, fill) { return l; }
    function calmSpot(w, h, margin) { return { x: 0, y: 0 }; }'
stub "$d/Now.qml" '    property var date: new Date(2026, 8, 30, 12, 34)'
# magenta on a face nobody told what lies under it
stub "$d/Theme.qml" '    readonly property real cut: 0
    readonly property string design: "lithic"
    readonly property real radius: 0
    readonly property color ink: "#f2efe6"
    readonly property color line: "#44506a"
    readonly property color faint: "#808a99"
    readonly property color accent: "#ff8a3d"
    readonly property color shadow: "#8c000000"
    readonly property string display: "Noto Sans"
    readonly property string mono: "monospace"
    function inkOn2(l, c) { return c || (l > 20 ? "#f2efe6" : "#ff00ff"); }
    function inkDimOn2(l, c) { return c || (l > 20 ? "#c9c3b2" : "#ff00ff"); }
    function accentOn2(l, c) { return c || (l > 20 ? "#ff8a3d" : "#ff00ff"); }'
stub "$d/Performance.qml" '    property bool shadowsDisabled: false
    readonly property bool blurDisabled: false
    readonly property bool reduceMotion: false'
for n in Config Scheme Now Theme Performance; do echo "singleton $n $n.qml"; done >"$d/qmldir"

# the pointer and the scene's pivot are the probe's; the projection is the shell's
seat_stage '    property bool aioFront: false
    function isFront(mode, id) { return id.startsWith("visualizer:front") || (id === "aio" && root.aioFront); }' \
    "    property real cursorNX: 0
    property real cursorNY: 0
    property real pivot: 2.9
    function pivotDistanceFor(monitor) { return root.pivot; }
    function setCursor(monitor, x, y) {}
    function cursorNXFor(monitor) { return root.cursorNX; }
    function cursorNYFor(monitor) { return root.cursorNY; }
$(seat_cut "$src/shell/modules/stage/Singletons/StageBackend.qml" 'readonly property real spatialZoom:' \
    'readonly property real _sceneTan:' 'function spatialDistanceAt\(' 'function widgetSceneAt\(' 'function widgetSceneBoxes\(')"

s="$t/services"
# the shell's own ownership bookkeeping, with levels the probe sets
{
    printf 'pragma Singleton\nimport QtQuick\nimport Quickshell\nimport "../utils/menupoll.js" as MenuPoll\n'
    printf 'Singleton {\n    id: root\n    property var activeOwners: []\n'
    printf '    readonly property bool active: activeOwners.length > 0\n    readonly property int bars: 40\n'
    printf '    property var levels: []\n'
    printf '    function setActive(owner, on) { activeOwners = MenuPoll.setOwnership(activeOwners, owner, on); }\n}\n'
} >"$s/AudioBars.qml"
stub "$s/Weather.qml" '    readonly property bool available: true
    readonly property var current: ({ code: 1, isDay: true })
    readonly property var daily: [({ hi: 21, lo: 12 })]
    readonly property int tempNow: 18
    readonly property string conditionText: "Cloudy"'
stub "$s/Theme.qml" '    function ink(c) { return "#101418"; }'
# a long month, so the date and the month run past the design box
stub "$s/Config.qml" '    readonly property var formatLoc: Qt.locale("el_GR")'
stub "$s/WindowBlur.qml" '    property bool cached: false'
{
    echo 'module shell.services'
    for n in AudioBars Weather Theme Config WindowBlur; do echo "singleton $n $n.qml"; done
} >"$s/qmldir"

# a cut behind the widget (opaque block, translucent disc) and one in front of it
python3 -I - "$work/behind.png" "$work/front.png" <<'PY'
import sys
from PIL import Image, ImageDraw
def cut(path, shapes):
    im = Image.new("RGBA", (800, 600), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    for shape, box, colour in shapes:
        getattr(d, shape)(box, fill=colour)
    im.save(path)
cut(sys.argv[1], [("rectangle", (70, 100, 200, 190), (200, 60, 40, 255)),
                  ("ellipse", (240, 210, 340, 300), (40, 90, 220, 128))])
cut(sys.argv[2], [("rectangle", (250, 170, 330, 300), (20, 200, 90, 255)),
                  ("ellipse", (90, 200, 180, 290), (200, 60, 220, 128))])
PY

# judge <run> <scale> <log> <shots>: the widget is in each picture, its window
# paints what the desktop painted, and holds all of it.
judge() {
    python3 -I - "$@" <<'PY'
import re
import sys
from PIL import Image, ImageChops, ImageDraw

pick, scale, log, shots = sys.argv[1], float(sys.argv[2]), sys.argv[3], sys.argv[4]
text = open(log, errors="replace").read()

def say(line):
    print(f"widget-seat-probe: run {pick}: {line}", file=sys.stderr)

def gap(a, b):
    r, g, bl = ImageChops.difference(a, b).split()
    return ImageChops.lighter(ImageChops.lighter(r, g), bl)

def beyond(image, floor):
    return sum(image.histogram()[floor + 1:])

# Graphics chips round the edge of an unsmoothed slanted line differently, so a
# few pixels may flip between the two colours that meet there. Such a pixel
# stands alone and has the colour of a neighbour; anything else is a fault.
LONE = 8

def flipped(home, away, moved, floor):
    mask = moved.point(lambda v: 255 if v > floor else 0)
    w, h = mask.size
    spots, box = [], mask.getbbox()
    for y in range(box[1], box[3]):
        for x in range(box[0], box[2]):
            if mask.getpixel((x, y)):
                spots.append((x, y))
                if len(spots) > LONE:
                    return False
    for x, y in spots:
        around = [(i, j) for i in range(max(x - 1, 0), min(x + 2, w))
                  for j in range(max(y - 1, 0), min(y + 2, h)) if (i, j) != (x, y)]
        if any(mask.getpixel(p) for p in around):
            return False
        now = away.getpixel((x, y))
        if not any(max(abs(a - b) for a, b in zip(now, home.getpixel(p))) <= floor for p in around):
            return False
    return True

taken = wrong = most = lone = 0
for line in re.findall(r"SEAT-PICTURE (.*)", text):
    name, floor, *numbers = line.split()
    floor = int(floor)
    ax, ay, aw, ah, *past = (float(v) * scale for v in numbers)
    taken += 1
    try:
        bare, home, away = (Image.open(f"{shots}/{name}-{k}.png").convert("RGB")
                            for k in ("bare", "home", "away"))
    except OSError as error:
        say(f"{name}: a picture is missing: {error}")
        wrong += 1
        continue
    painted, moved = gap(home, bare), gap(home, away)
    worst = moved.getextrema()[1]
    most = max(most, worst)
    faults = []
    if beyond(painted, 24) < 1500:
        faults.append("the widget is not in the picture")
    if beyond(moved, floor) and flipped(home, away, moved, floor):
        lone += beyond(moved, floor)
    elif beyond(moved, floor):
        faults.append(f"its own window paints a different picture: "
                      f"{beyond(moved, floor)} px past {floor} (worst {worst})")
    outside = painted.copy()
    ImageDraw.Draw(outside).rectangle([ax, ay, ax + aw - 1, ay + ah - 1], fill=0)
    if beyond(outside, 2):
        faults.append(f"{beyond(outside, 2)} px the desktop paints lie outside the window")
    # with shadows off the ink runs past the slot, or the comparison proves nothing
    if past:
        x, y, w, h = past
        spilt = beyond(painted.crop((int(x), int(y), int(x + w), int(y + h))), 24)
        if spilt < 12:
            faults.append(f"nothing is drawn past the slot ({spilt} px)")
    if faults:
        wrong += 1
        say(f"{name}: " + "; ".join(faults))

print(f"run {pick}: {taken} pictures at scale {scale:g}, {wrong} wrong, channels at most {most} apart"
      + (f", {lone} lone edge pixels" if lone else ""))
planned = re.search(r"SEAT-PICTURES (\d+)", text)
if not taken or not planned or taken != int(planned.group(1)):
    say(f"{taken} of {planned.group(1) if planned else '?'} pictures were taken")
    sys.exit(1)
sys.exit(1 if wrong else 0)
PY
}

failed=0
# lanes run side by side, the runs within one in turn; each run has its own weston
if [[ -n ${WIDGET_RUNS:-} ]]; then
    read -ra lanes <<<"$WIDGET_RUNS"
else
    lanes=("flat 2" "s1 s2" "1 f slow" "spatial cover")
fi
# sets the weston scale, the pixel ratio Qt ends up with, the kind, the refresh
# rate and any extra environment of one run
kind_of() {
    scale=1 ratio=1 refresh=60000 extra=()
    case $1 in
        flat) kind=full ;;
        1) kind=pictures ;;
        2) scale=2 ratio=2 kind=pictures ;;
        # weston only scales by whole numbers, so Qt does the fraction
        f) ratio=1.25 kind=fraction extra=(QT_SCALE_FACTOR=1.25) ;;
        slow) kind=slow refresh=1000 ;;
        spatial) kind=spatial ;;
        cover) kind=cover ;;
        s1) kind=spatial-pictures ;;
        s2) scale=2 ratio=2 kind=spatial-pictures ;;
    esac
}
for lane in "${lanes[@]}"; do
    (
        for pick in $lane; do
            kind_of "$pick"
            seat_run "$pick" "$scale" "$refresh" PROBE_KIND="$kind" PROBE_SCALE="$scale" \
                QSG_DISTANCEFIELD_ANTIALIASING="${WIDGET_SMOOTHING:-gray}" \
                PROBE_BEHIND="file://$work/behind.png" PROBE_FRONT="file://$work/front.png" \
                PROBE_TILE="file://$work/tile.qml" "${extra[@]}"
        done
    ) &
done
wait
read -ra picks <<<"${lanes[*]}"
for pick in "${picks[@]}"; do
    kind_of "$pick"
    shots="$work/shots/$pick"
    seat_verdict widget-seat-probe "$pick" || continue
    log="$work/probe-$pick.log"
    if grep -qE '(TypeError|ReferenceError)|Unable to assign' "$log"; then
        echo "widget-seat-probe: run $pick logged QML errors" >&2
        grep -E '(TypeError|ReferenceError)|Unable to assign' "$log" | head -10 >&2
        failed=1
    fi
    [[ $kind == full || $kind == fraction || $kind == *pictures ]] || continue

    # nothing left on the screen after the widget was disabled in its window
    if [[ $kind == full ]]; then
        read -r left _ < <(seat_diff "$shots/never.png" "$shots/gone.png" 4)
        if ((left < 0)); then
            echo "widget-seat-probe: the run stopped before the disabled widget was pictured" >&2
            failed=1
        elif ((left > 0)); then
            echo "widget-seat-probe: $left px stay on screen after disabling it while away" >&2
            failed=1
        fi
    fi

    [[ $kind == full ]] || judge "$pick" "$ratio" "$log" "$shots" || failed=1
done

((failed == 0)) || exit 1
echo "widget-seat-probe: PASS"
